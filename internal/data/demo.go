package data

import (
	"context"
	"errors"
	pb "go-layout/dep/protobuf/gen/acme/demo/v1"
	"go-layout/internal/biz/repo"
	"go-layout/internal/data/entity"
	ierror "go-layout/internal/error"
	"maps"

	"github.com/fireflycore/go-micro/service"
	"github.com/fireflycore/go-utils/structx"
	"github.com/fireflycore/gormx/scope"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type demoRepo struct {
	data *Data
}

func NewDemoRepo(data *Data) repo.DemoRepo {
	return &demoRepo{data: data}
}

func (r *demoRepo) CreateDemo(ctx context.Context, row *entity.Demo) error {
	return r.data.DB(ctx).Create(row).Error
}

func (r *demoRepo) GetDemoList(ctx context.Context, user *service.UserContext, request *pb.GetDemoListRequest) ([]*entity.Demo, int64) {
	var rows []*entity.Demo
	var total int64

	query := r.data.DB(ctx).Model(&entity.Demo{})
	query.Where("user_id = ?", user.UserId)
	query.Where("app_id = ?", user.AppId)
	if request.SearchKey != "" {
		query.Where("title LIKE ?", "%"+request.SearchKey+"%")
	}

	query.Count(&total)
	query.Scopes(scope.WithPagination(request.Page, request.PageSize))
	query.Order("sort ASC, id ASC").Find(&rows)

	return rows, total
}

func (r *demoRepo) GetDemoInfo(ctx context.Context, id string) (*entity.Demo, error) {
	var row entity.Demo
	err := r.data.DB(ctx).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ierror.DemoNotFound.Wrap(err)
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpdateDemo 锁定当前记录，确保比较和更新基于同一份数据。
func (r *demoRepo) UpdateDemo(ctx context.Context, request *pb.UpdateDemoRequest) error {
	db := r.data.DB(ctx)
	if db.Error != nil {
		return db.Error
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var current entity.Demo
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", request.Id).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ierror.DemoNotFound.Wrap(err)
		}
		if err != nil {
			return err
		}

		// Demo 的更新协议把空字符串和数值零视为未传入。
		updates := structx.DiffStruct(current, request, []string{"Id"})
		maps.DeleteFunc(updates, func(_ string, value any) bool {
			return value == "" || value == uint32(0)
		})
		if len(updates) == 0 {
			return nil
		}
		return tx.Model(&current).Updates(updates).Error
	})
}

func (r *demoRepo) DeleteDemo(ctx context.Context, id string) error {
	return r.data.DB(ctx).Where("id = ?", id).Delete(&entity.Demo{}).Error
}

func (r *demoRepo) GetDemoCount(ctx context.Context, status *uint32) int64 {
	var count int64

	query := r.data.DB(ctx).Model(&entity.Demo{})
	if status != nil {
		query.Where("status = ?", *status)
	}
	query.Count(&count)

	return count
}
