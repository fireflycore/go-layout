# 文档索引

## go-layout
- [项目指南](project-guide.md)
- [目录结构详解](directory-structure.md)
- [核心概念与代码映射](core-concepts.md)
- [数据流转详解](data-flow.md)
- [架构分层与依赖注入](architecture.md)
- [事件分层、资源预检与运行时托管](architecture.md#业务服务的事件分层)
- [开发最佳实践与扩展指南](best-practices.md)
- [Protovalidate 速查](protovalidate.md)
- 当前 authz / service authority 接入口说明见 [架构分层与依赖注入](architecture.md) 和 [项目指南](project-guide.md)

## Proto 来源

[Buf 配置](../buf.gen.yaml) 从 `buf.build/firefly/demo:main` 生成客户端和 Demo 服务代码。SDK 在启动时读取实际注册的服务，默认只登记 Demo 的业务方法。
