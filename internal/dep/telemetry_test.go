package dep

import (
	"go-layout/internal/conf"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fireflycore/go-micro/logger"
	"go.opentelemetry.io/otel"
	"go.uber.org/zap"
)

// 使用模板实际选用的 SDK 初始化遥测，防止依赖升级后资源 Schema 冲突阻断启动。
func TestNewTelemetryProviders(t *testing.T) {
	previousMeter := otel.GetMeterProvider()
	previousPropagator := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetMeterProvider(previousMeter)
		otel.SetTextMapPropagator(previousPropagator)
	})

	cfg := &conf.BootstrapConfig{}
	cfg.App.Id = "demo"
	cfg.App.Env = "test"
	cfg.Service.Name = "demo"
	cfg.Service.Namespace = "example"
	cfg.Telemetry.Metrics = true
	providers, cleanup, err := NewTelemetryProviders(cfg, logger.NewServerLogger(zap.NewNop()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	if providers.MetricsHandler == nil {
		t.Fatal("missing metrics handler")
	}

	rec := httptest.NewRecorder()
	providers.MetricsHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "go_goroutines") {
		t.Fatalf("runtime metrics unavailable, status %d", rec.Code)
	}
}
