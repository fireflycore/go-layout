package convert

import (
	pb "go-layout/dep/protobuf/gen/acme/demo/v1"
	"go-layout/internal/data/entity"
)

// goverter:converter
// goverter:output:package :dto
// goverter:output:file @cwd/dep/dto/demo.go
// goverter:extend TimeToString
// DemoConvert 定义 Demo 在 Proto 与实体之间的转换规则。
type DemoConvert interface {
	// goverter:ignore TableUUID UserId AppId TenantId
	// ToCreate 把创建请求转换成 Demo 实体。
	ToCreate(row *pb.CreateDemoRequest) *entity.Demo

	// goverter:ignore state unknownFields sizeCache Author
	// goverter:map TableUUID.Id Id
	// goverter:map TableUUID.CreatedAt CreatedAt
	// goverter:map TableUUID.UpdatedAt UpdatedAt
	// ToRow 将实体转成详情，未查询的作者信息保持为空。
	ToRow(row *entity.Demo) *pb.Demo
	// ToList 将实体列表转成响应条目。
	ToList(rows []*entity.Demo) []*pb.Demo
}
