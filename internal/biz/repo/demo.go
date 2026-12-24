package repo

import (
	"context"
	"go-layout/internal/biz/model"
)

// DemoRepo 定义用例所需的读写能力，持久化实体仅在 Data 层使用。
type DemoRepo interface {
	// CreateDemo 创建记录，成功后向 row 回填主键和时间。
	CreateDemo(ctx context.Context, row *model.Demo) error
	// GetDemoList 按用户和应用分页查询，计数和列表允许分别降级。
	GetDemoList(ctx context.Context, query *model.DemoListQuery) ([]*model.Demo, int64)
	// GetDemoInfo 按主键查询单个 Demo。
	GetDemoInfo(ctx context.Context, id string) (*model.Demo, error)
	// UpdateDemo 锁定目标记录并更新有变化的字段。
	UpdateDemo(ctx context.Context, change *model.DemoUpdate) error
	// DeleteDemo 按主键删除 Demo。
	DeleteDemo(ctx context.Context, id string) error
	// GetDemoCount 按可选状态统计展示数量。
	GetDemoCount(ctx context.Context, status *uint32) int64
}
