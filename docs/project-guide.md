# Firefly Go Layout (Service Template)

## 项目概述
`go-layout` 是 Firefly 的 Go 微服务模板。可通过 Demo 模块了解请求校验、身份读取、数据访问和事务处理。

### 核心特性
- **标准分层架构**：基于 DDD（领域驱动设计）思想，清晰划分 `Service` (接口)、`Biz` (业务)、`Data` (数据) 层。
- **依赖注入**：完全集成 Google `Wire`，实现编译期依赖注入，保证代码的模块化和可测试性。
- **协议优先**：集成 `Buf` 和 `gRPC`，通过 Proto 定义驱动开发，自动生成接口代码和验证逻辑 (`protovalidate`)。
- **配置管理**：启动时读取 `bootstrap.json` 与 `consul.json`，再通过 Consul Store 统一拉取多环境运行配置。`config` 数据面支持热更新，但当前模板默认只做启动期加载，未内置运行时 `Watcher` 重载链路。
- **统一运行托管**：默认接入 `go-consul/agent.Agent`，统一托管业务 gRPC、management 端口和 sidecar-agent watch/replay 生命周期。
- **目标身份链路** 入站由 authz 写入 `x-firefly-authz-sign`，业务 gRPC 入口默认本地验签。出站由 `go-micro/invocation` 清理旧上下文，并通过当前服务的 provider 覆盖 `x-firefly-service-authority`。
- **数据转换**：集成 `Goverter`，自动生成 RPC 消息与业务模型之间的转换代码，持久化映射由 Data 负责。
- 模板通过 `gormx` 连接 PostgreSQL，通过 `Data.DB(ctx)` 复用调用方事务。服务启动时从 Consul Store 读取 `database/postgres` 和 `database/redis`，以及可选的 `messaging/nats`。
- **可选事件能力** 预留 `internal/event` 及四个子包。按[事件分层与装配](architecture.md#业务服务的事件分层)接入时再注册运行时。
- **示例模块**：内置完整的 `Demo` 模块，展示了从 API 定义到数据库存储的完整链路，作为开发的参考范本。

## 快速开始

正式依赖、配套生成器和摘要的准备步骤见[工具链说明](../README.md#v2-工具链)。

### 1. 环境准备
确保本地已安装以下工具：
- **Go** (>= 1.27.3)
- **Buf** (用于 Proto 管理): `npm install -g @bufbuild/buf` 或参考官方文档
- **Wire** (用于依赖注入): `go install github.com/google/wire/cmd/wire@latest`
- **Goverter** (用于数据转换): `go install github.com/jmattheis/goverter/cmd/goverter@latest`
- **Protoc-Gen-Go** 相关插件与 **protoc-gen-gateway-manifest** (参考 `buf.gen.yaml`)

### 2. 初始化项目
假设你要创建一个名为 `account-service` 的新服务：

1. **克隆模板**
   ```bash
   git clone https://github.com/fireflycore/go-layout.git account-service
   cd account-service
   rm -rf .git  # 移除模板的 git 历史
   git init     # 初始化新仓库
   ```

2. **重命名模块**
   ```bash
   bash rename_project.sh account-service
   GOWORK=off make build
   GOWORK=off make test
   ```
   也可传入完整模块路径，如 `example.com/team/account-service`。首次构建生成 Proto、能力清单、DTO 和 Wire 装配代码，再运行竞态测试与静态检查。

3. **清理示例代码**
   `Demo` 模块仅供参考。在熟悉架构后，你可以：
   - 删除 `internal/biz/demo.go`, `internal/biz/model/demo.go`, `internal/biz/repo/demo.go`
   - 删除 `internal/data/demo.go`、`internal/data/demo_test.go` 和 `internal/data/entity/demo.go`，并从 `NewPostgres` 的表清单中移除 `entity.Demo`
   - 删除 `internal/service/demo.go`
   - 删除 `internal/biz/convert/demo.go` 和 `internal/dto/demo.go`，同步调整各层 ProviderSet、gRPC 服务注册、测试和 `internal/error` 下的示例错误。
   - **注意**：删除后需要重新运行 `wire ./cmd/server`（或执行 `make init`）生成依赖注入代码。

### 3. 运行服务
```bash
# 按 README 准备本地配置和验签公钥，确保已完成代码生成
make run
```
当前 `make run` 仅执行 `go run ./cmd/server`，通过 `agent.Agent.Run(ctx)` 启动业务 gRPC、management 端口与 sidecar-agent 生命周期。
如果你改动了 Proto、DTO 或依赖注入注册，请先执行 `make init`；如只需更新生成代码，也可按需执行 `make generate` 或 `make dto`。

### 4. 管理端口
- 管理端口由 `bootstrap.json.managed_port` 指定。
- 常用探针：
  - `GET /health`: 存活检查
  - `GET /ready`: 最近一次登记与连接状态，未确认或停止期间返回 503
  - `GET /info`: 构建信息、监听地址、管理端口、sidecar 快照和 `service_authority` 凭证状态（不返回 Token 原文）
  - `GET /metrics`: Prometheus 指标

## 工具链指南

### Buf (Protobuf 管理)
本项目不直接包含 `.proto` 文件，而是假设 Proto 定义在独立的仓库中管理（推荐做法）。
- `buf.gen.yaml`: 定义了如何从 Proto 生成 Go 代码和 `capability.json`。
- **生成代码**：通常通过 CI/CD 管道或脚本执行 `buf generate`，生成的 Go 代码和 `dep/protobuf/gen/capability.json` 位于 `dep/protobuf/gen`。
- 模板不提供业务服务级 api-gateway descriptor 配置；namespace descriptor 的生成与发布由 proto 仓库和 Firefly CLI 负责。
- **服务 token 客户端**：模板已生成 `acme.auth.token.v1` 客户端。生成器的 `include_package_prefix` 只覆盖当前业务服务包，不注册 auth 或 config 的能力。

### Authz 与 Service Authority
- 业务 gRPC 启动前必须加载 `authz_verification` 指定的 Ed25519 公钥。健康检查 Check、List、Watch 默认免验签，第三方库和业务方法可通过 [`skip_methods`](../README.md#grpc-免验签方法) 追加。管理 HTTP 端口独立。
- `internal/dep/authority.go` 通过 `BootstrapUnaryInvoker` 调用 `GenerateServiceToken`，仅使用本地应用身份，不依赖需要凭证的业务调用器。
- 凭证管理器异步获取并刷新 Token。缺少有效凭证时，下游调用失败，但不阻塞本服务注册或健康检查。`/info` 通过只读接口获取当前状态。
- 业务出站只继承允许的用户凭证，服务凭证由当前服务提供；不转发上一跳的 AuthzSign。

### Wire (依赖注入)
- **入口**：`cmd/server/wire.go`
- **各层 Provider**：每个层级 (`internal/biz`, `internal/data`, `internal/service` 等) 都有一个 `core.go`，定义了该层的 `ProviderSet`。
- **新增组件**：当你新增一个 Repo 或 Service 时，记得将其构造函数加入到对应层的 `core.go` 中，然后执行 `wire ./cmd/server`（或 `make init`）。

### Goverter (数据转换)
- **定义**：在 `internal/biz/convert` 中定义接口。
- **生成**：在项目根目录运行 `make dto`（等价于 `goverter gen ./internal/biz/convert`）。生成代码位于 `dep/dto/`，通过 `internal/dto` 适配为 Biz 层依赖的接口。

## 已有项目同步 Demo 时的注意事项

- 同步 `DemoRepo`、`DemoConvert` 时，一起更新实现、测试替身和调用方。列表条件改用 `model.DemoListQuery`，更新参数改用 `model.DemoUpdate`，创建和查询使用 `model.Demo`。
- `model.Demo` 直接声明主键和时间字段，移除了嵌入的 `gormx.TableUUID` 和未参与查询的 `UserName`。需要作者信息的业务应显式查询并映射。软删除字段继续由 `entity.Demo` 管理。
- 模板移除了未使用的 `convert.StringToUUID`。已有业务若依赖它返回的 `datatypes.UUID`，应将持久化类型转换留在 Data 层。
- 执行 `make dto` 和 `wire ./cmd/server` 重新生成代码，再运行 `make test`。本次 Demo 调整保留原有 RPC 协议和数据库表结构。

## 目录导航
- [目录结构详解](directory-structure.md)
- [核心概念说明](core-concepts.md)
- [数据流转图解](data-flow.md)
- [架构分层深度解析](architecture.md)
- [开发最佳实践](best-practices.md)
