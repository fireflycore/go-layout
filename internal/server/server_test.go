package server

import (
	"context"
	"errors"
	"go-layout/internal/conf"
	"go-layout/internal/service"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/fireflycore/go-consul/agent"
	"github.com/fireflycore/go-micro/authz"
	"github.com/fireflycore/go-micro/invocation"
	"github.com/fireflycore/go-micro/logger"
	"github.com/fireflycore/go-micro/telemetry"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"
)

type idleAuthority struct{ authz.ServiceAuthorityManager }

func (idleAuthority) Stop() {}

func TestServerLifecycleLogs(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	log := logger.NewServerLogger(zap.New(core))
	rpc := &GrpcServer{
		srv:    grpc.NewServer(),
		lister: bufconn.Listen(1024),
	}
	managed := &AppManagedServer{
		srv:    &http.Server{},
		lister: bufconn.Listen(1024),
	}
	s := NewAppServer(log, managed, rpc, &agent.Agent{},
		&invocation.ConnectionManager{}, idleAuthority{})

	// 关闭管理端监听器，触发 Serve 错误，再执行正常停机。
	ctx := t.Context()
	if err := managed.lister.Close(); err != nil {
		t.Fatal(err)
	}
	serveErr := s.serve(ctx)
	if err := s.shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if serveErr == nil {
		t.Fatal("expected a closed listener error")
	}
	entries := logs.All()
	if len(entries) != 3 || entries[0].Level != zap.ErrorLevel || entries[0].ContextMap()["error"] != serveErr.Error() {
		t.Fatalf("expected the serve error and two shutdown logs, got %v", entries)
	}
	for _, key := range []string{"ctx", "service_name", "service_instance_id"} {
		if logs.FilterFieldKey(key).Len() != 0 {
			t.Errorf("lifecycle logs unexpectedly included %q", key)
		}
	}
}

type failingAuthority struct {
	authz.ServiceAuthorityManager
	err     error
	stopped bool
}

func (a *failingAuthority) Start(context.Context) error { return a.err }
func (a *failingAuthority) Stop()                       { a.stopped = true }

// 凭证启动失败时，Sidecar 尚未接管两个已绑定的监听器。
func TestStartupFailureClosesListeners(t *testing.T) {
	cfg, _ := contextConfig(t)
	cfg.SidecarAgent = &agent.SidecarAgentConfig{}
	rpc, cleanup, err := NewGrpcServer(logger.NewAccessLogger(zap.NewNop()), cfg, &service.DemoService{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	sidecar := testAgent(t, cfg, rpc)
	authority := &failingAuthority{err: errors.New("refresh startup failed")}
	managed, closeManaged, err := NewAppManagedServer(cfg, &telemetry.Providers{}, sidecar, authority)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeManaged)
	s := NewAppServer(logger.NewServerLogger(zap.NewNop()), managed, rpc, sidecar,
		&invocation.ConnectionManager{}, authority)
	if err := s.Run(t.Context()); !errors.Is(err, authority.err) || !authority.stopped {
		t.Fatalf("Run() = %v, stopped = %v", err, authority.stopped)
	}
	for _, l := range []net.Listener{managed.lister, rpc.lister} {
		if err := l.Close(); !errors.Is(err, net.ErrClosed) {
			t.Errorf("listener remained open on %v: %v", l.Addr(), err)
		}
	}
}

func TestListenerConstructionErrors(t *testing.T) {
	cfg, _ := contextConfig(t)
	log := logger.NewAccessLogger(zap.NewNop())
	if _, _, err := NewGrpcServer(log, &conf.BootstrapConfig{}, &service.DemoService{}); err == nil {
		t.Fatal("missing verification accepted")
	}
	rpc, cleanup, err := NewGrpcServer(log, cfg, &service.DemoService{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	cfg.ManagedPort = uint(rpc.lister.Addr().(*net.TCPAddr).Port)
	cfg.ServerPort = cfg.ManagedPort
	if _, _, err := NewGrpcServer(log, cfg, &service.DemoService{}); err == nil {
		t.Fatal("occupied gRPC port accepted")
	}
	if _, _, err := NewAppManagedServer(cfg, &telemetry.Providers{}, &agent.Agent{}, &testAuthorityStatus{}); err == nil {
		t.Fatal("occupied management port accepted")
	}
	cleanup()
	if err := rpc.lister.Close(); !errors.Is(err, net.ErrClosed) {
		t.Fatal("Wire cleanup left the gRPC port open")
	}

	cfg.ManagedPort = 0
	managed, closeManaged, err := NewAppManagedServer(cfg, &telemetry.Providers{}, &agent.Agent{}, &testAuthorityStatus{})
	if err != nil {
		t.Fatal(err)
	}
	closeManaged()
	if err := managed.lister.Close(); !errors.Is(err, net.ErrClosed) {
		t.Fatal("Wire cleanup left the management port open")
	}
}

func TestSidecarDefaultCapabilityPath(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := NewSidecarAgent(&conf.BootstrapConfig{}); err == nil {
		t.Fatal("missing sidecar_agent accepted")
	}
	cfg, _ := contextConfig(t)
	initNode(t, cfg)
	cfg.SidecarAgent = &agent.SidecarAgentConfig{CapabilityDigest: strings.Repeat("0", 64)}
	_, err := NewSidecarAgent(cfg)
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != agent.DefaultCapabilityPath || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing default capability, got %v", err)
	}
}
