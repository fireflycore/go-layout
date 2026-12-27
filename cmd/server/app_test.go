package main

import (
	"context"
	"errors"
	"go-layout/internal/conf"
	"testing"

	"github.com/fireflycore/go-consul/agent"
	"github.com/fireflycore/go-micro/logger"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// 旧模板在主动取消后会吞掉管理口断连。未确认下线和业务关闭超时都应返回给进程。
func TestAppShutdownErrors(t *testing.T) {
	offline := &agent.AgentRunError{
		Stage: agent.AgentRunStageAgentShutdown,
		Err:   context.DeadlineExceeded,
	}
	local := errors.New("local shutdown failed")
	for _, tc := range []struct {
		name     string
		canceled bool
		err      error
		warning  bool
	}{
		{
			name:     "success",
			canceled: true,
			err:      nil,
			warning:  false,
		},
		{
			name:     "connection timeout",
			canceled: true,
			err:      offline,
			warning:  true,
		},
		{
			name:     "ordinary failure",
			canceled: false,
			err:      offline,
			warning:  false,
		},
		{
			name:     "mixed failure",
			canceled: true,
			err:      errors.Join(offline, local),
			warning:  false,
		},
		{
			name:     "ownership conflict",
			canceled: true,
			err: &agent.AgentRunError{
				Stage: agent.AgentRunStageAgentShutdown,
				Err:   agent.ErrOwnershipChanged,
			},
			warning: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			core, logs := observer.New(zap.WarnLevel)
			app := &App{
				BootstrapConfig: &conf.BootstrapConfig{},
				Logger:          logger.NewServerLogger(zap.New(core)),
			}
			if got := app.finishRun(ctx, tc.err); got != tc.err {
				t.Fatalf("shutdown error changed: %v", got)
			}
			if (logs.FilterMessage("failed to notify sidecar during service shutdown").Len() == 1) != tc.warning {
				t.Fatal("incorrect warning")
			}
		})
	}
}
