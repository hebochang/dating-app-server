# 业务协议边界

`routes.json` 是 HTTP 到 RPC 的路由表。JSON 请求体遵循对应 protobuf 的 ProtoJSON 格式，字段使用 `lowerCamelCase`，也接受 protobuf 的 `snake_case`。64 位整数以十进制字符串传输。所有操作使用 POST，避免认证参数出现在 URL 和访问日志中。

HTTP 成功响应使用 protobuf 输出消息本身。错误由网关返回 HTTP 状态码和统一错误对象。业务未实现时返回 gRPC `Unimplemented`，HTTP 对应 501。

受保护路由使用 `Authorization: Bearer <token>`。公开登录接口通过路由表显式声明。`x-request-id` 用于链路关联。写操作的 `Idempotency-Key` 由网关校验并注入 protobuf `idempotency_key`，请求体出现不同值时应拒绝。

用户身份从经过验证的访问令牌和可信 RPC metadata 取得。接口里的 `target_user_id`、`user_id` 等资源标识不是调用者身份。`admin` 路由只能由独立管理入口调用，最终业务权限仍由服务端负责。

生成的 protobuf 注册在 Go 的全局 descriptor registry。RPC 的完整方法名可以定位输入输出消息类型，便于网关使用 `dynamicpb.NewMessage` 和 `protojson` 做类型安全转发。

8 个 protobuf Service 分别注册到 3 个 RPC 进程。账号、资料、发现由 `account-rpc` 承载，互动、收件箱、游戏由 `interaction-rpc` 承载，认证和审核由 `verification-rpc` 承载。各领域在 `internal/domains/` 对应目录实现自己的消息和方法。

业务逻辑目前全部留白，包括发送短信、签发用户令牌、持久化业务数据、聊天授权、匹配、认证厂商请求和人工审核。基础设施就绪不会把这些业务操作标记为成功。

重新生成 Go 协议代码执行 `bash proto/generate.sh`，依赖本地 `protoc` 和版本固定的 Go 插件，同时更新 HTTP 文档。单独更新 HTTP 文档执行 `go run ./api/specgen`。`openapi.json` 与 `dating.api` 用于接口设计和客户端对接，路由和消息定义以 `routes.json` 与 `proto/` 为准。
