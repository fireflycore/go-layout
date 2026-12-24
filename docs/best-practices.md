# 开发最佳实践

统一工程规范由 design 治理，入口见 [go-layout 设计文档](/design/products/firefly/golang/docs/go-layout/README.md)；本文档只保留经验型建议。

## 开发建议

### 1. 分层和代码约定
- 按“Proto → Service → Biz/Repo → Data → Wire/生成 → 验证”推进。
- 按[协议边界](protovalidate.md#校验边界)安排校验，业务判断与事务放在用例中。
- 依赖接口使用显式 `New...` 构造函数返回对应类型，运行时和事务管理器复用已装配的实例。
- 包注释交代职责与依赖方向。结构体字段注明来源、归属和可空条件，常量注明业务含义、单位或协议约束。仓储方法说明错误和回填行为，后台任务说明启动、取消和收尾责任。

### 2. 错误与日志
- Service 保留参数校验和业务错误，gRPC 的 `ErrorToStatus` 统一转换状态码。可预期错误使用 `werror`，未分类错误统一返回安全提示。
- 列表和展示统计允许按约定降级。详情、写入、锁定读取和影响授权正确性的查询必须处理错误。
- 启停日志直接调用 `ServerLogger.Info/Warn/Error`，有请求链路的业务日志按需携带上下文。

### 3. 依赖与配置
- 最小化新增依赖；变更后 `go mod tidy` 并跑通 `go test ./...`、`go vet ./...`。
- 配置与密钥不入库，生产优先通过 Consul Store 下发运行期配置。
