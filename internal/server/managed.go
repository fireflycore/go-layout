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
			"sidecar": buildSidecarStatus(status),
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
			"sidecar":           buildSidecarStatus(sidecarStatusProvider.Status()),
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

// sidecarStatus 是 /ready 和 /info 共用的状态视图，按排查顺序输出字段。
// 登记和租约取自最近一次回执，心跳只更新监听事件。
type sidecarStatus struct {
	// Connected 表示 SDK 与本机代理的监听连接是否仍然有效。
	Connected bool `json:"connected"`
	// Registered 表示当前连接已确认实例登记，处于隔离状态的实例也可能为真。
	Registered bool `json:"registered"`
	// State 是本机代理最近确认的实例状态。
	State string `json:"state"`
	// LeaseStatus 是最近一次租约操作的结果，不能代表 Consul 实时健康状态。
	LeaseStatus string `json:"lease_status"`
	// IsolationReason 记录代理隔离当前实例的原因。
	IsolationReason string `json:"isolation_reason"`

	// AgentRunId 标识本机代理的本次启动，代理重启后会改变。
	AgentRunId string `json:"agent_run_id"`
	// SlotGeneration 标识本轮代理接管该实例的代次，零表示尚未确认。
	SlotGeneration uint64 `json:"slot_generation"`
	// LastServiceName 是 SDK 用于登记的服务名，首次登记前已可读取。
	LastServiceName string `json:"last_service_name"`
	// LastServicePort 是登记时使用的实例监听端口，对应 server_port。
	LastServicePort int `json:"last_service_port"`
	// CapabilityDigest 是部署方下发的服务能力摘要，已绑定服务身份。
	CapabilityDigest string `json:"capability_digest"`

	// Stopping 表示 SDK 已停止自动登记，断线重连后也不会再次登记。
	Stopping bool `json:"stopping"`
	// OfflineAction 是本机代理已受理的下线动作，取值为 drain、deregister 或空。
	OfflineAction string `json:"offline_action"`
	// RemoteConfirmed 表示 Consul 已确认该动作，不能据此判断所有代理已停止投递。
	RemoteConfirmed bool `json:"remote_confirmed"`
	// GracePeriod 是请求摘流时使用的宽限期，与本地 gRPC 排空时限独立。
	GracePeriod string `json:"grace_period"`

	// BaseURL 是 SDK 向本机代理发送登记和下线请求的管理地址。
	BaseURL string `json:"base_url"`
	// LastConnectedAt 是最近一次建立或恢复监听连接的时间。
	LastConnectedAt string `json:"last_connected_at"`
	// LastDisconnectedAt 是最近一次监听连接断开的时间。
	LastDisconnectedAt string `json:"last_disconnected_at"`
	// DisconnectCount 是本次服务运行期间累计观测到的断连次数。
	DisconnectCount int `json:"disconnect_count"`

	// LastEventType 是最近一次监听事件的类型，包含心跳事件。
	LastEventType string `json:"last_event_type"`
	// LastEventId 是最近一次 SSE 事件的标识。
	LastEventId string `json:"last_event_id"`
	// LastEventAt 优先取事件生成时间，缺失时取 SDK 收到事件的时间。
	LastEventAt string `json:"last_event_at"`

	// RegisterReplayCount 是累计登记成功次数，包含首次登记和重连重放。
	RegisterReplayCount int `json:"register_replay_count"`
	// RegisterReplayFailureCount 是累计登记失败次数，重试成功后仍保留。
	RegisterReplayFailureCount int `json:"register_replay_failure_count"`

	// LastErrorKind 是最近一次错误的分类，便于区分监听、登记或管理接口故障。
	LastErrorKind string `json:"last_error_kind"`
	// LastError 是最近一次错误的描述，登记成功后与分类和时间一并清空。
	LastError string `json:"last_error"`
	// LastErrorAt 是 SDK 记录该错误的时间。
	LastErrorAt string `json:"last_error_at"`
}

// buildSidecarStatus 从同一份 SDK 快照中选取管理端口公开的字段。
func buildSidecarStatus(status agent.Status) sidecarStatus {
	return sidecarStatus{
		// 当前连接和登记状态。
		Connected:       status.Connected,
		Registered:      status.Registered,
		State:           string(status.State),
		LeaseStatus:     string(status.LeaseStatus),
		IsolationReason: status.IsolationReason,

		// 接管实例和构建能力。
		AgentRunId:       status.AgentRunId,
		SlotGeneration:   status.SlotGeneration,
		LastServiceName:  status.LastServiceName,
		LastServicePort:  status.LastServicePort,
		CapabilityDigest: status.CapabilityDigest,

		// 摘流与注销进度。
		Stopping:        status.Stopping,
		OfflineAction:   string(status.OfflineAction),
		RemoteConfirmed: status.RemoteConfirmed,
		GracePeriod:     status.GracePeriod,

		// 管理地址和连接记录。
		BaseURL:            status.BaseURL,
		LastConnectedAt:    status.LastConnectedAt,
		LastDisconnectedAt: status.LastDisconnectedAt,
		DisconnectCount:    status.DisconnectCount,

		// 最近的监听事件。
		LastEventType: status.LastEventType,
		LastEventId:   status.LastEventId,
		LastEventAt:   status.LastEventAt,

		// 登记和重放统计。
		RegisterReplayCount:        status.RegisterReplayCount,
		RegisterReplayFailureCount: status.RegisterReplayFailureCount,

		// 最近一次错误。
		LastErrorKind: status.LastErrorKind,
		LastError:     status.LastError,
		LastErrorAt:   status.LastErrorAt,
	}
}
