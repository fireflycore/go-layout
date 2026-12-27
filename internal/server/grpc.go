package server

import (
	"context"
	"errors"
	"fmt"
	demo "go-layout/dep/protobuf/gen/acme/demo/v1"
	"go-layout/internal/conf"
	"go-layout/internal/service"
	"net"
	"strconv"
	"time"

	"github.com/fireflycore/go-micro/authz"
	"github.com/fireflycore/go-micro/logger"
	gm "github.com/fireflycore/go-micro/middleware/grpc"
	ggm "github.com/grpc-ecosystem/go-grpc-middleware"
	recovery "github.com/grpc-ecosystem/go-grpc-middleware/recovery"
	"google.golang.org/grpc"
	health "google.golang.org/grpc/health"
	grpc_health_v1 "google.golang.org/grpc/health/grpc_health_v1"
)

// grpcShutdownTimeout 限制停机时等待在途请求完成的最长时间。
const grpcShutdownTimeout = 5 * time.Second

// GrpcServer 表示业务 gRPC 服务实例。
type GrpcServer struct {
	// lister 在装配时绑定业务端口，启动失败时也需要关闭。
	lister net.Listener
	// srv 托管业务方法、健康检查和在途请求的优雅停机。
	srv *grpc.Server
}

// NewGrpcServer 创建 gRPC 服务实例。
func NewGrpcServer(
	log *logger.AccessLogger,
	bootstrapConfig *conf.BootstrapConfig,

	demoService *service.DemoService,
) (*GrpcServer, func(), error) {
	// 启动先验证配置；漏配或公钥加载失败时不打开监听端口。
	contextOptions, err := serviceContextOptions(bootstrapConfig)
	if err != nil {
		return nil, nil, err
	}

	// gRPC 监听地址固定绑定所有网卡，具体暴露端口由 bootstrap 控制。
	listen, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", strconv.FormatUint(uint64(bootstrapConfig.ServerPort), 10)))
	if err != nil {
		return nil, nil, err
	}

	// 中间件顺序保持固定：先 recovery，再建立 ServiceContext，最后做校验错误映射和访问日志。
	srv := grpc.NewServer(
		grpc.StatsHandler(gm.NewOtelServerStatsHandler()),
		grpc.UnaryInterceptor(ggm.ChainUnaryServer(
			recovery.UnaryServerInterceptor(),
			// 在服务入口先建立统一的 ServiceContext，供日志与后续业务链路复用。
			gm.NewServiceContextUnaryInterceptor(contextOptions),

			gm.NewAccessLogger(log),
			gm.ErrorToStatus(gm.WithDefaultErrorMessage("服务暂时不可用，请稍后重试")),
		)),
		grpc.ChainStreamInterceptor(
			recovery.StreamServerInterceptor(),
			gm.NewServiceContextStreamInterceptor(contextOptions),
		),
	)

	// 注册服务级 health check，供 sidecar 与管理链路探活。
	healthServer := health.NewServer()
	healthServer.SetServingStatus(bootstrapConfig.Service.Name, grpc_health_v1.HealthCheckResponse_SERVING)
	grpc_health_v1.RegisterHealthServer(srv, healthServer)

	// 显式注册当前服务的 gRPC 业务服务。
	demo.RegisterDemoServiceServer(srv, demoService)

	return &GrpcServer{
		lister: listen,
		srv:    srv,
	}, func() { _ = listen.Close() }, nil
}

// serviceContextOptions 绑定本地服务身份，实际 GRPC/FullMethod 始终由框架捕获。
// 健康检查默认免验签，服务可按完整方法名追加第三方库或业务接口。
func serviceContextOptions(cfg *conf.BootstrapConfig) (gm.ServiceContextInterceptorOptions, error) {
	if cfg.AuthzVerification == nil {
		return gm.ServiceContextInterceptorOptions{}, fmt.Errorf("authz_verification is required for business entries")
	}

	verification, err := authz.NewVerificationOptions(cfg.AuthzVerification)
	if err != nil {
		return gm.ServiceContextInterceptorOptions{}, err
	}

	return gm.ServiceContextInterceptorOptions{
		ServiceAppId:      cfg.App.Id,
		ServiceInstanceId: cfg.App.InstanceId,
		AuthzVerification: verification.AuthzVerification,
		AuthzSkipMethods:  append(gm.HealthCheckMethods(), verification.AuthzSkipMethods...),
	}, nil
}

// Serve 启动 gRPC 服务。
func (ist *GrpcServer) Serve() error {
	err := ist.srv.Serve(ist.lister)
	// 优雅关闭时的 ErrServerStopped 不视为异常退出。
	if errors.Is(err, grpc.ErrServerStopped) {
		return nil
	}
	return err
}

// Addr 返回 gRPC 实际监听地址。
func (ist *GrpcServer) Addr() string {
	return ist.lister.Addr().String()
}

// Stop 等待在途请求完成，调用方取消或超过排空时限时强制关闭连接。
func (ist *GrpcServer) Stop(ctx context.Context) error {
	// 启动失败时 Serve 可能尚未接管监听器。
	defer ist.lister.Close()
	ctx, cancel := context.WithTimeout(ctx, grpcShutdownTimeout)
	defer cancel()

	// GracefulStop 会阻塞到所有流结束，长连接可能一直保持打开。
	done := make(chan struct{})
	go func() {
		ist.srv.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		ist.srv.Stop()
		return fmt.Errorf("gRPC graceful shutdown: %w", ctx.Err())
	}
}
