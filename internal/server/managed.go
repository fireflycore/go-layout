package server

import (
	"context"
	"encoding/json"
	"errors"
	"go-layout/internal/conf"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/fireflycore/go-consul/agent"
	"github.com/fireflycore/go-micro/authz"
	"github.com/fireflycore/go-micro/telemetry"
)

// SidecarStatusProvider 抽象 sidecar 生命周期状态读取能力。
type SidecarStatusProvider interface {
	// Status 返回生效配置、连接和登记状态的只读快照。
	Status() agent.Status
}

// AppManagedServer 表示服务管理端口 HTTP 服务器。
type AppManagedServer struct {
	// lister 监听独立的 HTTP 管理端口。
	lister net.Listener
	// srv 提供健康、就绪和运行信息，不注册业务 RPC。
	srv *http.Server
}

// NewAppManagedServer 创建管理端口，按请求读取 sidecar 和服务凭证状态。
func NewAppManagedServer(
	bootstrapConfig *conf.BootstrapConfig,
	provider *telemetry.Providers,
	sidecarStatusProvider SidecarStatusProvider,
	serviceAuthorityStatusProvider authz.ServiceAuthorityStatusProvider,
) (*AppManagedServer, func(), error) {
	l, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", strconv.FormatUint(uint64(bootstrapConfig.ManagedPort), 10)))
	if err != nil {
		return nil, nil, err
	}

	mux := http.NewServeMux()

	if provider.MetricsHandler != nil {
		mux.Handle("/metrics", provider.MetricsHandler)
	}
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		status := sidecarStatusProvider.Status()
		code := http.StatusServiceUnavailable
		state := "not_ready"
		if status.RegistrationReady() {
			code = http.StatusOK
			state = "ready"
		}
		writeJSON(w, code, map[string]any{
			"status":  state,
			"sidecar": status.ManagementView(),
		})
	})
	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"service_name":        bootstrapConfig.Service.Name,
			"service_namespace":   bootstrapConfig.Service.Namespace,
			"service_instance_id": bootstrapConfig.App.InstanceId,
			"service_endpoint":    net.JoinHostPort("0.0.0.0", strconv.FormatUint(uint64(bootstrapConfig.ServerPort), 10)),
			"management_endpoint": net.JoinHostPort("0.0.0.0", strconv.FormatUint(uint64(bootstrapConfig.ManagedPort), 10)),
			"app_id":              bootstrapConfig.App.Id,
			"app_name":            bootstrapConfig.App.Name,
			"version":             bootstrapConfig.App.Version,
			"build_info":          buildInfo(),
			"telemetry": map[string]any{
				"endpoint": bootstrapConfig.Telemetry.OTLPEndpoint,
				"insecure": bootstrapConfig.Telemetry.Insecure,
				"traces":   bootstrapConfig.Telemetry.Traces,
				"metrics":  bootstrapConfig.Telemetry.Metrics,
				"logs":     bootstrapConfig.Telemetry.Logs,
			},
			"sidecar":           sidecarStatusProvider.Status().ManagementView(),
			"service_authority": serviceAuthorityStatusProvider.ServiceAuthorityStatus(),
		})
	})

	return &AppManagedServer{
		lister: l,
		srv: &http.Server{
			Handler: mux,
		},
	}, func() { _ = l.Close() }, nil
}

// Addr 返回管理端口实际监听地址。
func (ist *AppManagedServer) Addr() string {
	return ist.lister.Addr().String()
}

// Serve 启动管理端口 HTTP 服务。
func (ist *AppManagedServer) Serve() error {
	err := ist.srv.Serve(ist.lister)
	// 主动关闭管理端口时的 ErrServerClosed 不视为异常退出。
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Stop 关闭管理端口 HTTP 服务。
func (ist *AppManagedServer) Stop() error {
	// 关闭阶段给管理端口一个固定宽限期，避免请求被立即切断。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := ist.srv.Shutdown(ctx)
	if err != nil {
		_ = ist.srv.Close()
	}
	// 启动失败时 Serve 可能尚未接管监听器。
	_ = ist.lister.Close()
	return err
}

// writeJSON 统一输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
