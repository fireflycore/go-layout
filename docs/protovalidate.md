# Protovalidate 速查

参考：`buf.validate`（protovalidate）
- https://buf.build/bufbuild/protovalidate/docs/main:buf.validate

## 校验边界

把稳定的字段约束写在 Proto 中，在协议与业务交接处校验。每个入口负责自己的消息，避免同一约束在多层重复执行。

| 位置 | 校验内容 | 失败处理 |
| --- | --- | --- |
| `service` | 调用用例前执行 `protovalidate.Validate(req)`，见 [DemoService](../internal/service/demo.go) | 返回校验错误，由 gRPC 中间件映射 |
| `event/handle` | 核对事件信封和类型，解码后按 Proto 约束校验载荷或快照 | 不调用业务写入，按契约返回不可重试的处理结果 |
| `event/publish` | 对用例生成的快照执行协议校验，校验后再编码和发布 | 保留对应的业务错误，向事务调用方返回错误并回滚，不追加 Outbox |
| `biz` | 判断身份、权限、状态转换、版本等业务条件 | 返回业务错误或拒绝结果 |
| `data` | 执行数据库约束、锁定和持久化 | 返回可识别的存储错误，保留重试依据 |

`biz` 不直接调用 `protovalidate.Validate`，也不依赖事件 SDK。接入事件时，应分别验证无效快照不会产生 Outbox 记录、无效载荷不会触发业务写入，以及临时存储错误仍可重试。

## 常用约束

### 必填

```protobuf
string id = 1 [(buf.validate.field).required = true];
```

### 字符串

```protobuf
string name = 1 [(buf.validate.field).string.min_len = 1];
string email = 2 [(buf.validate.field).string.email = true];
string uuid = 3 [(buf.validate.field).string.uuid = true];
string key = 4 [(buf.validate.field).string.pattern = "^[a-zA-Z0-9_]+$"];
```

### 数字

```protobuf
uint32 age = 1 [(buf.validate.field).uint32.gt = 0];
int64 total = 2 [(buf.validate.field).int64.gte = 0];
```

### 枚举与取值范围

```protobuf
MyEnum status = 1 [(buf.validate.field).enum.defined_only = true];
uint32 type = 2 [(buf.validate.field).uint32 = { in: [0, 1, 2] }];
```

### Repeated

```protobuf
repeated string ids = 1 [(buf.validate.field).repeated.min_items = 1];
repeated string unique_ids = 2 [(buf.validate.field).repeated.unique = true];
```

