package repo

import "context"

// TransactionContextKey 在同一服务的仓储间传递本地事务。
type TransactionContextKey struct{}

// Transaction 协调同库的多次仓储操作。
type Transaction interface {
	// ExecTx 复用调用方事务，没有事务时用 GORM 开启本地事务。
	ExecTx(ctx context.Context, fn func(context.Context) error) error
	// ExecRootTx 用于提交后立即通知外部服务的入口，禁止在外层尚未提交时通知。
	ExecRootTx(ctx context.Context, fn func(context.Context) error) error
}
