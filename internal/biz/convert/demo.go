package convert

import (
	pb "go-layout/dep/protobuf/gen/acme/demo/v1"
	"go-layout/internal/biz/model"
)

// DemoConvert 定义 Demo 的 RPC 消息与业务模型之间的转换规则。
//
// goverter:converter
// goverter:output:package :dto
// goverter:output:file @cwd/dep/dto/demo.go
// goverter:extend TimeToString
type DemoConvert interface {
	// ToCreate 提取业务字段，归属信息由用例从可信上下文补齐。
	// goverter:ignore Id CreatedAt UpdatedAt UserId AppId TenantId
	ToCreate(row *pb.CreateDemoRequest) *model.Demo

	// ToListQuery 只提取分页和搜索条件，用户及应用范围由用例确定。
	// goverter:ignore UserId AppId
	ToListQuery(request *pb.GetDemoListRequest) *model.DemoListQuery

	// ToUpdate 提取目标主键和可修改字段。
	ToUpdate(request *pb.UpdateDemoRequest) *model.DemoUpdate

	// ToRow 生成响应条目，未查询的作者信息保持为空。
	// goverter:ignore state unknownFields sizeCache Author
	ToRow(row *model.Demo) *pb.Demo

	// ToList 按查询顺序转换响应条目。
	ToList(rows []*model.Demo) []*pb.Demo
}
