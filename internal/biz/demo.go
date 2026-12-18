package biz

import (
	"context"
	pb "go-layout/dep/protobuf/gen/acme/demo/v1"
	"go-layout/internal/biz/convert"
	"go-layout/internal/biz/repo"

	"github.com/fireflycore/go-micro/service"
)

// DemoUseCase 编排身份读取、数据转换和仓储调用。
type DemoUseCase struct {
	dto  convert.DemoConvert
	repo repo.DemoRepo
}

// NewDemoUseCase 创建 Demo UseCase。
func NewDemoUseCase(dto convert.DemoConvert, repo repo.DemoRepo) *DemoUseCase {
	return &DemoUseCase{
		dto:  dto,
		repo: repo,
	}
}

// CreateDemo 创建 Demo 数据。
func (uc *DemoUseCase) CreateDemo(ctx context.Context, request *pb.CreateDemoRequest) error {
	// 此用例必须有用户；双身份正常读取用户，纯服务或匿名请求由框架统一拒绝。
	user, err := service.RequireUserFromContext(ctx)
	if err != nil {
		return err
	}

	// 先把请求转换成实体，再由上下文补齐租户、应用和用户边界。
	row := uc.dto.ToCreate(request)
	row.AppId = user.AppId
	row.UserId = user.UserId
	row.TenantId = user.TenantId

	return uc.repo.CreateDemo(ctx, row)
}

// GetDemoList 仅查询当前用户的数据，缺少用户身份时直接返回空分页。
func (uc *DemoUseCase) GetDemoList(ctx context.Context, request *pb.GetDemoListRequest) *pb.GetDemoListResponse {
	sc, ok := service.FromContext(ctx)
	if !ok || sc.UserContext == nil {
		return &pb.GetDemoListResponse{}
	}

	rows, total := uc.repo.GetDemoList(ctx, sc.UserContext, request)
	return &pb.GetDemoListResponse{
		Total: total,
		List:  uc.dto.ToList(rows),
	}
}

// GetDemoInfo 查询单个 Demo 详情。
func (uc *DemoUseCase) GetDemoInfo(ctx context.Context, id string) (*pb.Demo, error) {
	row, err := uc.repo.GetDemoInfo(ctx, id)
	if err != nil {
		return nil, err
	}
	return uc.dto.ToRow(row), nil
}

// UpdateDemo 更新 Demo 数据。
func (uc *DemoUseCase) UpdateDemo(ctx context.Context, request *pb.UpdateDemoRequest) error {
	return uc.repo.UpdateDemo(ctx, request)
}

// DeleteDemo 删除 Demo 数据。
func (uc *DemoUseCase) DeleteDemo(ctx context.Context, id string) error {
	return uc.repo.DeleteDemo(ctx, id)
}

// GetDemoCount 统计 Demo 数量。
func (uc *DemoUseCase) GetDemoCount(ctx context.Context, status *uint32) int64 {
	return uc.repo.GetDemoCount(ctx, status)
}
