# 架构分层与依赖注入

本文档深入解析 `go-layout` 的分层架构实现细节，特别是 **Wire 依赖注入** 和 **配置管理** 在本模板中的具体落地方式。

## 架构概览

遵循整洁架构 (Clean Architecture) 原则，依赖方向由外向内：
`Server` -> `Service` -> `Biz` (核心) <- `Data`

但为了工程实现的便利性，我们在物理目录结构上做了一些适配，通过 Go 的 `interface` 和 `Wire` 来管理依赖。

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
每个层级目录下都有一个 `core.go`，定义了该层对外提供的组件集合。

*   **`internal/data/core.go`**:
    ```go
    var ProviderSet = wire.NewSet(
        NewData,
        NewPostgres,
        NewRedis,
        NewNATS,

        NewConsul,
        NewConfigStore,
        NewConfigClient,
        NewConfigRepo,

        NewTxManager,
        wire.Bind(new(tx.Transaction), new(*tx.Manager)),

        NewDemoRepo,
    )
    ```

    [NewTxManager](../internal/data/data.go) 为同库读写和可选的事件运行时提供共享的 `*tx.Manager`。跨仓储用例直接注入 `tx.Transaction`。Wire 根据构造函数参数按需装配依赖。具体用法见[本地事务](data-flow.md#本地事务)。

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
服务启动时先读取 `conf/bootstrap.json`，获取服务身份、监听端口、sidecar 与 telemetry 基础信息。`sidecar_agent` 是必填对象，使用本机默认地址和默认 manifest 路径时可填 `{}`。漏写或填 `null` 会在创建 Sidecar Agent 时触发 panic。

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

- `internal/server/register.go` 基于 `agent.ServiceOptions + gateway.manifest.json` 构造 `agent.Agent`，服务能力由 manifest-first 注册链路提供。
- `internal/server/server.go` 通过 `Agent.ConfigureRun(...)` 注入业务 `Serve/Shutdown` 回调。
- `cmd/server/app.go` 调用 `AppServer.Run(ctx)`。服务凭证开始后台刷新后，`Agent.Run(ctx)` 统一托管 gRPC、管理端口与 sidecar watch/replay。
- 后续构造函数返回错误时，Wire 按构造顺序的逆序回收已创建的监听器、NATS、Redis、数据库连接池和[遥测](../internal/dep/telemetry.go)。正常退出时，`AppServer` 先处理在途请求，进程记录停机日志后再执行 Wire 的清理回调。
- `internal/server/managed.go` 暴露 `/health`、`/ready`、`/info`、`/metrics`，其中 `/ready` 和 `/info` 会返回 `agent.Status` 摘要。`/info` 还通过 `NewServiceAuthorityStatusProvider` 实时读取凭证状态，不返回 Token 原文，也不改变 `/ready`。

## 服务上下文

gRPC 服务端入口通过 `gm.NewServiceContextUnaryInterceptor(...)` 注入 `go-micro/service.Context`。

- Service 校验请求并传递上下文。Biz 通过 `service.FromContext(ctx)` 读取可选身份，创建等必须有用户的操作使用 `service.RequireUserFromContext(ctx)`。
- Biz/Data 层不再解析 gRPC metadata。
- `authz_verification` 和 Ed25519 公钥是业务监听的前置条件。入口校验本跳 `x-firefly-authz-sign`，将 `service_app_id/service_method/service_path` 与本地身份及实际入口核对，不能用签名反填本地事实。

## 出站调用与服务身份

- `internal/dep/authority.go` 通过 `BootstrapUnaryInvoker` 仅调用 `GenerateServiceToken`，清空业务身份与元数据，避免凭证获取递归依赖业务调用器。
- `NewServiceAuthorityProvider` 创建管理器，由 `AppServer` 在 sidecar 注册前启动后台刷新。摘流后先处理在途请求，再停止刷新并关闭出站连接。没有有效凭证时业务出站失败，不降级为用户直调。
- `go-micro/invocation.UnaryInvoker` 根据允许列表构造出站 metadata，按需继承用户凭证，用当前服务的凭证覆盖 `x-firefly-service-authority`，不转发上一跳 `x-firefly-authz-sign`。

## 总结
- **Wire** 粘合了所有层级，修改组件依赖关系后必须重新生成。
- **Bootstrap** 提供 `app/service` 身份、业务端口、管理端口、telemetry 与 sidecar-agent 基础信息。
- **Conf Loader** 统一走 Consul Store 读取运行期配置，TLS 证书仅保留路径引用；`config` 具备热更新能力，但当前模板默认仅装配启动期加载。
- **Agent** 统一托管业务服务运行和 sidecar-agent 生命周期，不再使用旧 `ServiceLifecycle/ManagedServer` 主线。
- **Authz** 业务入口强制本地验签；服务凭证由 auth 服务签发。
- **Makefile** 当前将 `generate/init/run/build/test` 明确拆分：`run` 只负责启动，生成与依赖整理需要显式执行 `make init`。
