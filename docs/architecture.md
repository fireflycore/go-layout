# 架构分层与依赖注入

本文档深入解析 `go-layout` 的分层架构实现细节，特别是 **Wire 依赖注入** 和 **配置管理** 在本模板中的具体落地方式。

## 架构概览

`service` 处理 gRPC 入口，`biz` 组织用例、业务规则与事务。用例通过 `biz/repo` 声明所需能力，通过 `biz/model` 与仓储交换数据。实现层依赖接口定义，用例无需导入具体实现。

| 业务需要的能力 | 实现位置 | 示例 |
| --- | --- | --- |
| 数据库、缓存、配置与远程调用 | `data` | [DemoRepo](../internal/data/demo.go) 负责持久化、行锁和查询投影 |
| 事务控制 | `data` | [NewTransaction](../internal/data/data.go) 将共享管理器提供为 `tx.Transaction` |
| 事件发布、按订阅查询回执 | `event/publish`，按需实现 | 将业务模型适配为 SDK 的 `Publish` 和 `WaitReceipt` 调用 |

[DemoConvert](../internal/biz/convert/demo.go) 只转换 RPC 消息与业务模型。GORM 实体、表名和软删除规则留在 Data 层。具体流程见[数据流与事务](data-flow.md)。

### 业务服务的事件分层

模板在 [internal/event](../internal/event/doc.go) 及以下子包中预留 `doc.go`。普通服务沿用默认 Wire 入口。启用事件的服务只实现需要的职责，其余子包保留说明即可。

| 目录 | 导入别名 | 负责的内容 |
| --- | --- | --- |
| `internal/event/model` | `em` | 产品、完整事件类型、描述符、逻辑订阅、聚合键和协议结果转换 |
| `internal/event/handle` | `eh` | 解码载荷，校验信封与快照，传递事务上下文，调用业务用例并转换处理结果 |
| `internal/event/publish` | `ep` | 实现 `biz/repo` 的发布和回执接口，校验并编码快照，生成发布参数，匹配指定订阅的结果 |
| `internal/event/worker` | `ew` | 调度业务核对，处理取消、空闲等待和日志。规则、重试条件和结果判定交给用例 |
| `internal/event` | `event` | `core.go` 提供 Wire 集合，`catalog.go` 集中注册事件，`application.go` 绑定资源并装配运行时 |

`service` 和 `event/handle` 分别适配 gRPC 请求与事件，二者直接调用 `biz`。业务用例负责事实、版本、摘要和事务，使用 `biz/model` 表达结果，用 `biz/repo` 声明依赖。业务拒绝由各入口转换为 gRPC 错误或拒绝回执，存储故障保留可重试语义。可复用已有的快照 Proto，不在 `event/model` 重抄消息字段。

`data` 建立连接和事务管理器，实现业务表读写、锁、投影、回执关联查询和远程核对。查询需要协议标识时可引用 `event/model`，该包保持独立，不依赖仓储实现或运行时装配。`event/publish` 直接调用 SDK 的 `Publish` 与 `WaitReceipt`。SDK 负责 Outbox、Inbox、回执、投递与隔离。业务事务传入同一个 `txCtx`，提交成功后才用外层上下文等回执。`server` 统一管理启动、就绪、状态和停机。

#### 启用事件的步骤

1. **准备资源**。将 `messaging/nats` 改为必填，提前准备事件表、产品与环境对应的事件流、回执流和所需的持久消费者。数据库的 `cfg.WithAutoMigrate(false)` 和 SDK 的 `bindings.WithAutoMigrate(false)` 分别控制表结构和订阅迁移。常规启动都保持关闭。
2. **注册契约**。在 `catalog.go` 用 `adapter.RegisterEvents` 集中声明发布和订阅，在 `application.go` 用 `catalog.Bindings` 绑定产品、环境、服务和回执方向。将同一个 `*tx.Manager`、`*nats.Conn` 和服务日志传给 `adapter.NewApplication`。
3. **组装依赖**。在 `internal/event/core.go` 声明 `event.ProviderSet`，将它加入 `cmd/server/wire.go` 的 `biz.ProviderSet` 与 `service.ProviderSet` 之间。Wire 按参数依赖构造对象。让消费和核对用例独立于发布器，依次构造处理器、目录、运行时、发布适配器和主动写入用例。把同一运行时的发布器注入消费或核对用例会形成构造循环。
4. **托管生命周期**。在 `server` 内异步执行阻塞的 `Application.Run`，在有限时间内等待 `Ready()`，预检通过后再调用 `SidecarAgent.Run`。启动超时或失败时回收已创建的资源，运行时意外退出时触发摘流并保留退出错误。
5. **提供运行状态**。事件未就绪时 `/ready` 返回 HTTP 503。`/info` 提供 `events` 状态、Worker 和指标摘要，不输出连接凭证、原始载荷等敏感信息。
6. **按顺序停机**。先摘流并等待在途请求收尾，再调用 `Application.Stop` 并等待 `Run` 退出，最后停止凭证刷新并释放出站连接。共享 NATS 和数据库由 Wire 清理。

验证时分别覆盖资源缺失、预检失败、运行中异常、在途请求停机和[协议校验失败](protovalidate.md#校验边界)。未启用事件的模板不注册事件运行时，管理端口保持原有行为。

## 依赖注入 (Wire) 详解

`go-layout` 深度集成了 Google Wire，通过依赖注入管理各个组件的生命周期。理解这一点对于在模板中新增功能至关重要。

### 1. 依赖树的构建
依赖树的根节点在 `cmd/server/wire.go`。

```go
// cmd/server/wire.go
func wireApp() (*App, func(), error) {
    panic(wire.Build(
        dep.ProviderSet,
        conf.ProviderSet,
        data.ProviderSet,
        dto.ProviderSet,
        biz.ProviderSet,
        service.ProviderSet,
        server.ProviderSet,
        NewApp,
    ))
}
```

### 2. 各层 ProviderSet
已启用的组件在所属层的 `core.go` 注册。接口依赖由显式的 `New...` 构造函数返回，避免使用 `wire.Bind`。同一实例可以通过多个构造函数提供不同的接口视图。

```go
// NewTransaction 将仓储共用的事务管理器提供给业务用例。
func NewTransaction(manager *tx.Manager) tx.Transaction {
    return manager
}
```

启用发布能力时，`event/publish` 同样可以实现 `NewRuntime(app *adapter.Application) Runtime`，直接返回由 `server` 托管的 `app`。接口只声明发布端需要的方法。

*   **`internal/data/core.go`**:
    ```go
    var ProviderSet = wire.NewSet(
        NewData,
        NewNATS,
        NewConsul,
        NewRedis,
        NewPostgres,

        NewConfigRepo,
        NewConfigStore,
        NewConfigClient,

        NewTxManager,
        NewTransaction,

        NewDemoRepo,
    )
    ```

    [NewTxManager](../internal/data/data.go) 为同库读写和可选的事件运行时提供共享的 `*tx.Manager`。当用例声明 `tx.Transaction` 参数时，Wire 调用 `NewTransaction(manager)` 传入同一实例。具体用法见[本地事务](data-flow.md#本地事务)。

*   **`internal/biz/core.go`**:
    ```go
    var ProviderSet = wire.NewSet(
        NewDemoUseCase, // 注册 DemoUseCase
        // 新增的 UseCase 在这里注册
    )
    ```

*   **`internal/service/core.go`**:
    ```go
    var ProviderSet = wire.NewSet(
        NewDemoService,
    )
    ```

### 3. 如何新增依赖
当你创建了一个新的 Repo (`UserRepo`) 和 UseCase (`UserUseCase`) 时：
1.  在 `internal/data/core.go` 中添加 `NewUserRepo`。
2.  在 `internal/biz/core.go` 中添加 `NewUserUseCase`。
3.  在 `internal/service/core.go` 中添加 `NewUserService`。
4.  执行 `wire ./cmd/server`（或 `make init`）重新生成 `wire_gen.go`。

## 配置管理实现

服务启动时先读取本地引导配置，再调用 `config.LoadStoreConfig` 从 Consul Store 加载运行配置。模板默认只在启动时加载，运行期监听需另行接入 `Watcher.Watch`。

### 1. 引导配置 (Bootstrap)
服务启动时先读取 `conf/bootstrap.json`，获取服务身份、监听端口、sidecar 与 telemetry 基础信息。`sidecar_agent` 是必填对象。模板直接解引用配置指针，遗漏该对象或将其设为 `null` 会在装配时触发 panic。

SDK 在配置副本上补齐默认值，管理地址默认为 `http://127.0.0.1:18600`，摘流宽限期默认为 `20s`。部署方独立下发发布清单中本服务的 `capability_digest`。SDK 将构建能力与节点身份绑定，按规范编码核对这个摘要。缺少能力文件、摘要缺失或不匹配时，SDK 返回装配错误。构建文件旁的 `capability.sha256` 仅供制品复核。

```json
{
  "app": {
    "id": "demo-service",
    "env": "dev",
    "name": "go-layout",
    "secret": "...",
    "version": "v0.0.1"
  },
  "service": {
    "name": "go-layout",
    "type": "svc",
    "namespace": "default",
    "cluster_domain": "cluster.local",
    "port": 9090,
    "weight": 100
  },
  "server_port": 10500,
  "managed_port": 10501,
  "sidecar_agent": { ... },
  "logger": { ... },
  "telemetry": { ... }
}
```

### 2. 配置加载器

服务启动时读取 `conf/consul.json`，创建 Consul 客户端和配置 Store。配置加载器使用 `bootstrap.json` 中的 `app.id` 和 `app.env` 定位配置。若配置已加密，`config.LoadStoreConfig` 使用 `app.secret` 解密。TLS 配置引用证书文件路径。

| 加载器 | 分组 | 键 | 返回类型 |
| --- | --- | --- | --- |
| [NewPostgresConfig](../internal/conf/postgres.go) | `database` | `postgres` | `*gormx.PostgresConfig` |
| [NewRedisConfig](../internal/conf/redis.go) | `database` | `redis` | `*redis.Config` |
| [NewNATSConfig](../internal/conf/nats.go) | `messaging` | `nats` | `*natsx.Config` |

`messaging/nats` 可选。设置后 [NewNATS](../internal/data/data.go) 通过双向 TLS 建立连接，所有使用方共享 `*nats.Conn`。`main` 在成功装配后执行 `defer cleanup()`。后续装配失败时 Wire 自动关闭连接。

数据库配置缺失或解码失败时，服务启动失败。模板只在启动时初始化连接。运行期热更新需要业务服务接入 `Watcher` 并实现组件重载。

运行期读取配置时，业务层可注入 [repo.ConfigRepo](../internal/biz/repo/rs_config.go)。[GetConfig](../internal/data/rs_config.go) 固定使用当前服务的环境，优先通过 Client 读取原文，未提供 Client 时使用 Store。读取失败时直接返回错误。

### 3. PostgreSQL 连接与表结构

Wire 把 `*gormx.PostgresConfig` 注入 [NewPostgres](../internal/data/data.go)。该函数注册业务实体及日志身份读取器，按遥测配置启用 SQL 子 Span，通过 `gormx.NewPostgresWithCleanup` 管理连接池和指标。各仓储使用 `Data.DB(ctx)` 选择当前事务或默认连接。

开启 `telemetry.traces` 和数据库 SQL 日志后，通过日志级别和来源过滤的 SQL 会在正在记录的父 Span 下生成子 Span。后台轮询不会自行创建根 Trace。开启 `telemetry.metrics` 后，数据层为 `primary` 连接池注册 9 项指标，Wire 在关闭池之前注销采集回调。

模板默认只接入可选的 NATS 连接。启用事件存储时，在创建数据库连接前合并 `eventEntity.Models()` 和业务表，并调用 `cfg.WithLoggerIgnoreFiles(eventEntity.LoggerIgnoreFiles())`。其中 `eventEntity` 指 `github.com/fireflycore/go-event-driven/entity`。业务轮询文件可追加到列表后一起注册。普通成功轮询会跳过日志和 SQL 子 Span，慢 SQL 和错误仍按日志级别记录。原来的 `logger_ignore_files` 配置请迁到数据层。

Demo 通过 `TableName()` 固定使用 `demo` 表。旧库若使用默认复数表名 `demos` 或带前缀的表名，切换前需核对表名和存量数据。普通启动保持 `WithAutoMigrate(false)`。首次建表或变更表结构时，在受控初始化流程中使用 `internal/data/entity` 下的实体和 gormx 自动迁移。Demo 嵌入的 `gormx.TableUUID` 使用 `uuidv7()` 作为数据库默认值，插入时由 PostgreSQL 返回主键。

## 运行托管实现

当前模板以 `go-consul/agent.Agent` 作为裸机 sidecar-agent 桥接单入口：

- `internal/server/register.go` 基于 `agent.ServiceOptions + capability.json` 构造 `agent.Agent`，SDK 只登记已核对的摘要，获批方法由发布清单选择。
- `internal/server/server.go` 通过 `Agent.ConfigureRun(...)` 注入业务 `Serve/Shutdown` 回调。
- `cmd/server/app.go` 调用 `AppServer.Run(ctx)`。本机注册的方法与构建能力核对通过后才启动凭证刷新，接着由 `Agent.Run(ctx)` 托管 gRPC、管理端口与 sidecar watch/replay。
- 后续构造函数返回错误时，Wire 按构造顺序的逆序回收已创建的监听器、NATS、Redis、数据库连接池和[遥测](../internal/dep/telemetry.go)。正常退出时，`AppServer` 先处理在途请求，进程记录停机日志后再执行 Wire 的清理回调。
- `internal/server/managed.go` 暴露 `/health`、`/ready`、`/info`、`/metrics`。`/ready` 和 `/info` 每次请求都从 `Agent.Status()` 读取生效的管理地址、摘流宽限期、能力摘要和最近登记状态。断开连接、停止或最近回执未确认时 `/ready` 返回 503。`/info` 还通过 `NewServiceAuthorityStatusProvider` 实时读取凭证状态，不返回 Token 原文，也不改变 `/ready`。

## 服务上下文

gRPC 一元和流式拦截器共用 [serviceContextOptions](../internal/server/grpc.go) 的配置，向请求注入 `go-micro/service.Context`。

- Service 校验请求并传递上下文。Biz 通过 `service.FromContext(ctx)` 读取可选身份，创建等必须有用户的操作使用 `service.RequireUserFromContext(ctx)`。
- Biz/Data 层不再解析 gRPC metadata。
- `authz_verification` 和 Ed25519 公钥是业务监听的前置条件。入口默认校验本跳 `x-firefly-authz-sign`，将 `service_app_id/service_method/service_path` 与本地身份及实际入口核对。
- 模板将 `gm.HealthCheckMethods()` 和 `authz_verification.skip_methods` 合并为本服务的免验签列表。只有标准健康检查在核对构建能力时排除，其他免验签方法仍需声明。

## 出站调用与服务身份

- `internal/dep/authority.go` 通过 `BootstrapUnaryInvoker` 仅调用 `GenerateServiceToken`，清空业务身份与元数据，避免凭证获取递归依赖业务调用器。
- `NewServiceAuthorityProvider` 创建管理器，由 `AppServer` 在 sidecar 注册前启动后台刷新。摘流后先处理在途请求，再停止刷新并关闭出站连接。没有有效凭证时业务出站失败，不降级为用户直调。
- `go-micro/invocation.UnaryInvoker` 根据允许列表构造出站 metadata，按需继承用户凭证，用当前服务的凭证覆盖 `x-firefly-service-authority`，不转发上一跳 `x-firefly-authz-sign`。

## 总结
- **Wire** 粘合了所有层级，修改组件依赖关系后必须重新生成。
- **Bootstrap** 提供 `app/service` 身份、业务端口、管理端口、telemetry 与 sidecar-agent 基础信息。
- **Conf Loader** 统一走 Consul Store 读取运行期配置，TLS 证书仅保留路径引用；`config` 具备热更新能力，但当前模板默认仅装配启动期加载。
- **Agent** 统一托管业务服务运行和 sidecar-agent 生命周期，不再使用旧 `ServiceLifecycle/ManagedServer` 主线。
- **Authz** 业务入口默认本地验签，例外按完整方法名配置。服务凭证由 auth 服务签发。
- **Makefile** 当前将 `generate/init/run/build/test` 明确拆分：`run` 只负责启动，生成与依赖整理需要显式执行 `make init`。
