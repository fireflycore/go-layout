# 核心概念与代码映射

## Demo 的三种数据结构

| 数据结构 | 定义位置 | 用途 |
| --- | --- | --- |
| RPC 消息 | Buf 生成的 `dep/protobuf/gen/acme/demo/v1` | `pb.CreateDemoRequest` 等请求和 `pb.Demo` 等响应承载对外协议 |
| 业务模型 | [internal/biz/model](../internal/biz/model/demo.go) | `model.Demo` 表达业务记录，`DemoListQuery` 限定查询范围，`DemoUpdate` 限定可修改字段 |
| 持久化实体 | [internal/data/entity](../internal/data/entity/demo.go) | `entity.Demo` 定义表名、UUID 主键、索引、时间与软删除规则 |

[DemoService](../internal/service/demo.go) 校验请求并调用 [DemoUseCase](../internal/biz/demo.go)。用例从可信上下文补齐用户、应用和租户信息，按业务需要调用仓储。数据库实体、事务句柄和软删除标记保留在 Data 层。

## 消息与业务模型的转换

[DemoConvert](../internal/biz/convert/demo.go) 由 Biz 声明。以下是接口签名，生成指令见源文件。

```go
type DemoConvert interface {
    ToCreate(row *pb.CreateDemoRequest) *model.Demo
    ToListQuery(request *pb.GetDemoListRequest) *model.DemoListQuery
    ToUpdate(request *pb.UpdateDemoRequest) *model.DemoUpdate
    ToRow(row *model.Demo) *pb.Demo
    ToList(rows []*model.Demo) []*pb.Demo
}
```

执行 `make dto` 后，Goverter 在 `dep/dto` 生成实现。[NewDemoDTO](../internal/dto/demo.go) 以接口类型返回转换器。转换器不读取身份，也不访问存储。创建归属和列表范围由用例确定，更新模型只开放标题、描述、正文、状态和排序字段。

## 用例与仓储

[DemoRepo](../internal/biz/repo/demo.go) 约定用例需要的读写能力。以下为部分方法。

```go
type DemoRepo interface {
    CreateDemo(ctx context.Context, row *model.Demo) error
    GetDemoList(ctx context.Context, query *model.DemoListQuery) ([]*model.Demo, int64)
    GetDemoInfo(ctx context.Context, id string) (*model.Demo, error)
    UpdateDemo(ctx context.Context, change *model.DemoUpdate) error
    // 其余方法见接口定义。
}
```

[NewDemoRepo](../internal/data/demo.go) 返回 `repo.DemoRepo`。创建时仓储将业务字段写入实体，成功后回填主键和时间。查询时用实体指定表和软删除条件，直接将行映射到业务模型，省去逐行复制。详见[数据流与事务](data-flow.md)。

## 事件能力

事件驱动服务也在 `biz/repo` 定义所需能力。`event/publish` 实现发布和回执读取接口，`event/handle` 把订阅消息交给用例，`event/worker` 调度核对任务。业务表的读写、加锁和远程查询仍由 Data 层完成。默认模板仅预留[事件目录和接入说明](architecture.md#业务服务的事件分层)。
