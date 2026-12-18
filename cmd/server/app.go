package main

import (
	"context"
	"go-layout/internal/conf"
	"go-layout/internal/server"
	"net"
	"strconv"

	"github.com/fireflycore/go-consul/agent"
	"github.com/fireflycore/go-micro/logger"
	"go.uber.org/zap"
)

// App 聚合服务进程的托管运行依赖。
type App struct {
	// BootstrapConfig 提供实例身份和监听地址，供启动与注册使用。
	BootstrapConfig *conf.BootstrapConfig

	// Server 持有业务端口、管理端口及其托管生命周期。
	Server *server.AppServer
	// Logger 记录进程启动、运行错误和退出信息。
	Logger *logger.ServerLogger
}

// Run 使用 SidecarAgent.Run 统一托管 gRPC、管理端口与 sidecar watch/replay，退出时自动收尾。
func (ist *App) Run(ctx context.Context) error {
	// 启动前先输出服务基础元信息，便于排查部署实例与监听地址。
	status := ist.Server.SidecarAgent.Status()
	ist.Logger.Info("starting service",
		zap.Bool("sidecar_connected", status.Connected),
		zap.Bool("sidecar_registered", status.Registered),
		zap.String("service_endpoint", net.JoinHostPort("0.0.0.0", strconv.FormatUint(uint64(ist.BootstrapConfig.ServerPort), 10))),
		zap.String("service_name", ist.BootstrapConfig.Service.Name),
		zap.String("service_namespace", ist.BootstrapConfig.Service.Namespace),
		zap.String("service_instance_id", ist.BootstrapConfig.App.InstanceId),
		zap.String("grpc_addr", ist.Server.GrpcServer.Addr()),
		zap.String("management_addr", ist.Server.ManagedServer.Addr()),
		zap.String("otel_endpoint", ist.BootstrapConfig.Telemetry.OTLPEndpoint),
		zap.Bool("otel_traces", ist.BootstrapConfig.Telemetry.Traces),
		zap.Bool("otel_metrics", ist.BootstrapConfig.Telemetry.Metrics),
		zap.Bool("otel_logs", ist.BootstrapConfig.Telemetry.Logs),
	)

	// 先启动服务凭证刷新，再由 SidecarAgent 托管注册与停机。
	return ist.finishRun(ctx, ist.Server.Run(ctx))
}

// finishRun 仅在主动停机且本地清理成功时，将通知 sidecar 的连接错误降为告警。
func (ist *App) finishRun(ctx context.Context, err error) error {
	if ctx.Err() == context.Canceled && agent.IsShutdownConnectionError(err) {
		ist.Logger.Warn("failed to notify sidecar during service shutdown",
			zap.String("service_name", ist.BootstrapConfig.Service.Name),
			zap.String("service_instance_id", ist.BootstrapConfig.App.InstanceId),
			zap.Error(err),
		)
		err = nil
	}
	ist.Logger.Info("service stopped",
		zap.String("service_name", ist.BootstrapConfig.Service.Name),
		zap.String("service_instance_id", ist.BootstrapConfig.App.InstanceId),
	)
	return err
}

// NewApp 组装应用根对象。
func NewApp(
	bootstrapConfig *conf.BootstrapConfig,
	server *server.AppServer,
	logger *logger.ServerLogger,
) *App {
	return &App{
		BootstrapConfig: bootstrapConfig,
		Server:          server,
		Logger:          logger,
	}
}
