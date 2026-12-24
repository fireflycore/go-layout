// Package publish（导入别名 ep）实现 biz/repo 声明的事件发布和回执读取接口。
//
// 发布前校验并编码快照，用业务事务上下文调用 SDK 追加 Outbox 记录。
// 事务提交后使用外层上下文按事件 ID 和逻辑订阅读取回执。业务表查询由 Data 层负责。
package publish
