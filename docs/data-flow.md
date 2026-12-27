# Demo 请求与本地事务

Service 负责校验请求，Biz 处理用户身份和业务编排，Data 通过 [Data.DB(ctx)](../internal/data/data.go) 访问 PostgreSQL。

## 本地事务

| 场景 | 入口 | 示例 |
| --- | --- | --- |
| 单次读写 | `r.data.DB(ctx)` | 创建、删除、详情 |
| 单仓储多步操作 | `r.data.tx.Transaction(ctx, fn)` | 锁定记录、比较字段并更新 |
| 跨仓储操作 | `uc.tx.InTx` | 由业务起点决定提交或回滚 |
| 需要独立提交后再通知外部服务 | `uc.tx.InRootTx` | 已有外层事务时拒绝执行 |
| 必须在事务内执行 | `r.data.tx.TxDB(ctx)` | 锁定快照或写入同库 Outbox，缺少事务时拒绝执行 |

[ProviderSet](../internal/data/core.go) 注册 `NewTxManager` 和 `NewTransaction`。前者为数据库创建一个 `*tx.Manager`，后者将该实例作为 `tx.Transaction` 返回。跨仓储用例在构造函数中声明 `tx tx.Transaction`，与 Data 及可选的 Outbox、Inbox 或分布式事务参与方共用同一个管理器。模板默认只装配本地事务。

回调内向所有仓储传递 `txCtx`，回调结束后使用外层上下文。遇到跨库或已失效的事务，`Data.DB(ctx)` 通过 GORM 的 `Error` 返回原始错误。必须持有活跃事务时直接检查 `TxDB(ctx)` 的返回值。

### 更新

[UpdateDemo](../internal/data/demo.go) 通过 `r.data.tx.Transaction` 取得事务句柄，用 `SELECT … FOR UPDATE` 锁定目标行，比较字段并写入。已有事务时复用同一连接。内层返回错误后，即使外层忽略错误，根事务也会回滚。需要局部失败后继续提交时，显式使用 `InSavePoint`。

`ToUpdate` 从请求中提取 `model.DemoUpdate`。仓储使用 `structx.DiffStruct` 比较主键以外的可修改字段，按 Demo 协议忽略空字符串和数值零。没有有效变更时跳过写入。如果业务需要显式清空字段，应先让请求协议能区分未传和值为空。

### 创建与删除

`CreateDemo` 通过 `service.RequireUserFromContext` 获取可信用户，由 `ToCreate` 将请求转成 `model.Demo`，再补齐用户、应用和租户字段。[仓储](../internal/data/demo.go) 显式写入 `entity.Demo`，由 PostgreSQL 的 `uuidv7()` 生成主键。插入成功后，仓储才把主键和时间回填到业务模型。存在外层事务时，最终提交仍由外层决定。

`DeleteDemo` 按主键软删除。创建、更新、删除和单行详情均保留数据库错误。详情和更新通过 `gormx.MapRecordNotFound` 把缺行错误映射为 [DemoNotFound](../internal/error/error.go)。

## 列表与详情

`GetDemoList` 缺少用户身份时直接返回空分页。正常请求由 `ToListQuery` 提取分页和搜索条件，Biz 从可信上下文补齐 `model.DemoListQuery` 的用户和应用范围。仓储按这两项过滤，支持标题搜索，按排序值和主键稳定分页。计数失败时总数为零，列表读取失败时保留已查到的总数。`GetDemoCount` 仅按可选状态统计，读取失败时返回零。这两种展示结果不应用于授权或写入决策。

Data 用 `Model(&entity.Demo{})` 指定表和软删除条件，将结果直接读入 `model.Demo`。Biz 调用 [DemoConvert](../internal/biz/convert/demo.go) 的 `ToRow` 或 `ToList` 生成 Proto 响应。这样 GORM 只解析业务表字段，未查询的 `Author` 保持为空。

修改转换接口后执行 `make dto`，修改依赖注入后执行 `wire ./cmd/server`。事务和查询回归测试见 [demo_test.go](../internal/data/demo_test.go)。

## 身份与授权上下文流转

当前模板使用以下 Firefly 身份头。

```text
x-firefly-user-authority
x-firefly-service-authority
x-firefly-authz-sign
```

入站时，Envoy ext_authz 调用 authz 完成权限判定。业务 gRPC 入口默认验证本跳 `x-firefly-authz-sign`，并与本地服务身份、实际方法和路径核对后建立可信上下文。[免验签方法](../README.md#grpc-免验签方法)保留本地服务和实际入口信息，不建立可信用户或上一跳服务身份。缺少 `authz_verification` 或无法加载公钥时，服务不会开始业务监听。

出站时，`go-micro/invocation.UnaryInvoker` 根据允许列表重新构造 metadata，按需继承用户凭证，用当前服务的凭证设置 `x-firefly-service-authority`，不转发上一跳 `x-firefly-authz-sign`。管理端 `/info` 只读取凭证状态，不返回凭证原文。
