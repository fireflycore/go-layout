# 项目目录结构详解

本文档详细解析 `go-layout` 模板的目录结构，帮助开发者快速定位代码并理解各个目录的职责。

## 根目录概览

```markdown
├── cmd/                        # 应用程序入口
│   └── server/
│       ├── app.go              # [核心] 启动摘要和退出错误处理
│       ├── main.go             # [核心] 程序主入口，负责初始化配置、日志和应用生命周期
│       ├── wire.go             # [核心] Wire 依赖注入定义文件
│       └── wire_gen.go         # [生成] Wire 生成的代码，不要手动修改
├── conf/                       # 配置文件目录
│   ├── bootstrap.json          # [配置] 引导配置，定义服务身份、端口、sidecar 与 telemetry
│   └── consul.json             # [配置] Consul 连接示例，用于创建 Store 读取运行期配置
├── dep/                        # [生成] 外部依赖/生成代码存放区
│   ├── dto/                    # [生成] Goverter 生成的数据转换实现代码
│   └── protobuf/gen/           # [生成] Buf 生成的 gRPC/Proto 结构体代码
├── docs/                       # 项目文档
├── internal/                   # [核心] 业务代码私有目录（Go 语言机制，外部无法 import）
│   ├── biz/                    # [业务] 业务逻辑层 (Business Logic)
│   ├── conf/                   # [配置] 配置加载与解析逻辑
│   ├── data/                   # [数据] 数据访问层 (Data Access)
│   ├── dep/                    # [依赖] 基础设施适配层 (Infrastructure)
│   ├── error/                  # [业务] 业务错误定义
│   ├── dto/                    # [转换] DTO 注册与入口
│   ├── event/                  # [可选] 事件目录与运行时装配，默认仅有包说明
│   │   ├── model/              # em 事件契约与标识
│   │   ├── handle/             # eh 消费入口
│   │   ├── publish/            # ep 发布与回执适配
│   │   └── worker/             # ew 业务后台调度
│   ├── server/                 # [服务] gRPC、management、sidecar 生命周期托管
│   └── service/                # [接口] 应用服务层 (Application Service)
├── buf.gen.yaml                # [工具] Buf 生成 Go 代码与 gateway.manifest.json
├── go.mod                      # [依赖] Go 模块定义
└── makefile                    # [工具] 常用命令封装，当前拆分为 generate/init/run/build
```

## Internal 目录深度解析

`internal` 是开发者的主要工作区。

### 1. `internal/biz` (业务逻辑层)
**职责**：定义业务接口、实现核心业务逻辑。该层**不应该**依赖 `data` 或 `service` 层，保持纯净。

- `convert/`: **[开发区]** 定义 RPC 消息与业务模型之间的转换接口。
  - `demo.go`: 示例转换接口。
- `model/`: **[开发区]** 定义领域对象 (DO)。
  - `demo.go`: 示例领域对象。
- `repo/`: **[开发区]** 定义用例所需的接口。存储和远程调用由 `data` 实现，事件发布与回执读取由 `event/publish` 实现。
  - `demo.go` 定义 `DemoRepo`。
- `core.go`: **[配置]** Wire ProviderSet，注册本层的所有 UseCase。
- `demo.go`: **[开发区]** `DemoUseCase` 实现，编排业务逻辑。

### 2. `internal/data` (数据访问层)
数据层实现存储与远程访问接口，管理 PostgreSQL、Redis、可选的 NATS 连接和配置存储，负责业务模型与持久化实体之间的映射。

- `entity/`: **[开发区]** 定义持久化对象 (PO)，即数据库表结构映射 (GORM Model)。
  - `demo.go`: `Demo` 表结构定义。
- `core.go` 注册仓储以及 `data.go` 中的 `NewTxManager` 和 `NewTransaction`，为仓储和业务用例提供同一个事务管理器。
- `data.go`: **[基础设施]** PostgreSQL、Redis、可选 NATS 和 Consul Store 的初始化与连接管理。
- `rs_config.go` 优先通过 `config.Client` 读取当前环境的配置原文，未注入客户端时使用 `config.Store`。
- `demo.go`: **[开发区]** `DemoRepo` 的具体实现 (DAO)。

### 3. `internal/service` (应用服务层)
**职责**：实现 gRPC 接口，处理请求参数验证，调用 `biz` 层逻辑，返回响应。

- `core.go`: **[配置]** Wire ProviderSet，注册本层的所有 Service。
- `demo.go`: **[开发区]** `DemoService` 实现，直接对应 Proto 定义的 Service。
  - 这里进行 `protovalidate` 参数校验。
  - 将请求上下文传给 Biz，由需要用户身份的用例调用 `service.RequireUserFromContext`。

### 4. `internal/server` (服务启动层)
**职责**：构建和启动 gRPC 服务器、management 端口，并把 sidecar 生命周期接入统一托管入口。

- `grpc.go`: **[配置]** 业务 gRPC Server 封装，负责监听、OTel、访问日志和优雅停机。
- `managed.go`: **[配置]** 管理端口，暴露 `/health`、`/ready`、`/info`、`/metrics`。
- `register.go`: **[配置]** 基于 `agent.ServiceOptions + gateway.manifest.json` 组装 `go-consul/agent.Agent`。
- `server.go`: **[配置]** 通过 `Agent.ConfigureRun(...)` 注入业务 `Serve/Shutdown`，统一托管 `gRPC + management + sidecar watch/replay`。
- `build_info.go`: **[配置]** 管理端口对外暴露的构建信息。

### 5. `internal/conf` (配置层)
**职责**：加载和解析应用配置。

- `bootstrap.go`: 引导配置加载，统一装配 `app/kernel/service/logger/telemetry`、业务端口、管理端口和 sidecar-agent 配置。
- `consul.go`: 读取 `conf/consul.json`，创建 Consul 连接所需的基础配置。
- `postgres.go` 和 `redis.go` 在服务启动时从 Consul Store 加载 `database/postgres` 和 `database/redis`。`nats.go` 从同一个 Store 读取可选的 `messaging/nats`。
- `postgres_test.go` 通过内存 Store 检查应用、环境、配置键、加密内容解码和错误处理。

### 6. `internal/dep` (依赖适配层)
**职责**：封装第三方库或基础设施，防止外部依赖污染业务代码。

- `client.go`: 基于 `invocation` 的统一远程调用连接管理器，负责 DNS target、OTel、出站 metadata 白名单清理和 service authority provider 装配点。
- `telemetry.go`: 基于 `bootstrap.json` 的 app/service 身份创建 OTel providers。
- 当前目录主要承载 `telemetry/logger/invocation` 相关依赖注入，不再单独保留旧版 remote logger repo。

### 7. `internal/event` (事件适配层)

默认只保留 [doc.go](../internal/event/doc.go) 和四个子包的说明。接入时按[事件分层与装配](architecture.md#业务服务的事件分层)实现所需能力。业务判断交给用例，运行时启停、就绪和状态输出由 `server` 负责。

## 开发者修改指南

| 任务 | 涉及目录/文件 | 说明 |
| :--- | :--- | :--- |
| **新增 API** | `dep/protobuf/gen/` (外部) -> `internal/service/` | 首先在 Proto 仓库定义，更新 `dep`，然后在 `service` 实现接口。 |
| **新增业务逻辑** | `internal/biz/` | 在 `biz` 创建 UseCase，定义 Repo 接口。 |
| **新增数据库表** | `internal/data/entity/` -> `internal/data/` | 定义 PO 结构体，实现 Repo 接口。 |
| **接入事件** | `internal/event/`、`internal/biz/repo/`、`internal/server/` | 注册契约与绑定，按需接入处理器、发布器和调度器，补充生命周期与管理端口。 |
| **新增配置项** | `internal/conf/` | 修改 `BootstrapConfig` 或新增配置 Loader。 |
| **依赖注入注册** | 各层的 `core.go` -> `cmd/server/wire.go` | 需要注入的组件由显式 `New...` 构造函数返回，在对应的 `core.go` 中注册，并执行 `wire ./cmd/server`（或 `make init`）。 |
| **日常启动** | `makefile` + `cmd/server/` | 当前 `make run` 只负责 `go run ./cmd/server`；若改动生成链路或依赖注入，需要先显式执行 `make init`。 |
| **运行链路排查** | `cmd/server/` + `internal/server/` + `internal/conf/bootstrap.go` | 统一从 `agent.Agent`、management 端口和 sidecar-agent 状态入手排查。 |

## 示例文件说明
项目中包含的 `demo.go` 文件（分布在各层）是**参考实现**。
- 它们展示了一个完整的 CRUD 流程。
- 在开始新项目时，请**参考**它们的写法，然后**删除**或**替换**为你的实际业务代码。
