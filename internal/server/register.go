package server

import (
	"errors"
	"go-layout/internal/conf"

	"github.com/fireflycore/go-consul/agent"
)

// NewSidecarAgent 组装服务身份和监听端口，由 SDK 初始化本机代理配置。
func NewSidecarAgent(bootstrapConfig *conf.BootstrapConfig) (*agent.Agent, error) {
	if bootstrapConfig == nil || bootstrapConfig.SidecarAgent == nil {
		return nil, errors.New("sidecar_agent is required")
	}
	serviceOpts := &agent.ServiceOptions{
		App:         bootstrapConfig.App,
		Kernel:      bootstrapConfig.Kernel,
		Service:     bootstrapConfig.Service,
		Protocol:    "grpc",
		ServerPort:  bootstrapConfig.ServerPort,
		ManagedPort: bootstrapConfig.ManagedPort,
	}

	return agent.New(serviceOpts, *bootstrapConfig.SidecarAgent)
}

// NewSidecarStatusProvider 暴露 sidecar 状态提供者给管理端口复用。
func NewSidecarStatusProvider(a *agent.Agent) SidecarStatusProvider {
	return a
}
