# 开发最佳实践

统一工程规范由 design 治理，入口见 [go-layout 设计文档](/design/products/firefly/golang/docs/go-layout/README.md)；本文档只保留经验型建议。

## 开发建议

### 1. 变更推进顺序
- 按“Proto → Service → Biz/Repo → Data → Wire/生成 → 验证”推进（以 makefile 与规则为准）。

### 2. 错误与日志
- Service 保留参数校验和业务错误，gRPC 的 `ErrorToStatus` 统一转换状态码。可预期错误使用 `werror`，未分类错误统一返回安全提示。
- 列表和展示统计允许按约定降级。详情、写入、锁定读取和影响授权正确性的查询必须处理错误。
- 启停日志直接调用 `ServerLogger.Info/Warn/Error`，有请求链路的业务日志按需携带上下文。

### 3. 依赖与配置
- 最小化新增依赖；变更后 `go mod tidy` 并跑通 `go test ./...`、`go vet ./...`。
- 配置与密钥不入库，生产优先通过 Consul Store 下发运行期配置。
