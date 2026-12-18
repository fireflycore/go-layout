package repo

import (
	"context"
	pb "go-layout/dep/protobuf/gen/acme/demo/v1"
	"go-layout/internal/data/entity"

	"github.com/fireflycore/go-micro/service"
)

// DemoRepo 定义 Demo 仓储接口。
type DemoRepo interface {
	// CreateDemo 创建 Demo 记录。
	CreateDemo(ctx context.Context, row *entity.Demo) error
	// GetDemoList 按用户和应用分页查询，计数和列表允许降级。
	GetDemoList(ctx context.Context, user *service.UserContext, request *pb.GetDemoListRequest) ([]*entity.Demo, int64)
	// GetDemoInfo 按主键查询单个 Demo。
	GetDemoInfo(ctx context.Context, id string) (*entity.Demo, error)
	// UpdateDemo 锁定目标记录并更新有变化的字段。
	UpdateDemo(ctx context.Context, request *pb.UpdateDemoRequest) error
	// DeleteDemo 按主键删除 Demo。
	DeleteDemo(ctx context.Context, id string) error
	// GetDemoCount 按可选状态统计展示数量。
	GetDemoCount(ctx context.Context, status *uint32) int64
}
