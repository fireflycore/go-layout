package data_test

import (
	"context"
	"errors"
	"go-layout/internal/data"
	"slices"
	"strings"
	"testing"

	"github.com/fireflycore/gormx/tx"
)

func TestDemoTransactionBoundaries(t *testing.T) {
	db := &demoDB{}
	manager, d := db.setup(t)
	local := data.NewTransaction(d)
	demos := data.NewDemoRepo(d)
	for _, outer := range []func(context.Context, func(context.Context) error) error{local.ExecRootTx, manager.InTx} {
		db.calls = nil
		err := outer(t.Context(), func(ctx context.Context) error {
			err := local.ExecRootTx(ctx, func(context.Context) error {
				t.Fatal("root operation ran inside an existing transaction")
				return nil
			})
			if !errors.Is(err, tx.ErrExternalTxActive) {
				t.Fatalf("nested root transaction: %v", err)
			}
			return local.ExecTx(ctx, func(inner context.Context) error {
				return demos.DeleteDemo(inner, demoId)
			})
		})
		if err != nil || !slices.EqualFunc(db.calls, []string{"begin", "UPDATE ", "commit"}, strings.Contains) {
			t.Fatalf("err=%v calls=%v", err, db.calls)
		}
	}
}
