package data_test

import (
	"errors"
	"go-layout/internal/data"
	"testing"

	"github.com/fireflycore/go-event-driven/natsx"
	"github.com/fireflycore/go-micro/logger"
	"go.uber.org/zap"
)

func TestOptionalNATS(t *testing.T) {
	log := logger.NewServerLogger(zap.NewNop())
	conn, cleanup, err := data.NewNATS(nil, log)
	if err != nil || conn != nil {
		t.Fatalf("unexpected connection without configuration: %v", err)
	}
	cleanup()
	if _, _, err := data.NewNATS(&natsx.Config{}, log); !errors.Is(err, natsx.ErrInvalidConfig) {
		t.Fatalf("invalid NATS configuration: %v", err)
	}
}
