package main

import (
	"context"
	"go-layout/internal/conf"
	"go-layout/internal/server"
	"net"
	"strconv"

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
	ist.Logger.Info("starting service",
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

// finishRun 只记录一次退出结果，保留下线阶段及所有并发失败。
func (ist *App) finishRun(ctx context.Context, err error) error {
	fields := []zap.Field{
		zap.String("service_name", ist.BootstrapConfig.Service.Name),
		zap.String("service_instance_id", ist.BootstrapConfig.App.InstanceId),
	}
	// 只有主动取消本身属于正常退出，合并错误中还可能包含清理失败。
	if err == nil || err == context.Canceled && ctx.Err() == context.Canceled {
		ist.Logger.Info("service stopped", fields...)
		return nil
	}
	ist.Logger.Error("service exited with error", append(fields, zap.Error(err))...)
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
