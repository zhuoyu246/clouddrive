# 运维与安全说明

## 已实现的治理能力

- RPC 使用共享密钥 HMAC-SHA256 签名，绑定目标服务、时间戳、随机数、用户和请求内容。每个进程维护有界重放缓存，允许一分钟时钟偏差。
- 网关提供单实例、按客户端 IP 的限流。通过 TRUSTED_PROXIES 配置可信代理 CIDR，默认不信任转发头。多副本网关需在入口增加全局限流。
- Prometheus 指标位于每个进程的健康端口 /metrics。HTTP 请求和 RPC 调用产生计数，HTTP 延迟使用直方图。指标标签使用路由模板。
- 日志采用 JSON 输出。设置 OTEL_EXPORTER_OTLP_ENDPOINT 为 OTLP gRPC 地址，例如 https://collector.example.com:4317，即可导出 HTTP 与 RPC 链路。仅隔离开发环境可设置 OTEL_INSECURE=true。OTEL_SAMPLE_RATIO 默认 0.1。
- MySQL 连接池设置最大连接数、空闲数与连接寿命。数据库和上传服务的就绪检查包含 MySQL 和 Redis 连通性。
- 上传合并使用可续期 Redis 租约，文件关联使用唯一请求 ID 去重。完成结果缓存支持重复请求。
- 转存任务先写 MySQL，再由后台派发至 RabbitMQ。消费者事务领取任务，最多尝试五次，失败按指数间隔重试。过期运行租约可重新领取。GET /v1/transfers/:id 查询任务状态。请求成功返回任务记录，最终状态以查询结果为准。

## 部署配置

Compose 为 MySQL、Redis 和 RabbitMQ 配置命名数据卷，Redis 开启 AOF everysec。Consul 开发模式仅供本地使用。正式环境需独立部署高可用 Consul、MySQL、Redis、RabbitMQ 和对象存储，并配置认证、备份及故障转移。

Kubernetes 配置包含非 root 容器、只读根文件系统、临时目录、资源限制、存活和就绪探针。autoscaling.yaml 包含 HPA 和 PodDisruptionBudget，需要集群安装 metrics-server。network-policy.yaml 限制内部 RPC 的入站访问，需要支持 NetworkPolicy 的 CNI。健康和指标端口应在网络层限制访问。

创建 clouddrive-secrets 时使用密钥管理系统。secrets.example.yaml 仅供参考，需包含独立随机生成的 JWT_SECRET 和 RPC_SIGNING_KEY，两者均至少 32 字节。所有服务必须使用相同的 RPC_SIGNING_KEY。配置 Consul ACL 时通过 CONSUL_HTTP_TOKEN 注入令牌，并配置 HTTPS。凭据仅应授予所需权限，现有示例 Secret 仍为共享配置，正式部署应按服务拆分。

每个进程支持 RPC_ADDRESS、HEALTH_ADDRESS、HTTP_ADDRESS。手动运行内部服务时需为每个进程指定不同的 RPC 和健康端口，并设置可从 Consul 和其他服务访问的 SERVICE_HOST。HTTP_ADDRESS 仅用于网关。

## 备份和恢复

mysql-backup.yaml 提供每日备份 CronJob 和 PVC，需先准备 mysql-backup-credentials Secret。MYSQL_PWD、MYSQL_HOST、MYSQL_USER 由该 Secret 注入。备份账号需具备导出所需权限。集群须支持 CronJob timeZone。备份文件保留约 14 天，实际保留时间受定时执行影响。

PVC 备份仍需复制到独立、加密的备份位置。定期在隔离数据库执行恢复演练。ops/restore-mysql.sh 会覆盖目标库中的相关表，必须先确认目标、验证备份，并显式设置 RESTORE_CONFIRM=restore-clouddrive。脚本需要 Bash、gzip 和 mysql 客户端，连接信息使用 MYSQL_HOST、MYSQL_USER、MYSQL_PWD。

对象存储需配置版本控制或备份、最小权限及 parts/ 临时对象和未完成分段上传的生命周期规则。不要对 blobs/ 设置无条件过期。Redis AOF 可能丢失最近一秒写入；会话仍受 TTL 限制。

## 发布

Jenkins 流水线先执行测试、构建和 Trivy 镜像扫描，随后推送 Harbor。部署需要人工批准。发布失败时尝试回滚已更新的 Deployment。构建节点需安装 Go、Docker、Trivy、Git 和 kubectl。数据库结构变更应先在备份后运行 cmd/migrate，并评估向后兼容性。

## 上线边界

当前 RPC 签名使用共享密钥，重放缓存仅在单个进程内有效。正式环境应使用服务身份体系、mTLS、密钥轮换和跨副本重放防护。签名不加密请求内容。Kubernetes 可通过服务网格或受控代理提供 TLS。

转存租约固定一小时，超长任务需要续租和更强的跨存储条件更新。迁移保留源对象，需要离线核对与清理。上传合并使用临时磁盘，当前请求超时和 Pod 临时磁盘大小限制了可处理文件大小。大规模业务应改为异步合并并补充容量控制。

随机采样秒传仅供演示，需要经审查的所有权证明协议。仍需开展真实中间件集成测试、并发及故障恢复测试、备份恢复演练和安全审计。上述配置不能替代实际环境验收。
