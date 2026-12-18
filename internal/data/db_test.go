package data_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"go-layout/internal/data"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/fireflycore/gormx/tx"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const demoId = "019adead-2026-7f00-8000-000000000001"

// 每个测试只允许一条物理连接。事务中误用根连接会立即失败。
type demoDB struct {
	opened   bool
	calls    []string
	countErr error
	readErr  error
	missing  bool
	execErr  error
}

func (d *demoDB) Driver() driver.Driver                        { return d }
func (d *demoDB) Connect(context.Context) (driver.Conn, error) { return d.Open("") }
func (d *demoDB) Open(string) (driver.Conn, error) {
	if d.opened {
		return nil, errors.New("unexpected second connection")
	}
	d.opened = true
	return d, nil
}
func (*demoDB) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unexpected prepare") }
func (*demoDB) Close() error                        { return nil }
func (d *demoDB) Begin() (driver.Tx, error) {
	d.calls = append(d.calls, "begin")
	return d, nil
}
func (d *demoDB) Commit() error {
	d.calls = append(d.calls, "commit")
	return nil
}
func (d *demoDB) Rollback() error {
	d.calls = append(d.calls, "rollback")
	return nil
}
func (d *demoDB) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	d.calls = append(d.calls, query)
	if strings.HasPrefix(query, "INSERT ") {
		if d.execErr != nil {
			return nil, d.execErr
		}
		if !strings.Contains(query, `RETURNING "id"`) {
			return nil, errors.New("expected PostgreSQL to return the generated UUID")
		}
		return &demoRow{
			columns: []string{"id"},
			values:  []driver.Value{demoId},
		}, nil
	}
	if strings.Contains(query, "count(*)") {
		if d.countErr != nil {
			return nil, d.countErr
		}
		return &demoRow{
			columns: []string{"count"},
			values:  []driver.Value{int64(1)},
		}, nil
	}
	if d.readErr != nil {
		return nil, d.readErr
	}
	if d.missing {
		return &demoRow{columns: []string{"id"}}, nil
	}
	return &demoRow{
		columns: []string{"id", "title", "description", "status", "sort", "created_at"},
		values:  []driver.Value{demoId, "old", "keep", int64(1), int64(2), time.Date(2026, 1, 1, 12, 30, 59, 245000000, time.UTC)},
	}, nil
}
func (d *demoDB) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	d.calls = append(d.calls, query)
	return driver.RowsAffected(1), d.execErr
}

type demoRow struct {
	columns []string
	values  []driver.Value
}

func (r *demoRow) Columns() []string { return r.columns }
func (*demoRow) Close() error        { return nil }
func (r *demoRow) Next(dst []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dst, r.values)
	r.values = nil
	return nil
}

func (d *demoDB) setup(t *testing.T) (*tx.Manager, *data.Data) {
	t.Helper()
	conn := sql.OpenDB(d)
	t.Cleanup(func() { _ = conn.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.Discard,
	})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := data.NewTxManager(db)
	if err != nil {
		t.Fatal(err)
	}
	return manager, data.NewData(db, manager, nil, nil)
}
