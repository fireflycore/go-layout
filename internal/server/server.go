package server

import (
	"context"
	"errors"

	"github.com/fireflycore/go-consul/agent"
	"github.com/fireflycore/go-micro/authz"
	"github.com/fireflycore/go-micro/invocation"
	"github.com/fireflycore/go-micro/logger"
	gm "github.com/fireflycore/go-micro/middleware/grpc"
	"go.uber.org/zap"
)

// AppServer 汇总服务运行期需要持有的主对象。
type AppServer struct {
	// ServiceAuthority 持有当前服务的 service token 缓存与后台刷新逻辑，启动时只启动协程。
	ServiceAuthority authz.ServiceAuthorityManager
	// ConnectionManager 管理当前服务所有出站 gRPC 连接，关闭服务时统一释放。
	ConnectionManager *invocation.ConnectionManager
	// ManagedServer 暴露健康检查与管理接口，交给 sidecar-agent 生命周期统一托管。
	ManagedServer *AppManagedServer
	// SidecarAgent 登记能力摘要并托管进程生命周期。
	SidecarAgent *agent.Agent
	// GrpcServer 承载业务 gRPC API。
	GrpcServer *GrpcServer

	// log 记录进程级启停和监听错误。
	log *logger.ServerLogger
}

// NewAppServer 统一装配 gRPC、管理端口和服务凭证的生命周期。
func NewAppServer(
	log *logger.ServerLogger,

	managedServer *AppManagedServer,
	grpcServer *GrpcServer,
	sidecarAgent *agent.Agent,

	connectionManager *invocation.ConnectionManager,
	serviceAuthority authz.ServiceAuthorityManager,
) *AppServer {
	s := &AppServer{
		ServiceAuthority:  serviceAuthority,
		ConnectionManager: connectionManager,
		ManagedServer:     managedServer,
		SidecarAgent:      sidecarAgent,
		GrpcServer:        grpcServer,
		log:               log,
	}
	sidecarAgent.ConfigureRun(agent.SidecarAgentConfig{
		Serve:    s.serve,
		Shutdown: s.shutdown,
	})
	return s
}

// Run 核对本机业务方法后启动凭证刷新，再交给 SidecarAgent 登记和托管服务。
func (s *AppServer) Run(ctx context.Context) error {
	// 摘流期间的在途请求仍需要凭证，刷新任务由 shutdown 统一停止。
	background := context.WithoutCancel(ctx)
	// 在请求凭证和登记前确认二进制与构建能力一致，免验签方法也参与核对。
	if err := gm.ValidateBusinessMethods(s.GrpcServer.srv.GetServiceInfo(), s.SidecarAgent.BusinessMethods()); err != nil {
		return errors.Join(err, s.shutdown(background))
	}
	if err := s.ServiceAuthority.Start(background); err != nil {
		return errors.Join(err, s.shutdown(background))
	}
	return s.SidecarAgent.Run(ctx)
}

// serve 并发托管两个监听器，任一退出时交由 SidecarAgent 统一收尾。
func (s *AppServer) serve(ctx context.Context) error {
	errCh := make(chan error, 2)
	go func() { errCh <- s.ManagedServer.Serve() }()
	go func() { errCh <- s.GrpcServer.Serve() }()
	select {
	case err := <-errCh:
		if err != nil {
			s.log.Error("service server exited with error", zap.Error(err))
		}
		return err
	case <-ctx.Done():
		return nil
	}
}

// shutdown 在正常停机和启动失败时回收监听器与后台资源。
func (s *AppServer) shutdown(ctx context.Context) error {
	s.log.Info("stopping service servers")
	rpcErr := s.GrpcServer.Stop(ctx)
	managedErr := s.ManagedServer.Stop()
	s.ServiceAuthority.Stop()
	err := s.ConnectionManager.Close()
	if err != nil {
		s.log.Warn("failed to close invocation connection manager", zap.Error(err))
	}
	s.log.Info("service servers stopped")
	return errors.Join(rpcErr, managedErr, err)
}
