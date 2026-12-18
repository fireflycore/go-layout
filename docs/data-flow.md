# Demo 请求与本地事务

Service 负责校验请求，Biz 处理用户身份和业务编排，Data 通过 [Data.DB(ctx)](../internal/data/data.go) 访问 PostgreSQL。

## 本地事务

| 场景 | 入口 | 示例 |
| --- | --- | --- |
| 单次读写 | `r.data.DB(ctx)` | 创建、删除、详情 |
| 单仓储多步操作 | `db.Transaction(fn)` | 锁定记录、比较字段并更新 |
| 跨仓储操作 | `repo.Transaction.ExecTx` | 由业务起点决定提交或回滚 |
| 需要独立提交后再通知外部服务 | `repo.Transaction.ExecRootTx` | 已有外层事务时拒绝执行 |
| 事件或分布式事务接入 | `gormx/tx.Manager` | 业务记录和 Outbox 需要同库提交时使用 |

[ExecTx](../internal/data/transaction.go) 复用已有的本地事务或同库事件事务。回调内向所有仓储传递回调收到的上下文。回调结束后恢复使用外层上下文。跨库或已失效的事件事务会让写入失败，避免意外写入默认连接。

### 更新

[UpdateDemo](../internal/data/demo.go) 先检查 `r.data.DB(ctx)` 返回的错误，避免 GORM 开启事务时覆盖跨库或过期错误。随后在 `db.Transaction` 中用 `SELECT … FOR UPDATE` 锁定目标行，比较字段并写入。已有外层事务时，GORM 使用保存点，最终提交仍由外层决定。

`UpdateDemo` 使用 `structx.DiffStruct` 比较主键以外的字段，按 Demo 协议忽略空字符串和数值零。没有有效变更时跳过写入。如果业务需要显式清空字段，应先让请求协议能区分未传和值为空。

### 创建与删除

`CreateDemo` 通过 `service.RequireUserFromContext` 获取可信用户，由 `ToCreate` 将请求转成实体，再补齐用户、应用和租户字段。PostgreSQL 通过 `uuidv7()` 生成主键，GORM 将其回填到实体。

```go
func (r *demoRepo) CreateDemo(ctx context.Context, row *entity.Demo) error {
    return r.data.DB(ctx).Create(row).Error
}
```

`DeleteDemo` 按主键软删除。创建、更新、删除和单行详情均保留数据库错误。详情和更新遇到不存在或已软删除的记录时返回 [DemoNotFound](../internal/error/error.go)。

## 列表与详情

`GetDemoList` 缺少用户身份时直接返回空分页。正常请求按用户和应用过滤，支持标题搜索，按排序值和主键稳定分页。计数失败时总数为零，列表读取失败时保留已查到的总数。`GetDemoCount` 仅按可选状态统计，读取失败时返回零。这两种展示结果不应用于授权或写入决策。

Data 将查询结果读入 `entity.Demo`。Biz 调用 [DemoConvert](../internal/biz/convert/demo.go) 的 `ToRow` 或 `ToList` 生成 Proto 响应。这样 GORM 只解析业务表字段，未查询的 `Author` 保持为空。

修改转换接口后执行 `make dto`，修改依赖注入后执行 `wire ./cmd/server`。事务和查询回归测试见 [demo_test.go](../internal/data/demo_test.go)。

## 身份与授权上下文流转

当前模板使用以下 Firefly 身份头。

```text
x-firefly-user-authority
x-firefly-service-authority
x-firefly-authz-sign
```

入站时，Envoy ext_authz 调用 authz 完成权限判定。业务 gRPC 入口必须验证本跳 `x-firefly-authz-sign`，并与本地服务身份、实际方法和路径核对后建立可信上下文。缺少 `authz_verification` 或无法加载公钥时，服务不会开始业务监听。

出站时，`go-micro/invocation.UnaryInvoker` 根据允许列表重新构造 metadata，按需继承用户凭证，用当前服务的凭证设置 `x-firefly-service-authority`，不转发上一跳 `x-firefly-authz-sign`。管理端 `/info` 只读取凭证状态，不返回凭证原文。
