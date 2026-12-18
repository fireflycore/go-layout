package data

import (
	"context"
	"go-layout/internal/biz/repo"

	"github.com/fireflycore/gormx/tx"
	"gorm.io/gorm"
)

type transaction struct {
	data *Data
}

func NewTransaction(data *Data) repo.Transaction {
	return &transaction{data: data}
}

// ExecTx 复用调用方的本地或事件事务。
func (r *transaction) ExecTx(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(repo.TransactionContextKey{}) != nil || r.data.events.IsActiveTx(ctx) {
		return fn(ctx)
	}

	db := r.data.DB(ctx)
	if db.Error != nil {
		return db.Error
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, repo.TransactionContextKey{}, tx))
	})
}

// ExecRootTx 要求返回成功时事务已提交。
func (r *transaction) ExecRootTx(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(repo.TransactionContextKey{}) != nil || r.data.events.IsActiveTx(ctx) {
		return tx.ErrExternalTxActive
	}
	return r.ExecTx(ctx, fn)
}
