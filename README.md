# Firefly Go Layout

`go-layout` 是 Firefly 微服务框架的 Go 版本标准项目模板。它提供了一套标准化的目录结构和基础设施配置，旨在帮助开发者快速构建规范的微服务应用。

本模板基于 **[go-micro](https://github.com/fireflycore/go-micro)**（Firefly 微服务框架的 Go 版本核心库）构建。
默认启动链路为：读取 `conf/bootstrap.json` 和 `conf/consul.json`，通过 Consul Store 加载运行期配置，再以 `go-consul/agent.Agent` 托管业务 gRPC、management 端口和 sidecar-agent watch/replay 生命周期。`config` 数据面本身支持 `watch`/热更新，但 `go-layout` 默认模板当前只接入启动期加载，如需运行时热更新需要业务服务显式补充 `Watcher` 装配与组件重载策略。

> [在线文档](https://firefly.lhdht.cn/guide/)

## v2 工具链

基础库固定为 `go-control-contract v0.0.1`、`go-micro v1.8.0` 和 `go-consul v0.5.1`。本模板配套 protoc-gen-gateway-manifest `v0.1.0`、CLI `v0.2.0` 和 Sidecar `v0.2.0`。停机全量重部署时统一更新生成器、SDK、控制面及发布工具。按 [CLI 安装说明](https://github.com/fireflycore/cli/tree/v0.2.0)核对配套版本。激活和回退须使用联合包。

安装配套生成工具后，从模板根目录执行以下命令。构建会先生成 Proto、DTO 和 Wire 代码。

```bash
export GOWORK=off
go install github.com/fireflycore/protoc-gen-gateway-manifest/cmd/protoc-gen-gateway-manifest@v0.1.0
make build
make test
go mod verify
```

本地替代远端 Buf 插件复建时，本轮使用 `protoc-gen-go v1.36.12`，与模块依赖对齐。旧版 `v1.31.0` 的生成代码仍会调用弃用的 `MessageInfo.Exporter`，导致 Staticcheck 报 SA1019。复建时从空生成目录开始，避免沿用旧代码。

### 能力、登记与投递

1. 在 `conf/bootstrap.json` 维护应用与服务配置。CLI 的 `--app-id` 和 `--service` 分别填写 `app.id` 和 `service.name`。`buf.gen.yaml` 只配置聚合策略与业务包筛选，插件从 Proto 生成 gRPC 能力。
2. 将 `dep/protobuf/gen/capability.json` 与同批二进制打包，用 `capability.sha256` 复核构建文件。发布时传入 `--capability conf/bootstrap.json=dep/protobuf/gen/capability.json`。发布工具按服务名、命名空间、类型和集群域构造 DNS，逻辑端口取 `service.port`，实例监听端口取 `server_port`。身份变更后重新发布即可复用原构建文件。
3. 发布方预置能力与清单后，从 `firefly release validate` 输出中选取本服务的 `capability_digest`，独立下发到 `sidecar_agent.capability_digest`。保留空值会阻止启动。构建文件摘要和整份发布清单摘要都不能填入此处。
4. SDK 默认连接 `http://127.0.0.1:18600`。缺文件、错误摘要、非规范字节、绑定冲突会阻断装配。启动前核对实际注册的 gRPC 方法和构建能力，只排除标准健康检查 Check、List、Watch。多注册或少注册方法都会阻断启动。免验签方法也参与核对，实际放行范围由发布清单确定。
5. `/health` 报告进程存活。`/ready` 只在 SDK 仍连接、登记成功、代次有效、最近回执为 Serving 且租约已确认、尚未停止时返回 200，其余返回 503。心跳不会刷新健康状态。用 `/info` 核对运行轮次、代次、隔离原因和摘要。检查已激活代次、代理四类 ACK 和真实请求后才能判断业务可达。
6. 取消运行上下文后，SDK 停止重登记并尝试摘流。`sidecar_agent.grace_period` 留空时，SDK 使用默认值 `20s`。业务端单独等待在途 RPC，最多 5 秒，超时强制停止并返回错误。随后关闭管理端、凭证刷新及出站连接，SDK 再尝试注销。下线未确认时保留错误。摘流宽限期不保证代理同步，断开 ADS 的旧代理仍可能投递。复用原地址前另行确认所有代理已撤销或隔离旧代理。

### gRPC 免验签方法

模板默认通过 `gm.HealthCheckMethods()` 为标准健康检查 Check、List、Watch 跳过本地验签。要为第三方库或业务接口追加例外，在 [conf/bootstrap.json](conf/bootstrap.json) 的 `authz_verification.skip_methods` 中填写完整方法名，例如 `["/example.Probe/Status"]`。保留空数组时只豁免健康检查。

一元和流式请求都按完整方法名精确匹配，不支持前缀或通配符。免验签入口不会建立可信用户或上一跳服务身份。该配置不改变发布清单或 Envoy 的授权策略。允许匿名访问的接口仍可按常规流程验证匿名授权证明。

## 快速开始

### 初始化项目

1.  **Clone 项目**

    将 `LAYOUT_TAG` 设置为联合包中已正式发布的 go-layout 标签。

    ```bash
    git clone --branch "$LAYOUT_TAG" --depth 1 https://github.com/fireflycore/go-layout.git my-project
    cd my-project
    ```

2.  **重命名模块**

    在未改名的模板根目录使用 Bash（Windows 可用 Git Bash）。完整模块路径用于 Go 导入、Buf 输出和构建信息注入，服务名及部署目录默认使用项目名 `my-project`。

    ```bash
    bash rename_project.sh github.com/myuser/my-project
    ```

3.  **生成代码、构建并验证**

    准备 Go 1.27.3、Buf、`protoc-gen-gateway-manifest`、Goverter 和 Wire，确保能访问 BSR。生成物不入库，首次构建按上文准备配套模块和服务配置，先生成代码，再整理依赖。

    ```bash
    GOWORK=off make build
    GOWORK=off make test
    ```

4.  **准备配置**

    - 修改 `conf/bootstrap.json`，填写 `app`、`service`、端口、sidecar-agent、logger 与 telemetry 基础信息。
    - 准备独立 AuthzSign Ed25519 公钥并配置 `authz_verification.public_key_path/kid/issuer`；示例只提供路径，不包含密钥。缺失配置或公钥加载失败时，业务 gRPC 在监听前启动失败。
    - 修改 `conf/consul.json`，填写 Consul 地址、协议、数据中心与令牌。
    - 在当前应用和环境的 Consul Store 中准备 `database/postgres` 和 `database/redis`。模板使用 PostgreSQL，启动时读取这两个数据库配置键。沿用旧模板配置的服务需先准备 PostgreSQL 配置和业务表，切换配置不会迁移数据。
    - 使用消息总线时，通过 Config 发布 `messaging/nats`，填写 `address`、`username`、`password`、`tls`。Wire 在进程内复用一条连接。只有配置键缺失时才跳过，读取、解码或连接失败会中止启动。
    - 默认关闭自动迁移。保留 Demo 时，表名固定为 `demo`，UUID 主键默认值依赖数据库中的 `uuidv7()` 函数，详见[配置管理](docs/architecture.md#配置管理实现)。

### 选择是否接入事件

普通服务可省略 `messaging/nats`。[internal/event](internal/event/doc.go) 及其四个子包只保留职责说明。配置 NATS 后，模板只建立共享连接，不创建事件表、JetStream 资源或后台任务。

依赖事件的服务按[事件分层与装配](docs/architecture.md#业务服务的事件分层)将连接设为必填，准备数据库和 JetStream 资源，再接入运行时、就绪检查和停机流程。已使用旧版事件协议的服务升级到 v0.1.6 时，还需核对事件类型、主题和订阅绑定。

### 常用命令

- `make generate` 执行 `buf generate`，再生成 DTO。`buf.gen.yaml` 的 `clean: true` 会先清空 `dep/protobuf/gen`，再生成 Go 代码、`capability.json` 和 `capability.sha256`。该目录只放可重新生成的文件。
- `make init`: 执行生成链路、`wire ./cmd/server` 和 `go mod tidy`
- `make run`: 直接执行 `go run ./cmd/server`
- `make build`: 先执行 `make init`，再注入 Git 提交号和 UTC 构建时间并编译服务。归档构建可传入 `GIT_COMMIT` 和 `BUILD_TIME`；无 Git 元数据时提交号默认为 `dev`
- `make test`: 基于已生成代码运行 `go test -race -count=1 ./...` 和 `go vet ./...`

模板只生成当前服务的代码和能力文件。namespace 级 descriptor 的生成与发布由 proto 仓库和 Firefly CLI 单独负责。

### 裸机重启与停机

`run.sh` 按部署目录中的二进制路径查找旧进程，发送 SIGTERM，等待进程完成摘流、请求收尾和日志刷新后再启动新实例；运行工作目录固定为服务部署目录。脚本中 `project_name` 和 `base_path` 按实际部署设置。

每个旧进程默认最多等待 60 秒，可用 `STOP_TIMEOUT_SECONDS=120 bash run.sh` 调整。超时返回失败，保留旧进程供排查，不发送 SIGKILL，也不启动新实例。脚本最后的存活检查只确认新进程没有退出，业务就绪仍须检查管理端口及服务注册状态。

## 当前框架主线

- `App.Run(ctx)` 通过 `AppServer.Run(ctx)` 启动服务凭证刷新，再交给 `agent.Agent.Run(ctx)` 托管 gRPC、管理端口和 sidecar watch/replay。
- 服务注册：`internal/server/register.go` 使用 `agent.ServiceOptions` 组装 `agent.Agent`，登记仅附带能力摘要。
- 管理端口：`internal/server/managed.go` 暴露 `/health`、`/ready`、`/info`、`/metrics`，并在 `/ready`、`/info` 输出 sidecar 状态摘要。`/info` 还提供 `build_info` 与 `service_authority`，按请求读取凭证装载、过期及刷新状态，不返回凭证原文，不参与就绪判定。
- 服务上下文：gRPC unary/stream 入口注入 `go-micro/service.Context`；本地 AppId/InstanceId 来自配置，实际方法来自适配器。必须有用户的用例通过 `service.RequireUserFromContext` 读取用户；允许无用户的用例继续处理可选 `UserContext`。
- 本地验签需要配置 `authz_verification`。除[免验签方法](#grpc-免验签方法)外，入口核对签名中的 `service_app_id/service_method/service_path` 与本地服务、实际方法和路径。管理 HTTP 端口独立装配。
- 远程调用：`internal/dep/client.go` 保留 `ConnectionManager / UnaryInvoker / RemoteServiceManaged` 模板，新增下游服务时集中登记 `invocation.DNS`。
- 服务身份：`NewServiceAuthorityProvider` 通过精确方法的 `BootstrapUnaryInvoker` 调用 `GenerateServiceToken`，仅使用本地 AppId/app_secret，清空业务 metadata，保留取消和期限，不递归依赖自身 provider。
- 出站传播：每次独立构造允许列表，私有继承用户凭证，服务凭证来自当前 provider，不传播上一跳 AuthzSign；缺失或获取失败直接拒绝，不降级为用户直调。Invoke 方法来自当前实际入口，OTel 使用当前活动 span。
- ORM 日志：通过 `WithLogIdentityReader` 注入框架五项可信身份，不解析原始 metadata 或增加身份集合。

## 基础依赖升级

[升级脚本](update.sh)已固定三个基础库的正式依赖。按项目流程生成 Proto、DTO 和 Wire 文件后，再执行 `GOWORK=off go mod tidy` 和 `GOWORK=off go mod verify`。生成前整理依赖可能移除仅由生成代码引用的模块。

当前模板使用 `go-micro v1.8.0` 和 OpenTelemetry SDK `v1.47.0`。从 `go-micro v1.7.6` 升级时请先更新 go-micro，再升级 SDK。旧版固定的资源 Schema 与 SDK `v1.48.0` 的默认资源冲突，可能导致启动失败。新版沿用 SDK 默认资源的 Schema。调整遥测依赖后，在完成代码生成的模板根目录执行 `GOWORK=off go test -count=1 ./internal/dep github.com/fireflycore/go-micro/telemetry`，验证资源初始化和指标导出。

## Context 迁移边界

当前模板使用 Go `1.27.3`，依赖 `go-micro v1.8.0`、`go-consul v0.5.1`、`go-redis v0.1.7`、`go-utils v0.3.11`、`gormx v1.1.4` 和 `go-event-driven v0.1.7`。签名协议沿用 `v1.7.3`，与更早的旧协议不兼容，须协调签发端及全部在线验签端一起切换或回退，不支持双读和缺字段回退。

Demo 通过[业务模型](internal/biz/model/demo.go)在用例和仓储间传递数据，GORM 实体仅在 Data 层使用。创建要求可信用户身份。缺少用户时，列表直接返回空分页，创建返回未认证错误。列表按用户和应用过滤，详情、更新、删除按主键定位，统计仅按可选状态过滤。实际服务需要按业务补充所有权和租户范围校验。

普通业务和事件接入共用 `gormx/tx.Manager`。单次读写调用 `Data.DB(ctx)`，单仓储多步操作使用 `r.data.tx.Transaction(ctx, fn)`，跨仓储用例通过 Wire 注入 `tx.Transaction`，调用 `uc.tx.InTx`。详见[数据流与事务](docs/data-flow.md)。

本地测试使用内存 Store 和模拟 SQL 连接验证 PostgreSQL 配置读取、UUID 回填、事务和行锁，还覆盖签名绑定、伪造输入、访问日志脱敏、真实 TCP 健康 Check/List/Watch、停机错误处理和管理端凭证状态更新。构建与本地测试不包含 Consul、数据库、外部授权提供方或 Envoy 环境联调，也未在本模板复验 bootstrap、取消/超时及并发出站，不代表模板生成后的业务链已经端到端验收。
