# CloudDrive

> Copyright (c) 2026 Zhuo Yu (@zhuoyu246). All rights reserved.

基于 Go 微服务的云原生文件存储平台，支持账号、上传下载、哈希复用、分块续传与异步转存。

## 产品工作台展示

> 以下为 CloudDrive 产品界面设计效果图（AI 生成），基于项目的后端功能与部署设计，用于展示预期操作流程。图中的文件、任务进度和监控指标均为演示数据，当前仓库以 Go 后端及基础设施配置为主，尚未包含实际接入的 Web 前端。

### 01 文件管理

用户鉴权、文件上传与下载、SHA-256 文件标识、存储位置与转存入口。

![CloudDrive file management](docs/showcase/01-file-management.png)

### 02 上传中心

秒传、8 MiB 分块上传、断点续传、文件合并校验与 Redis 上传任务状态。

![CloudDrive upload and resume](docs/showcase/02-upload-resume.png)

### 03 异步转储

Ceph 与阿里云 OSS 之间的文件迁移，RabbitMQ 异步任务、重试及存储位置更新。

![CloudDrive asynchronous transfer](docs/showcase/03-async-transfer.png)

### 04 运维监控

六个微服务、Consul 服务发现、Prometheus 与 OpenTelemetry 可观测性，以及 GitLab、Jenkins、Harbor、Kubernetes 部署流程。

![CloudDrive service monitoring](docs/showcase/04-service-monitoring.png)


## 服务与架构

| 服务 | 职责 |
| --- | --- |
| gateway | Gin HTTP 接口、JWT 鉴权、请求转发 |
| account | 注册、密码哈希、登录 |
| upload | 上传会话、分块、合并校验、秒传 |
| download | 文件归属校验、范围读取 |
| transfer | RabbitMQ 任务发布与消费、对象迁移 |
| database | MySQL 元数据事务 |

各服务通过 Consul 注册与发现，使用 go-micro 和 Protobuf RPC。外层消息采用 Protobuf，内部版本化命令使用 JSON，协议见 api/dispatch.proto。

## 五项能力

1. **微服务**。cmd 下为独立服务入口。internal/httpapi 提供路由、鉴权与控制器，internal/service 负责业务，internal/repository 负责数据访问，internal/domain 定义领域类型。
2. **元数据与秒传**。MySQL 保存用户、内容对象与用户文件关联。文件由 SHA-256 标识。已拥有的文件可直接复用，跨用户复用需要随机字节采样验证。采样仅适合演示，生产环境应采用经过审查的所有权证明协议并限制探测频率。
3. **分块续传**。每块最大 8 MiB。Redis 保存会话、块索引和对象键。客户端查询已完成块后重传缺失块。合并时校验完整 SHA-256。
4. **存储与转存**。Ceph RGW 使用 S3 兼容接口，阿里云 OSS 使用官方 SDK。RabbitMQ 使用持久化消息、发布确认和手动确认。转存任务状态保存在 MySQL，失败按有限次数重试，异常消息保留在 clouddrive.transfers.failed 队列。迁移校验哈希后更新存储位置，保留源对象供恢复。
5. **云原生与 CI/CD**。Dockerfile 按服务构建镜像。deploy/compose 提供本地编排，deploy/kubernetes 提供 Deployment、Service 和 Traefik Ingress。GitLab CI 检查代码并触发 Jenkins，Jenkins 推送镜像到 Harbor 并更新 Kubernetes。

## 目录

```text
api/                  RPC 协议
cmd/                  服务与数据库迁移入口
internal/app/         依赖组装和生命周期
internal/config/      环境配置
internal/domain/      领域类型
internal/httpapi/     Gin 控制器与中间件
internal/service/     业务逻辑
internal/repository/  MySQL 数据访问
internal/storage/     Ceph 与 OSS 适配
internal/messaging/   RabbitMQ 生产与消费
internal/transport/   RPC 与 Consul 适配
deploy/               编排配置
.gitlab-ci.yml        GitLab CI
Jenkinsfile           Jenkins 流水线
```

## 开发检查

Go 1.23 或以上版本。

```bash
go mod download
go test ./...
go vet ./...
go build ./cmd/...
```

测试覆盖鉴权、文件名与哈希校验以及本机环回地址上的 Protobuf RPC 往返。测试无需启动数据库或消息队列。真实对象存储和数据库集成需要单独部署环境。

## HTTP 接口

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | /v1/register | 注册 |
| POST | /v1/login | 获取 JWT |
| POST | /v1/uploads/instant | 查询是否可复用 |
| POST | /v1/uploads/claim | 提交采样证明 |
| POST | /v1/uploads | 创建上传会话 |
| GET | /v1/uploads/:id | 查询已完成的块索引 |
| PUT | /v1/uploads/:id/parts/:index | 上传原始二进制块 |
| POST | /v1/uploads/:id/complete | 合并并校验 |
| GET | /v1/files/:id | 下载文件 |
| POST | /v1/files/:id/transfer | 提交迁移任务 |

除注册和登录外，接口需要 Authorization: Bearer <token>。

注册及登录请求体包含 email、password，密码长度为 8 至 72 字节。登录返回 token。

上传初始化示例使用内容为 hello 的文件。

```json
{
  "name": "hello.txt",
  "hash": "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
  "size": 5,
  "total": 1,
  "backend": "ceph"
}
```

total = ceil(size / 8388608)，索引从 0 开始。初始化返回 upload_id。块请求直接发送二进制内容，最后调用 complete。文件大小必须大于零。迁移请求体为 {"target":"oss"} 或 {"target":"ceph"}。

秒传接口接收 name 和 hash。若返回 reused: true，直接使用文件记录。若返回 challenge_id、nonce 和 samples，客户端按每个样本的 offset 和 length 从本地文件读取字节，计算 SHA-256（nonce 的 UTF-8 字节拼接样本字节），将十六进制摘要按顺序放入 proofs 数组，并提交 challenge_id 到 claim 接口。未找到内容时返回 found: false。

## 部署配置

仓库只提供代码和配置，不会自动安装或启动中间件。Ceph RGW 和阿里云 OSS 使用外部已有的存储桶。Compose 引用 Consul、MySQL、Redis、RabbitMQ、Traefik 镜像，执行启动命令时才会拉取。

复制 .env.example 为 .env 并填写真实配置。密钥不要提交到仓库。以下命令供按需执行。

```bash
docker compose --env-file .env -f deploy/compose/compose.yaml config
docker compose --env-file .env -f deploy/compose/compose.yaml up --build -d
```

Compose 使用开发模式 Consul 和自动迁移，适合隔离的开发环境。首次启动时依赖服务可能尚未就绪，容器将按重启策略重试。

Kubernetes 部署前需准备可访问的 Consul、MySQL、Redis、RabbitMQ、对象存储和 Traefik Ingress Controller。修改 ConfigMap、镜像地址与域名，并在 clouddrive 命名空间创建 clouddrive-secrets Secret。所需变量为 MYSQL_DSN、RABBITMQ_URL、JWT_SECRET、RPC_SIGNING_KEY、CEPH_ACCESS_KEY、CEPH_SECRET_KEY、OSS_ACCESS_KEY 和 OSS_SECRET_KEY。私有 Harbor 需要配置 imagePullSecrets。生产环境先运行 go run ./cmd/migrate 完成数据库迁移，连接由 MYSQL_DSN 指定。

服务间 RPC 使用共享密钥签名，仍须通过网络隔离保护。当前 RPC 使用共享密钥签名，仍需网络隔离，不能直接暴露公网。生产部署需要配置 NetworkPolicy、TLS、服务身份认证、限流、密钥管理和监控。合并与迁移使用临时磁盘，需按文件大小配置容量。上传完成请求有超时限制，大文件生产场景应改为异步合并，并补充持久化任务状态、租约续期和幂等记录。对象存储需配置临时块及未完成分段上传的生命周期清理。元数据写入失败可能留下孤立对象，需要定期核对清理。

## CI/CD

在 GitLab 设置受保护且掩码的 JENKINS_URL、JENKINS_JOB、JENKINS_USER、JENKINS_TOKEN。Jenkins 配置 GitLab 仓库、Harbor 凭据 harbor 和 kubeconfig 文件凭据 kubeconfig。构建节点需要 Go、Docker、Trivy、Git 和 kubectl。流水线包含人工审批与失败回滚。按实际环境调整 Jenkinsfile 中的 Harbor 域名、项目名和部署权限。首次部署需先创建命名空间、Secret、配置及 Deployment，流水线随后更新镜像。


[运维与安全说明](docs/operations.md)
