package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fireflycore/go-consul/agent"
	"github.com/fireflycore/go-control-contract/routing"
	"github.com/fireflycore/go-micro/invocation"
	"github.com/fireflycore/go-micro/logger"
	gm "github.com/fireflycore/go-micro/middleware/grpc"
	"github.com/fireflycore/go-micro/telemetry"
	"go-layout/internal/conf"
	"go-layout/internal/service"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health/grpc_health_v1"
)

func initNode(t *testing.T, cfg *conf.BootstrapConfig) {
	t.Helper()
	cfg.App.Name = "sample"
	cfg.App.Version = "v1"
	cfg.App.Env = "test"
	cfg.Kernel.Bootstrap()
	if err := cfg.Service.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	cfg.ServerPort = 10001
}

// 通过实际服务描述构造制品，避免在测试里再维护一份业务方法列表。
func testAgent(t *testing.T, cfg *conf.BootstrapConfig, rpc *GrpcServer) *agent.Agent {
	t.Helper()
	initNode(t, cfg)
	var paths []string
	healthMethods := gm.HealthCheckMethods()
	for name, info := range rpc.srv.GetServiceInfo() {
		for _, m := range info.Methods {
			path := "/" + name + "/" + m.Name
			if !slices.Contains(healthMethods, path) {
				paths = append(paths, path)
			}
		}
	}
	slices.Sort(paths)
	methods := make([]routing.Method, len(paths))
	for i, path := range paths {
		methods[i].FullMethod = path
	}
	build := routing.BuildCapability{
		Version:    routing.Version,
		Protocol:   "grpc",
		Methods:    methods,
		HTTPRoutes: []routing.HTTPRoute{},
	}
	raw, err := build.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	identity := routing.ServiceIdentity{
		Name:          cfg.Service.Name,
		Type:          cfg.Service.Type,
		Namespace:     cfg.Service.Namespace,
		ClusterDomain: cfg.Service.ClusterDomain,
		Port:          cfg.Service.Port,
	}
	c, err := build.Bind(identity.Binding(cfg.App.Id, build.Protocol))
	if err != nil {
		t.Fatal(err)
	}
	published, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "capability.json")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cfg.SidecarAgent = &agent.SidecarAgentConfig{
		CapabilityPath:   path,
		CapabilityDigest: routing.Digest(published),
	}
	a, err := NewSidecarAgent(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestRegistrationInputs(t *testing.T) {
	cfg, _ := contextConfig(t)
	rpc, cleanup, err := NewGrpcServer(logger.NewAccessLogger(zap.NewNop()), cfg, &service.DemoService{})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	a := testAgent(t, cfg, rpc)
	if len(a.BusinessMethods()) == 0 {
		t.Fatal("missing business methods")
	}
	if cfg.SidecarAgent.BaseURL != "" || cfg.SidecarAgent.GracePeriod != "" {
		t.Fatal("装配过程修改了原始启动配置")
	}
	if status := a.Status(); status.BaseURL != agent.DefaultAdminBaseURL || status.GracePeriod != "20s" || status.CapabilityDigest != cfg.SidecarAgent.CapabilityDigest {
		t.Fatalf("SDK 默认配置或能力摘要不符 %+v", status)
	}
	for _, mutate := range []func(*conf.BootstrapConfig){
		func(c *conf.BootstrapConfig) { c.SidecarAgent.CapabilityDigest = "" },
		func(c *conf.BootstrapConfig) { c.SidecarAgent.CapabilityDigest = strings.Repeat("0", 64) },
		func(c *conf.BootstrapConfig) { c.Service.Name = "other" },
		func(c *conf.BootstrapConfig) { c.Service.Port++ },
		func(c *conf.BootstrapConfig) { c.Service.Namespace = "other" },
		func(c *conf.BootstrapConfig) { c.App.Id = "other" },
	} {
		changed := *cfg
		sc := *cfg.SidecarAgent
		changed.SidecarAgent = &sc
		mutate(&changed)
		if _, err = NewSidecarAgent(&changed); err == nil {
			t.Fatal("accepted mismatched registration")
		}
	}
}

func TestMismatchClosesBeforeRegistration(t *testing.T) {
	cfg, _ := contextConfig(t)
	// 本地免验签不能让未声明的业务方法通过能力核对。
	cfg.AuthzVerification.SkipMethods = []string{"/other.Service/Hidden"}
	rpc, cleanup, err := NewGrpcServer(logger.NewAccessLogger(zap.NewNop()), cfg, &service.DemoService{})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	a := testAgent(t, cfg, rpc)
	rpc.srv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "other.Service",
		Methods: []grpc.MethodDesc{
			{
				MethodName: "Hidden",
			},
		},
	}, nil)
	authority := &failingAuthority{}
	managed, closeManaged, err := NewAppManagedServer(cfg, &telemetry.Providers{}, a, authority)
	if err != nil {
		t.Fatal(err)
	}
	defer closeManaged()
	s := NewAppServer(logger.NewServerLogger(zap.NewNop()), managed, rpc, a, &invocation.ConnectionManager{}, authority)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.Run(ctx); err == nil || !strings.Contains(err.Error(), "/other.Service/Hidden") || a.Status().RegisterReplayCount != 0 || !authority.stopped {
		t.Fatalf("mismatch: %v", err)
	}
}

type registration struct{ state agent.Status }

func (r *registration) Status() agent.Status { return r.state }

func TestReadyReflectsLastRegistration(t *testing.T) {
	r := &registration{}
	cfg := &conf.BootstrapConfig{}
	managed, cleanup, err := NewAppManagedServer(cfg, &telemetry.Providers{}, r, &testAuthorityStatus{})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, tc := range []struct {
		state agent.Status
		code  int
	}{
		{
			state: agent.Status{},
			code:  503,
		},
		{
			state: agent.Status{
				Registered:     true,
				Connected:      true,
				State:          "Isolated",
				LeaseStatus:    "stopped",
				SlotGeneration: 1,
			},
			code: 503,
		},
		{
			state: agent.Status{
				Registered:     true,
				Connected:      true,
				State:          "Serving",
				LeaseStatus:    "unknown",
				SlotGeneration: 1,
			},
			code: 503,
		},
		{
			state: agent.Status{
				Registered:     true,
				Connected:      true,
				State:          "Serving",
				LeaseStatus:    "confirmed",
				SlotGeneration: 1,
			},
			code: 200,
		},
		{
			state: agent.Status{
				Registered:     true,
				Connected:      true,
				State:          "Serving",
				LeaseStatus:    "confirmed",
				SlotGeneration: 1,
				Stopping:       true,
			},
			code: 503,
		},
		{
			state: agent.Status{
				Registered:     true,
				State:          "Serving",
				LeaseStatus:    "confirmed",
				SlotGeneration: 1,
			},
			code: 503,
		},
	} {
		r.state = tc.state
		w := httptest.NewRecorder()
		managed.srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ready", nil))
		var body struct {
			Sidecar struct {
				State string `json:"state"`
			} `json:"sidecar"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != tc.code || body.Sidecar.State != string(tc.state.State) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestActiveStreamShutdownTimeout(t *testing.T) {
	cfg, _ := contextConfig(t)
	rpc, cleanup, err := NewGrpcServer(logger.NewAccessLogger(zap.NewNop()), cfg, &service.DemoService{})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	done := make(chan error, 1)
	go func() { done <- rpc.Serve() }()
	addr := strings.Replace(strings.Replace(rpc.Addr(), "[::]", "127.0.0.1", 1), "0.0.0.0", "127.0.0.1", 1)
	c, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	stream, err := health.NewHealthClient(c).Watch(ctx, &health.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = stream.Recv(); err != nil {
		t.Fatal(err)
	}
	stopCtx, stopCancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer stopCancel()
	if err = rpc.Stop(stopCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("长流未在停机截止时间触发强制关闭，错误 %v", err)
	}
	if _, err = stream.Recv(); err == nil {
		t.Fatal("stream remained open")
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}
