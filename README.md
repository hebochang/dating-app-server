# 99相亲 · go-zero 服务端

可以在电脑上启动完整应用层，联调 HTTP、WebSocket 和 gRPC。所有领域方法保留为 `Unimplemented`，合法的业务请求会得到 HTTP 501。脚手架包含 3 个接入服务、3 个 RPC 和 4 个后台进程。

| RPC 进程 | 承载的业务域 | 原生 gRPC 端口 |
|---|---|---|
| `account-rpc` | 账号、个人资料、发现候选人 | 18100 |
| `interaction-rpc` | 喜欢与匹配、消息与收件箱、双人游戏 | 18103 |
| `verification-rpc` | 身份与学历认证、举报与后台审核 | 18106 |

## 本地 Docker 全量启动

```sh
cd ~/Desktop/dating-app-server
bash deploy/local-stack.sh up
```

此命令启动六组 Compose 服务、应用数据库迁移、初始化网关路由并验证 HTTP、WebSocket 与数据服务。首次运行需要下载镜像，端到端检查使用本机 Node.js 22+。常用入口是 `http://127.0.0.1:9080` 和 `ws://127.0.0.1:9080/v1/ws`。使用 `bash deploy/local-stack.sh token` 获取 Docker 环境的临时测试用户令牌。

```sh
bash deploy/local-stack.sh status
bash deploy/local-stack.sh check
bash deploy/local-stack.sh logs ws-gateway
bash deploy/local-stack.sh stop
```

## 原生运行应用层

```sh
cd ~/Desktop/dating-app-server
make dev
```

需要 macOS 或 Linux、Make 和 Python 3。项目优先使用 `.tools/go`，缺少固定版本的 Go 时会从 Go 官网下载并校验到项目目录。第一次编译会下载依赖。终端显示 Ready 后即可访问，按 Ctrl+C 关闭本次启动的所有子进程。原生模式的凭据、各进程配置和日志放在 `work/native/`。凭据仅用于本地开发。

| 本机入口 | 地址 |
|---|---|
| App API | `http://127.0.0.1:18080` |
| 后台 API | `http://127.0.0.1:18081` |
| WebSocket | `ws://127.0.0.1:18082/v1/ws` |
| App API 就绪检查 | `http://127.0.0.1:18208/readyz` |
| App API 指标 | `http://127.0.0.1:18308/metrics` |

另开一个终端进入同一目录，即可验证发现页的完整调用链。

```sh
curl -i http://127.0.0.1:18208/readyz
curl -i -X POST http://127.0.0.1:18080/v1/discovery/candidates \
  -H "Authorization: Bearer $(make -s token)" \
  -H 'Content-Type: application/json' -d '{}'
```

就绪检查应返回 200 和 `business_implemented: false`。发现接口应返回 501 和 `NOT_IMPLEMENTED`。省略令牌会返回 401。WS 首帧使用 `{"type":"authenticate","token":"<本地令牌>"}`，随后可发送 `chat.send`、`game.create`、`game.answer`、`game.get`。

## 验证与开发

| 命令 | 用途 |
|---|---|
| `make verify` | 启动全部 10 个应用进程，检查所有业务路由、鉴权和指标，随后关闭 |
| `make verify-tls` | 使用临时 CA 验证生产模式管理 RPC 的双向 TLS、调用方证书身份和服务令牌，需要 OpenSSL |
| `make smoke` | 对已运行的原生开发环境执行相同检查 |
| `make test`、`make check` | Go 测试与静态检查 |
| `make generate` | 用固定版本插件从 proto 和路由表重新生成 Go 代码与 API 文档 |
| `make token` | 生成 15 分钟有效的本地测试用户令牌 |

接口变更从 `proto/dating/` 和 `api/routes.json` 开始。实现领域方法时，替换 `internal/domains/<领域>/server.go` 中相应占位方法。路由的 JSON、认证和错误格式见 [API 契约](api/CONTRACT.md) 与 [OpenAPI](api/openapi.json)。本机已有固定版 protoc，其他机器可将 `PROTOC` 指向安装好的 protoc 33.0。

## 部署与架构

- **原生联调**使用独立进程和回环端口。MySQL、Redis、Kafka 可按配置接入，业务消费者默认暂停。
- **容器联调**提供 Compose profiles，可按需开启存储、事件流、APISIX、可观测性及数据组件。运行命令见 [部署手册](deploy/README.md)。
- **生产模板**采用 Kubernetes、Helm 和阿里云 Terraform。公共应用和管理入口分离，每个领域可独立调度和扩容。生产需接入实际密钥、证书、私网端点和镜像仓库。云资源范围见 [阿里云部署说明](infra/alicloud/README.md)。
- [架构与容量验收](docs/architecture.md)说明实时链路、数据归属、扩缩容和地域恢复。[事件机制](docs/events.md)说明事务 Outbox、Kafka 和消费去重。

百万日活和高 QPS 是生产容量目标。当前可验证协议、进程拓扑与基础设施行为，业务容量需要在实现领域逻辑后使用真实负载验收。
