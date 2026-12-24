package model

import "time"

// Demo 承载用例创建和查询的业务数据。表名、索引与软删除标记由 Data 层管理。
type Demo struct {
	// Id 是创建成功后由仓储回填的主键。
	Id string `json:"id"`
	// CreatedAt 是记录创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 是最近一次更新时间，未赋值时保留零值。
	UpdatedAt time.Time `json:"updated_at"`

	// Title 是示例标题。
	Title string `json:"title"`
	// Description 是示例描述。
	Description string `json:"description"`
	// Content 是示例正文内容。
	Content string `json:"content"`
	// Status 表示示例状态。
	Status uint32 `json:"status"`
	// Sort 表示示例排序值。
	Sort uint32 `json:"sort"`

	// UserId 标识所属用户。
	UserId string `json:"user_id"`
	// AppId 标识所属应用。
	AppId string `json:"app_id"`
	// TenantId 标识所属租户。
	TenantId string `json:"tenant_id"`
}

// DemoListQuery 合并可信身份限定的查询范围和请求中的分页条件。
type DemoListQuery struct {
	// UserId 限定当前用户的记录。
	UserId string
	// AppId 限定用户当前登录的应用。
	AppId string
	// SearchKey 按标题模糊匹配，空值表示不筛选标题。
	SearchKey string
	// Page 是请求的页码。
	Page uint64
	// PageSize 是每页请求的记录数。
	PageSize uint64
}

// DemoUpdate 只包含目标主键和允许修改的字段。空字符串和数值零表示未提供变更。
type DemoUpdate struct {
	// Id 定位需要锁定的记录。
	Id string
	// Title 是新标题。
	Title string
	// Description 是新描述。
	Description string
	// Content 是新正文。
	Content string
	// Status 是新状态。
	Status uint32
	// Sort 是新的排序值。
	Sort uint32
}
