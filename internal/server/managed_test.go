package server

import (
	"encoding/json"
	"go-layout/internal/conf"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fireflycore/go-consul/agent"
	"github.com/fireflycore/go-micro/authz"
	"github.com/fireflycore/go-micro/telemetry"
)

type testAuthorityStatus struct{ loaded bool }

func (p *testAuthorityStatus) ServiceAuthorityStatus() authz.ServiceAuthorityStatus {
	return authz.ServiceAuthorityStatus{Started: true, Loaded: p.loaded}
}

// /info 必须按请求读取当前状态，不能把启动时尚未取得凭证的快照一直缓存下来。
func TestInfoReportsCurrentAuthorityStatus(t *testing.T) {
	provider := &testAuthorityStatus{}
	cfg := &conf.BootstrapConfig{SidecarAgent: &agent.SidecarAgentConfig{}}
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
