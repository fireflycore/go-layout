package server

import (
	"bytes"
	"encoding/json"
	"go-layout/internal/conf"
	"go-layout/internal/service"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fireflycore/go-consul/agent"
	"github.com/fireflycore/go-micro/authz"
	"github.com/fireflycore/go-micro/logger"
	"github.com/fireflycore/go-micro/telemetry"
	"go.uber.org/zap"
)

type testAuthorityStatus struct{ loaded bool }

func (p *testAuthorityStatus) ServiceAuthorityStatus() authz.ServiceAuthorityStatus {
	return authz.ServiceAuthorityStatus{
		Started: true,
		Loaded:  p.loaded,
	}
}

// /info 必须按请求读取当前状态，不能把启动时尚未取得凭证的快照一直缓存下来。
func TestInfoReportsCurrentAuthorityStatus(t *testing.T) {
	provider := &testAuthorityStatus{}
	cfg := &conf.BootstrapConfig{}
	srv, cleanup, err := NewAppManagedServer(cfg, &telemetry.Providers{}, &agent.Agent{}, provider)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	for _, loaded := range []bool{false, true} {
		provider.loaded = loaded
		w := httptest.NewRecorder()
		srv.srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/info", nil))
		var info struct {
			Authority authz.ServiceAuthorityStatus `json:"service_authority"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
			t.Fatal(err)
		}
		if w.Code != http.StatusOK || !info.Authority.Started || info.Authority.Loaded != loaded {
			t.Fatalf("/info: status=%d, authority=%+v, want loaded=%t", w.Code, info.Authority, loaded)
		}
	}
}

// 管理端口装配后再覆盖摘流宽限期，两个接口都必须显示 SDK 最终使用的值。
func TestManagedSidecarEffectiveConfig(t *testing.T) {
	cfg, _ := contextConfig(t)
	rpc, closeRPC, err := NewGrpcServer(logger.NewAccessLogger(zap.NewNop()), cfg, &service.DemoService{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeRPC)
	a := testAgent(t, cfg, rpc)
	srv, cleanup, err := NewAppManagedServer(cfg, &telemetry.Providers{}, a, &testAuthorityStatus{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)

	digest := cfg.SidecarAgent.CapabilityDigest
	cfg.SidecarAgent.BaseURL = "http://127.0.0.1:18601"
	cfg.SidecarAgent.CapabilityDigest = "changed"
	a.ConfigureRun(agent.SidecarAgentConfig{GracePeriod: "12s"})
	for _, path := range []string{"/ready", "/info"} {
		w := httptest.NewRecorder()
		srv.srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var body struct {
			Sidecar agent.ManagementStatus `json:"sidecar"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		got := body.Sidecar
		if got.BaseURL != agent.DefaultAdminBaseURL || got.GracePeriod != "12s" || got.CapabilityDigest != digest {
			t.Errorf("%s 与实际生效的代理配置不符 %+v", path, got)
		}
	}
}

// 两个管理接口应按相同顺序输出同一份快照，未确认的布尔值和空字段也要保留。
func TestSidecarStatusResponse(t *testing.T) {
	cfg := &conf.BootstrapConfig{}
	provider := &registration{
		state: agent.Status{
			BaseURL:                    "http://127.0.0.1:18600",
			GracePeriod:                "20s",
			CapabilityDigest:           "digest",
			State:                      "Draining",
			LeaseStatus:                "stopped",
			AgentRunId:                 "run-1",
			SlotGeneration:             7,
			LastServiceName:            "demo",
			LastServicePort:            10500,
			Stopping:                   true,
			OfflineAction:              "drain",
			LastConnectedAt:            "2026-12-26T10:00:00Z",
			LastDisconnectedAt:         "2026-12-26T10:01:00Z",
			DisconnectCount:            2,
			LastEventType:              "disconnected",
			LastEventId:                "event-3",
			LastEventAt:                "2026-12-26T10:00:59Z",
			RegisterReplayCount:        4,
			RegisterReplayFailureCount: 1,
			LastErrorKind:              "sidecar_api",
			LastError:                  "offline pending",
			LastErrorAt:                "2026-12-26T10:01:01Z",
		},
	}
	srv, cleanup, err := NewAppManagedServer(cfg, &telemetry.Providers{}, provider, &testAuthorityStatus{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)

	// 保留 JSON 原始字段顺序，避免解码到 map 后丢失顺序信息。
	const snapshot = `{
		"connected": false, "registered": false, "state": "Draining", "lease_status": "stopped", "isolation_reason": "",
		"agent_run_id": "run-1", "slot_generation": 7, "last_service_name": "demo", "last_service_port": 10500, "capability_digest": "digest",
		"stopping": true, "offline_action": "drain", "remote_confirmed": false, "grace_period": "20s",
		"base_url": "http://127.0.0.1:18600", "last_connected_at": "2026-12-26T10:00:00Z", "last_disconnected_at": "2026-12-26T10:01:00Z", "disconnect_count": 2,
		"last_event_type": "disconnected", "last_event_id": "event-3", "last_event_at": "2026-12-26T10:00:59Z",
		"register_replay_count": 4, "register_replay_failure_count": 1,
		"last_error_kind": "sidecar_api", "last_error": "offline pending", "last_error_at": "2026-12-26T10:01:01Z"
	}`
	var want bytes.Buffer
	if err := json.Compact(&want, []byte(snapshot)); err != nil {
		t.Fatal(err)
	}
	for path, code := range map[string]int{
		"/ready": http.StatusServiceUnavailable,
		"/info":  http.StatusOK,
	} {
		w := httptest.NewRecorder()
		srv.srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var body struct {
			Sidecar json.RawMessage `json:"sidecar"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if w.Code != code || !bytes.Equal(body.Sidecar, want.Bytes()) {
			t.Errorf("%s 返回 %d，sidecar 字段与预期不符 %s", path, w.Code, body.Sidecar)
		}
	}
}
