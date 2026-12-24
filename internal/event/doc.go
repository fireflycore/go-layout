// Package event 负责装配服务的事件目录与运行时，启停和就绪检查由 server 托管。
//
// 模板默认只预留包说明。启用事件时，在 catalog.go 注册发布和订阅，
// 在 application.go 绑定资源并复用 Data 层的连接和事务管理器，
// 在 core.go 声明 ProviderSet，再将它加入 cmd/server/wire.go。
// 消费与核对用例独立于发布适配器，避免构造运行时需要先构造其自身的发布器。
package event
