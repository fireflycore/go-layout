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

// 下线失败只记录一条带实例身份和完整错误的退出日志。
func TestAppShutdownErrors(t *testing.T) {
	offline := &agent.AgentRunError{
		Stage: agent.AgentRunStageAgentShutdown,
		Err:   context.DeadlineExceeded,
	}
	local := errors.New("local shutdown failed")
	conflict := &agent.AgentRunError{
		Stage: agent.AgentRunStageAgentShutdown,
		Err:   agent.ErrOwnershipChanged,
	}
	for _, tc := range []struct {
		name     string
		canceled bool
		err      error
		success  bool
	}{
		{"success", true, nil, true},
		{"requested cancellation", true, context.Canceled, true},
		{"unexpected cancellation", false, context.Canceled, false},
		{"cancellation with cleanup failure", true, errors.Join(context.Canceled, local), false},
		{"connection timeout", true, offline, false},
		{"ordinary failure", false, offline, false},
		{"mixed failure", true, errors.Join(offline, local), false},
		{"ownership conflict", true, conflict, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			core, logs := observer.New(zap.InfoLevel)
			cfg := &conf.BootstrapConfig{}
			cfg.Service.Name = "demo"
			cfg.App.InstanceId = "instance-1"
			app := &App{
				BootstrapConfig: cfg,
				Logger:          logger.NewServerLogger(zap.New(core)),
			}
			got := app.finishRun(ctx, tc.err)
			entries := logs.All()
			if len(entries) != 1 {
				t.Fatalf("退出日志应只有一条，实际为 %v", entries)
			}
			entry := entries[0]
			fields := entry.ContextMap()
			if fields["service_name"] != "demo" || fields["service_instance_id"] != "instance-1" {
				t.Fatalf("缺少实例身份 %v", fields)
			}
			if tc.success {
				if got != nil || entry.Level != zap.InfoLevel || entry.Message != "service stopped" || fields["error"] != nil {
					t.Fatalf("正常退出返回 %v，日志 %v", got, entry)
				}
			} else if got != tc.err || entry.Level != zap.ErrorLevel || entry.Message != "service exited with error" || fields["error"] != tc.err.Error() {
				t.Fatalf("退出错误丢失，返回 %v，日志 %v", got, entry)
			}
		})
	}
}
