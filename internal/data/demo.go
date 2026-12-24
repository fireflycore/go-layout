package data

import (
	"context"
	"go-layout/internal/biz/model"
	"go-layout/internal/biz/repo"
	"go-layout/internal/data/entity"
	ierror "go-layout/internal/error"
	"maps"

	"github.com/fireflycore/go-utils/structx"
	"github.com/fireflycore/gormx"
	"github.com/fireflycore/gormx/scope"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// demoRepo 负责 Demo 表的读写和行锁。
type demoRepo struct {
	// data 提供当前事务或默认数据库连接。
	data *Data
}

// NewDemoRepo 将 Demo 表的访问实现提供给业务用例。
func NewDemoRepo(data *Data) repo.DemoRepo {
	return &demoRepo{data: data}
}

// CreateDemo 将业务字段写入实体，只有插入成功才回填数据库生成的值。
func (r *demoRepo) CreateDemo(ctx context.Context, row *model.Demo) error {
	record := &entity.Demo{
		Title:       row.Title,
		Description: row.Description,
		Content:     row.Content,
		Status:      row.Status,
		Sort:        row.Sort,
		UserId:      row.UserId,
		AppId:       row.AppId,
		TenantId:    row.TenantId,
	}
	if err := r.data.DB(ctx).Create(record).Error; err != nil {
		return err
	}
	row.Id = record.Id
	row.CreatedAt = record.CreatedAt
	row.UpdatedAt = record.UpdatedAt
	return nil
}

// GetDemoList 用实体限定表名和软删除条件，直接将查询结果映射到业务模型。
func (r *demoRepo) GetDemoList(ctx context.Context, filter *model.DemoListQuery) ([]*model.Demo, int64) {
	var rows []*model.Demo
	var total int64

	query := r.data.DB(ctx).Model(&entity.Demo{})
	query.Where("user_id = ?", filter.UserId)
	query.Where("app_id = ?", filter.AppId)
	if filter.SearchKey != "" {
		query.Where("title LIKE ?", "%"+filter.SearchKey+"%")
	}

	query.Count(&total)
	query.Scopes(scope.WithPagination(filter.Page, filter.PageSize))
	query.Order("sort ASC, id ASC").Find(&rows)

	return rows, total
}

// GetDemoInfo 按主键读取未删除的记录，保留查询失败的原始原因。
func (r *demoRepo) GetDemoInfo(ctx context.Context, id string) (*model.Demo, error) {
	var row model.Demo
	err := r.data.DB(ctx).Model(&entity.Demo{}).Where("id = ?", id).Take(&row).Error
	if err != nil {
		return nil, gormx.MapRecordNotFound(err, ierror.DemoNotFound.Wrap)
	}
	return &row, nil
}

// UpdateDemo 锁定当前记录，确保比较和更新基于同一份数据。
func (r *demoRepo) UpdateDemo(ctx context.Context, change *model.DemoUpdate) error {
	return r.data.tx.Transaction(ctx, func(tx *gorm.DB) error {
		var current entity.Demo
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", change.Id).Take(&current).Error
		if err != nil {
			return gormx.MapRecordNotFound(err, ierror.DemoNotFound.Wrap)
		}

		// Demo 的更新协议把空字符串和数值零视为未传入。
		updates := structx.DiffStruct(current, change, []string{"Id"})
		maps.DeleteFunc(updates, func(_ string, value any) bool {
			return value == "" || value == uint32(0)
		})
		if len(updates) == 0 {
			return nil
		}
		return tx.Model(&current).Updates(updates).Error
	})
}

// DeleteDemo 按主键软删除记录，复用调用方的事务。
func (r *demoRepo) DeleteDemo(ctx context.Context, id string) error {
	return r.data.DB(ctx).Where("id = ?", id).Delete(&entity.Demo{}).Error
}

// GetDemoCount 按可选状态统计展示数量，查询失败时返回零。
func (r *demoRepo) GetDemoCount(ctx context.Context, status *uint32) int64 {
	var count int64

	query := r.data.DB(ctx).Model(&entity.Demo{})
	if status != nil {
		query.Where("status = ?", *status)
	}
	query.Count(&count)

	return count
}
