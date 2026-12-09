# Go 与前端的一次切换

这是从 Java 首次切换到 Go 的历史手册。生产已完成切换，见[生产部署记录](production-20261019.md)。首次切换沿用既有业务数据库和 Rust 音乐服务，Go 直接读取既有结构。

## 先准备制品

提交已验证的源码版本，用同一个 40 位提交 SHA 构建 `paperplane_core2:<sha>` 和 `paperplane_blog:<sha>`。Go Dockerfile 使用 `CGO_ENABLED=0`、`-trimpath`、`-s -w` 和非 root scratch 镜像，附带 CA、时区数据及可写临时目录。前端需要真实登录/音乐站点密钥。

生成新的随机 `CORE_JWT_SECRET`，在服务器私密环境文件中添加 `CORE_DATABASE_URL`（使用现有库和现有账户，不改密码/角色/结构）。保留 Rust 的服务 token、所有 PPM2 密钥、授权数据和对象路径。原上传目录须允许 UID 10001 读写，先用临时文件检查或按部署权限策略授权，不能移动或重写原图片。

整站反爬使用独立 `CORE_CRAWL_SECRET` 和原始 `READER_REDIS_PASSWORD`（`openssl rand -base64 32`）。生成器根据 standalone/sentinel 自动生成无凭据连接地址，不再手工对 URL 编码。各 Go 共享相同密钥、规则、Redis 与本地 `reader_checkpoint` 卷；检查点仅保存提交标识，不存业务数据。首次初始化同时要求 Redis 和检查点为空，运行时不重新初始化。现有登录 Widget 同时用于 site_access，只在异常访客读取时显示。数量配置及四种组合见 [部署模式](deployment-modes.md)。

线上当前音乐对象的实际目录为 `/home/ubuntu/paperplane-rust-release-20261018/release/objects`；原 `/opt/paperplane/media/data/objects` 已移出公开目录。**不要直接用样例 Compose 的相对路径覆盖现有配置**，也不要让 Go 上线重新迁移或重启 Rust。

## 准备可审阅配置

在服务器私密目录中对现有 Compose 执行 `docker compose config --no-interpolate --format json` 并保存。不要使用已展开环境变量的输出作公开日志。将本次 `PaperPlane-Blog/nginx.production.conf` 预先放到新的固定目录，它包含独立的生成 upstream，按选择转发到 Go 的 `172.30.98.4`，或同时使用 `.5`，Rust 仍为 `.3`，Nginx 仍为 `.2`。

运行仓库脚本：

```text
node scripts/prepare-core2-cutover.mjs --compose=<现有未展开JSON> --out=<新私密JSON> --core-image=paperplane_core2:<sha> --frontend-image=paperplane_blog:<sha> --nginx-config=<服务器新配置绝对路径> --reader-scripts-dir=<已复制Redis脚本的服务器绝对目录> --upstream-config=<新upstream绝对路径> --instances=2 --redis-mode=sentinel
```

脚本只写新文件，不部署；它断言 PostgreSQL 与 Rust 的服务定义完全不变，并保留现有对象、证书、网络和上传目录。Go 使用专用代理地址 `.4`/`.5` 和同一原上传挂载，新增仅 Redis/Sentinel 和 Go 连接的 reader_state 私有网络（172.30.99.0/27）；PostgreSQL/Rust 定义完全不变。输出以 0600 创建且拒绝覆盖现有文件。

使用私密环境文件执行新配置的 `docker compose config -q`，确认数据库卷没有变化、Rust image/环境/对象挂载没有变化、Go/Rust 没有宿主机端口映射。以隔离证书执行新 Nginx 的 `nginx -t`，检查 `.4`/`.5` 未被其他容器占用。运行 `node scripts/preflight-core2.mjs --compose=<新配置> --project=<现有Compose项目名>` 检查两个网段与本机现有 Docker 网络的冲突；不得为了通过预检删除不明网络。Go 的 `MEDIA_*`、SQLx、旧媒体解密工具均不参与这次切换。

## 切换与核验

保留已有完整备份即可；另存当前 Compose/环境/Nginx 小快照和运行镜像引用。冻结后台写入并记录业务结构、行内容、序列指纹。先复制 `deploy/redis-entrypoint.sh`、`redis-healthcheck.sh`、`redis-sentinel.sh`、`sentinel-healthcheck.sh`（LF 换行）到上述脚本目录。使用新配置单独 `up -d --wait paperplane_reader_state paperplane_reader_replica_1 paperplane_reader_replica_2 paperplane_reader_sentinel_1 paperplane_reader_sentinel_2 paperplane_reader_sentinel_3`，确认三个 Redis/三个 Sentinel 健康及至少一个同步副本；standalone 选择只启动 paperplane_reader_state，不引用其他五个服务。然后 `docker compose run --rm --no-deps --entrypoint /app/reader-state paperplane_backend --init` 初始化空库。它拒绝任何非空库或已存在的检查点；常规发布不能再次执行初始化，丢失状态必须恢复备份。初始化仅使用 Go 环境配置，不连接或迁移业务库。当前生产未部署 Go/旧反爬 Redis；若在其他环境已经存在旧直连状态，不能清空重建或套用此首次初始化步骤，应另行离线迁移。缺失角色配置的现有 AOF 卷不会自动重建配置。

在短暂切换窗口中只对选择的 `paperplane_backend`、可选 `paperplane_backend_2`、`paperplane_frontend` 执行 `docker compose up -d --no-deps`，不执行全栈 down/up，不重新创建 PostgreSQL 或 Rust。

Go 启动及访客/管理只读接口核验前后再次对比指纹，必须完全一致。检查新登录、文章/图片/设置、后台音乐管理与 `/api/internal/auth/introspect`；浏览器旧 tokenKey 不再使用，新登录状态为 core2AdminToken。外网 `/api/internal/*` 继续由 Nginx 拒绝，旧 `/api/public/*`、`/api/protected/*`、`/api/login*` 无别名。

本次配对前端使用生成的完整博客协议：管理列表也只取摘要，编辑单独取详情；创建/修改不再发送 createTime/updateTime，旧字段直接拒绝；动态也不再发送审计时间，分类/友链不发送只读主键或计数，设置读取不含 userPassword，更新留空不改密码。列表响应增加 total/page/pageSize，前台加载更多与后台分页同步使用新协议；全部前端调用使用生成路由和类型，不能单独切换后端。核验 X-Request-ID 能对应内部日志；仅从私有网络带服务 token 访问 `/api/internal/metrics`，无 token 为 401，公网必须为 404。指标不暴露原始路径、身份或凭据。

匿名音乐的 Rust 会话、租约和分段授权不需要作废，正在播放的音频不需要迁移。管理员重新登录后，Rust 通过唯一内部鉴权端点验证新 Go Bearer JWT。

若 Go 验证失败，停止发布新前端/入口并保留故障现场修复；不自动恢复旧 Java 登录接口、旧 token 解析器或音乐整曲取钥接口。数据库没有迁移可回滚，禁止拿旧整库备份覆盖当前业务数据。

## 验证限制

本轮验证了本地存储、完整备份副本、全新测试库、非 root release 容器、9 MiB multipart 暂存、鉴权契约和并发数据引用。OSS Adapter 已编译并使用官方 SDK，但没有真实 OSS 凭据进行远端集成测试。真实 Turnstile 人工挑战及生产 Go 切换尚未执行。

## 单机 HA 运行边界

默认两个 Go 实例，无粘性会话；每实例业务池 5 个连接，核对运行时每实例最多额外 1 个独立锁连接。Nginx 被动隔离连接失败的节点；不启用 non_idempotent 请求重试。两个实例必须同时更新，密钥、规则、存储根和环境完全一致。

Redis/Sentinel 配置、AOF 与独立检查点卷均须持久保留。恢复判定是 Redis 原子提交标识与共享文件一致，取消固定等待；副本完整时恢复，落后、检查点缺失/损坏或不确定写入时受保护读取持续 503，重启 Go 不能解除隔离。`docker compose exec -T paperplane_backend /app/reader-state --status` 输出 ready 与稳定原因码，隔离时退出非零。该命令可能确认已落地的待确认提交，但不重放请求、不重建状态。禁止通过重新初始化、清空 Redis、删除检查点或修改标识解除隔离。

`checkpoint_mismatch` 表示当前 Redis 不具有最后确认的历史；`checkpoint_uncertain` 表示待确认操作无法证明已落地；`checkpoint_missing/invalid` 表示文件缺失或无效。先停止受保护流量并保全各 Redis 原始 AOF、持久角色配置和检查点卷，避免旧主重新加入覆盖分叉证据。仅在可信副本/原卷确实包含检查点标识时恢复该完整历史；取不到证据则保持暂停并诊断，不以较旧备份冒充当前状态。这里没有自动日志合并或强制解锁入口。备份这两份状态时应先停止所有 Go 风控写入并等待在途请求结束，形成配对快照；单独回滚任一份不受支持。磁盘丢失不能靠 Sentinel 解决，详见 [恢复设计](recovery-checkpoint-design.md)。

管理员鉴权仍查询原业务数据库，Rust 音乐不依赖此反爬 Redis。Redis 副本不替代备份；密码轮换需处理实际选择拓扑的持久私密配置与应用配置，不能只改环境变量。

文件核对默认启动执行并每 6 小时运行，24 小时宽限期，只读报告孤儿候选与登记缺失文件，不自动删除。日志仅含数量和最多 20 个文件名 SHA-256 前 16 位十六进制摘要；不回显完整地址。私有 `/api/internal/metrics` 提供核对成功时间/失败计数/候选数量和反爬存储可用性/隔离状态。需对核对超过 12 小时没有成功、候选/缺失增加、Redis 不可用和持续隔离设置监控；本仓库未部署监控采集平台。

验证入口为 `node scripts/check-core2-ha.mjs`：独立 core2_check、全新临时卷、两个实际 scratch Go、真实 Sentinel 自动提升、完整检查点恢复与落后副本持续隔离，结束清理所有测试容器/卷。它不接受生产地址。单机仍有主机、磁盘、Docker 网络、Nginx 和业务 PostgreSQL 单点，不提供整机故障容灾。
