package data_test

import (
	"context"
	"errors"
	pb "go-layout/dep/protobuf/gen/acme/demo/v1"
	"go-layout/internal/biz"
	"go-layout/internal/biz/model"
	"go-layout/internal/data"
	"go-layout/internal/data/entity"
	"go-layout/internal/dto"
	"go-layout/internal/service"
	"slices"
	"strings"
	"testing"

	micro "github.com/fireflycore/go-micro/service"
	"github.com/fireflycore/gormx/tx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

// 创建时经过实际 DTO、用例和仓储，验证写入的实体只使用可信身份作为归属。
func TestDemoCreateMapping(t *testing.T) {
	db := &demoDB{}
	_, d := db.setup(t)
	user := &micro.UserContext{
		UserId:   "019adead-2026-7f00-8000-000000000002",
		AppId:    "019adead-2026-7f00-8000-000000000003",
		TenantId: "019adead-2026-7f00-8000-000000000004",
	}
	ctx := micro.WithContext(t.Context(), &micro.Context{UserContext: user})
	request := &pb.CreateDemoRequest{
		Title:       "title",
		Description: "description",
		Content:     "body",
		Status:      1,
		Sort:        2,
	}
	var inserted *entity.Demo
	err := d.DB(ctx).Callback().Create().After("gorm:create").Register("test:demo", func(tx *gorm.DB) {
		inserted, _ = tx.Statement.Dest.(*entity.Demo)
	})
	if err != nil {
		t.Fatal(err)
	}
	uc := biz.NewDemoUseCase(dto.NewDemoDTO(), data.NewDemoRepo(d))
	if err := uc.CreateDemo(ctx, request); err != nil {
		t.Fatal(err)
	}
	if inserted == nil || inserted.Id != demoId || inserted.UserId != user.UserId ||
		inserted.AppId != user.AppId || inserted.TenantId != user.TenantId ||
		inserted.Title != request.Title || inserted.Description != request.Description ||
		inserted.Content != request.Content || inserted.Status != request.Status || inserted.Sort != request.Sort {
		t.Fatalf("unexpected demo entity: %+v", inserted)
	}
}

func TestDemoCreateFailureLeavesModelUnchanged(t *testing.T) {
	failure := errors.New("insert failed")
	db := &demoDB{execErr: failure}
	_, d := db.setup(t)
	row := model.Demo{Title: "new"}
	before := row
	err := data.NewDemoRepo(d).CreateDemo(t.Context(), &row)
	if !errors.Is(err, failure) || row != before {
		t.Fatalf("failed insert: row=%+v err=%v", row, err)
	}
}

func TestUpdateDemoTransaction(t *testing.T) {
	writeErr := errors.New("update failed")
	for _, tc := range []struct {
		name  string
		title string
		err   error
		want  []string
	}{
		{
			name:  "changed",
			title: "new",
			want:  []string{"begin", "FOR UPDATE", `SET "title"=$1,"updated_at"=$2 WHERE`, "commit"},
		},
		{
			name:  "unchanged",
			title: "old",
			want:  []string{"begin", "FOR UPDATE", "commit"},
		},
		{
			name:  "write failed",
			title: "new",
			err:   writeErr,
			want:  []string{"begin", "FOR UPDATE", "UPDATE ", "rollback"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &demoDB{execErr: tc.err}
			_, d := db.setup(t)
			uc := biz.NewDemoUseCase(dto.NewDemoDTO(), data.NewDemoRepo(d))
			err := uc.UpdateDemo(t.Context(), &pb.UpdateDemoRequest{
				Id:    demoId,
				Title: tc.title,
			})
			if !errors.Is(err, tc.err) || !slices.EqualFunc(db.calls, tc.want, strings.Contains) {
				t.Fatalf("err=%v calls=%v", err, db.calls)
			}
		})
	}
}

func TestDemoJoinsOuterTransaction(t *testing.T) {
	db := &demoDB{}
	manager, d := db.setup(t)
	demos := data.NewDemoRepo(d)
	uc := biz.NewDemoUseCase(dto.NewDemoDTO(), demos)
	failure := errors.New("outer operation failed")
	err := manager.InTx(t.Context(), func(ctx context.Context) error {
		row := &model.Demo{
			Title:    "old",
			UserId:   "019adead-2026-7f00-8000-000000000002",
			AppId:    "019adead-2026-7f00-8000-000000000003",
			TenantId: "019adead-2026-7f00-8000-000000000004",
		}
		if err := demos.CreateDemo(ctx, row); err != nil {
			return err
		}
		if row.Id != demoId || row.CreatedAt.IsZero() || row.UpdatedAt.IsZero() {
			return errors.New("missing generated demo UUID or timestamps")
		}
		if err := uc.UpdateDemo(ctx, &pb.UpdateDemoRequest{
			Id:    row.Id,
			Title: "new",
		}); err != nil {
			return err
		}
		return failure
	})
	want := []string{"begin", "INSERT ", "FOR UPDATE", "UPDATE ", "rollback"}
	if !errors.Is(err, failure) || !slices.EqualFunc(db.calls, want, strings.Contains) {
		t.Fatalf("err=%v calls=%v", err, db.calls)
	}
}

func TestDemoRejectsInvalidTransaction(t *testing.T) {
	db := &demoDB{}
	manager, d := db.setup(t)
	demos := data.NewDemoRepo(d)
	other, _ := new(demoDB).setup(t)
	err := other.InTx(t.Context(), func(ctx context.Context) error {
		if err := demos.UpdateDemo(ctx, &model.DemoUpdate{Id: demoId}); !errors.Is(err, tx.ErrDBMismatch) {
			t.Fatalf("foreign update: %v", err)
		}
		if err := manager.InTx(ctx, func(context.Context) error {
			t.Fatal("foreign callback ran")
			return nil
		}); !errors.Is(err, tx.ErrDBMismatch) {
			t.Fatalf("foreign transaction: %v", err)
		}
		return demos.DeleteDemo(ctx, demoId)
	})
	if !errors.Is(err, tx.ErrDBMismatch) || db.opened {
		t.Fatalf("foreign transaction: err=%v calls=%v", err, db.calls)
	}

	var expired context.Context
	err = manager.InTx(t.Context(), func(ctx context.Context) error {
		expired = ctx
		_, err := demos.GetDemoInfo(ctx, demoId)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := demos.GetDemoInfo(expired, demoId); !errors.Is(err, tx.ErrTxExpired) {
		t.Fatalf("expired transaction: %v", err)
	}
}

func TestDemoQueryAndDeleteErrors(t *testing.T) {
	failure := errors.New("database failed")
	db := &demoDB{}
	_, d := db.setup(t)
	uc := biz.NewDemoUseCase(dto.NewDemoDTO(), data.NewDemoRepo(d))
	srv := service.NewDemoService(uc)
	user := &micro.UserContext{
		UserId: "019adead-2026-7f00-8000-000000000002",
		AppId:  "019adead-2026-7f00-8000-000000000003",
	}
	ctx := micro.WithContext(t.Context(), &micro.Context{UserContext: user})
	request := &pb.GetDemoListRequest{
		SearchKey: "old",
		Page:      2,
		PageSize:  10,
	}
	list, err := srv.GetDemoList(ctx, request)
	if err != nil || list.Total != 1 || len(list.List) != 1 || list.List[0].Title != "old" ||
		list.List[0].Id != demoId || list.List[0].Description != "keep" || list.List[0].Status != 1 || list.List[0].Sort != 2 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if len(db.calls) != 2 || !strings.Contains(db.calls[1], "ORDER BY sort ASC, id ASC") || !strings.Contains(db.calls[1], "OFFSET") {
		t.Fatalf("unexpected pagination: %v", db.calls)
	}
	for _, query := range db.calls {
		for _, part := range []string{`FROM "demo"`, "user_id = $", "app_id = $", "title LIKE $", "deleted_at"} {
			if !strings.Contains(query, part) {
				t.Fatalf("missing %q: %s", part, query)
			}
		}
	}

	if row, err := uc.GetDemoInfo(ctx, demoId); err != nil || row.Id != demoId || row.Title != "old" || row.Author != nil ||
		row.CreatedAt != "2026-01-01T12:30:59.245Z" || row.UpdatedAt != "" {
		t.Fatalf("detail=%v err=%v", row, err)
	}
	if detail := db.calls[len(db.calls)-1]; !strings.Contains(detail, `FROM "demo"`) || !strings.Contains(detail, "deleted_at") {
		t.Fatalf("unexpected detail query: %s", detail)
	}
	calls := len(db.calls)
	anonymous := micro.WithContext(t.Context(), &micro.Context{})
	for _, ctx := range []context.Context{t.Context(), anonymous} {
		if list, err := srv.GetDemoList(ctx, request); err != nil || list.Total != 0 || len(list.List) != 0 {
			t.Fatalf("missing user: list=%v err=%v", list, err)
		}
	}
	if err := uc.CreateDemo(anonymous, &pb.CreateDemoRequest{Title: "new"}); status.Code(err) != codes.Unauthenticated || len(db.calls) != calls {
		t.Fatalf("missing user: create=%v calls=%v", err, db.calls[calls:])
	}

	db.readErr = failure
	if list, err := srv.GetDemoList(ctx, request); err != nil || list.Total != 1 || len(list.List) != 0 {
		t.Fatalf("page read: list=%v err=%v", list, err)
	}
	if _, err := uc.GetDemoInfo(ctx, demoId); !errors.Is(err, failure) {
		t.Fatalf("detail: %v", err)
	}
	db.readErr = nil
	db.countErr = failure
	db.execErr = failure
	if list, err := srv.GetDemoList(ctx, request); err != nil || list.Total != 0 || len(list.List) != 0 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if count, err := srv.GetDemoCount(ctx, &pb.GetDemoCountRequest{}); err != nil || count.Data != 0 {
		t.Fatalf("count=%v err=%v", count, err)
	}
	if _, err := srv.DeleteDemo(ctx, &pb.DeleteDemoRequest{Id: demoId}); !errors.Is(err, failure) {
		t.Fatalf("delete: %v", err)
	}
}

func TestDemoNotFound(t *testing.T) {
	db := &demoDB{missing: true}
	_, d := db.setup(t)
	demos := data.NewDemoRepo(d)
	_, readErr := demos.GetDemoInfo(t.Context(), demoId)
	updateErr := demos.UpdateDemo(t.Context(), &model.DemoUpdate{
		Id:    demoId,
		Title: "new",
	})
	for _, err := range []error{readErr, updateErr} {
		if status.Code(err) != codes.NotFound || !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("missing record: %v", err)
		}
	}
	if db.calls[len(db.calls)-1] != "rollback" {
		t.Fatalf("missing record did not roll back: %v", db.calls)
	}
}

func TestDemoTransactionBoundaries(t *testing.T) {
	db := &demoDB{}
	manager, d := db.setup(t)
	demos := data.NewDemoRepo(d)
	for _, outer := range []func(context.Context, func(context.Context) error) error{manager.InRootTx, manager.InTx} {
		db.calls = nil
		err := outer(t.Context(), func(ctx context.Context) error {
			err := manager.InRootTx(ctx, func(context.Context) error {
				t.Fatal("root operation ran inside an existing transaction")
				return nil
			})
			if !errors.Is(err, tx.ErrExternalTxActive) {
				t.Fatalf("nested root transaction: %v", err)
			}
			return manager.InTx(ctx, func(inner context.Context) error {
				return demos.DeleteDemo(inner, demoId)
			})
		})
		if err != nil || !slices.EqualFunc(db.calls, []string{"begin", "UPDATE ", "commit"}, strings.Contains) {
			t.Fatalf("err=%v calls=%v", err, db.calls)
		}
	}
}

func TestInTxRollbackOnly(t *testing.T) {
	db := &demoDB{}
	manager, deps := db.setup(t)
	cause := errors.New("nested write rejected")
	err := manager.InTx(t.Context(), func(ctx context.Context) error {
		if _, err := manager.TxDB(ctx); err != nil {
			return err
		}
		if err := manager.RegisterAfterCommit(ctx, func(context.Context) {
			t.Error("callback ran after rollback")
		}); err != nil {
			return err
		}
		err := manager.InTx(ctx, func(inner context.Context) error {
			if err := data.NewDemoRepo(deps).DeleteDemo(inner, demoId); err != nil {
				return err
			}
			return cause
		})
		if err != cause {
			t.Fatalf("inner error = %v", err)
		}
		return nil
	})
	if !errors.Is(err, tx.ErrRollbackOnly) || !errors.Is(err, cause) ||
		!slices.EqualFunc(db.calls, []string{"begin", "UPDATE ", "rollback"}, strings.Contains) {
		t.Fatalf("err=%v calls=%v", err, db.calls)
	}
}
