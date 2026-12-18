package dep

import (
	"go-layout/internal/conf"

	"github.com/fireflycore/go-micro/logger"
	"github.com/fireflycore/go-micro/telemetry"
	"go.uber.org/zap"
)

// NewTelemetryProviders 由 Wire 在装配失败或进程退出时统一关闭遥测。
func NewTelemetryProviders(bootstrapConfig *conf.BootstrapConfig, log *logger.ServerLogger) (*telemetry.Providers, func(), error) {
	providers, err := telemetry.NewProviders(&bootstrapConfig.Telemetry, &telemetry.Resource{
		ServiceId:         bootstrapConfig.App.Id,
		Environment:       bootstrapConfig.App.Env,
		ServiceName:       bootstrapConfig.Service.Name,
		ServiceVersion:    bootstrapConfig.App.Version,
		ServiceNamespace:  bootstrapConfig.Service.Namespace,
		ServiceInstanceId: bootstrapConfig.App.InstanceId,
	})
	if err != nil {
		return nil, nil, err
	}
	return providers, func() {
		if err := providers.Shutdown(); err != nil {
			log.Warn("failed to shutdown telemetry providers", zap.Error(err))
		}
	}, nil
}
