> 2026-10-19：现行恢复使用独立共享检查点，不再使用固定 630 秒等待；见 [恢复设计](recovery-checkpoint-design.md)。下文为此前共享 Redis 的历史设计与验证记录，历史分页限制也已由新分页实现替代。

# 共享反爬状态：实施与验收

## 目标和职责

直接替换本地 bbolt，不保留本地降级。独立 Redis 保存风控状态，不对业务 PostgreSQL 执行 DDL、清库或迁移。Rust 音乐风控和 JWT 认证的职责不变。

| 文件 | 职责与依赖 |
| --- | --- |
| `internal/reader/state.go` | 风控状态值、原子更新/并发租约存储接口；不依赖 Redis、HTTP、JWT |
| `internal/reader/service.go` | 身份 HMAC、纯规则调用、挑战预占/消费、共享预算；依赖注入 Store、Verifier |
| `internal/readerstate/redis.go` | 有界 CAS 事务、Redis 时间、容量、过期清理、状态完整性与规则指纹检查 |
| `internal/readerstate/scripts/*.lua` | 快照、CAS 提交、租约获取/释放；原子操作多主体状态，脚本不含风险规则 |
| `cmd/reader-state` | 显式初始化全新独立 Redis；运行进程不得自动初始化丢失的状态 |
| `internal/httpapi/reader.go` | 可信客户端信息及请求截止时间；不解析 Redis 状态 |
| `internal/app` / `config` | 组装共享状态、严格配置、健康检查与安全诊断 |
| 部署配置及测试脚本 | 私有认证 Redis、持久 AOF、noeviction、隔离测试、多实例验收 |

依赖方向：HTTP → reader；readerstate → reader 的存储接口/状态值；app → 两者。认证只产生和验证管理员令牌，不能通过反爬验证取得管理员身份。Redis 仅收到 HMAC 主体/IP、文章编号、随机挑战与许可 ID，不收到原始 IP、Cookie、JWT、密码或 Turnstile token。

## 一致性与安全不变量

- 所有实例使用固定命名空间，共享请求/文章预算、IP 新主体计数、挑战尝试与单次消费、读者/IP/全局并发租约。验证和换节点不重置预算。
- 状态提交比较完整快照，冲突有限重试；只在成功提交后放行。Redis 时间决定桶、窗口、验证期限和租约，实例时钟不能增加预算。
- 元数据绑定协议、规则和 HMAC 密钥指纹；不匹配的实例不能加入。运行时每次原子操作均验证元数据；丢失后返回 503，不静默重建。
- 风险规则留在 Go；Lua 只负责存储原子性。回调可重算，不能含网络调用或外部副作用。
- 并发许可唯一且幂等释放；短租约回收崩溃节点，HTTP 截止时间短于租约。已过期许可的迟到释放不得影响其他请求。
- 验证挑战先原子预占，供应商返回后以预占 ID 原子消费；并行或跨实例重放最多一次成功。供应商不可用撤销对应预占，不重置预算，不计用户违规。
- Redis 故障、内存耗尽、元数据缺失、状态损坏或规则不一致均失败关闭。生产要求 AOF、appendfsync always、noeviction、独立密码和私有网络；禁止业务代码清空数据库。

## 验收

至少两个独立客户端/实例并行访问：100 次取文不超支、节点切换及重建不清零、IP/IPv6 聚合一致、并发租约总量一致、崩溃租约到期恢复、迟到/重复释放安全、挑战跨节点验证及重放只成功一次、故障和丢失元数据关闭读取、规则/密钥错配拒绝启动、AOF 重启保留状态。CI 使用独立 Redis 和 PostgreSQL，不连接生产。

## 部署边界

多 Go 实例共享 Redis 后无需粘性会话。Redis 本身的副本切换、跨机容灾不在普通单 Redis Compose 中自动成立；未经确认不能把异步复制切换声称为零丢失。博客图片存储、Nginx 上游发现和节点文件共享仍各有独立部署要求，不能靠共享风控状态一项声称整套应用已完成任意水平扩容。

参考：[Redis 脚本原子执行](https://redis.io/docs/latest/develop/programmability/eval-intro/)、[Redis 持久化](https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/)。

## 本轮安全与性能补充

- JWT 继续固定 HS256/issuer/audience/有效期，增加账号当前凭据的服务端 HMAC 版本证明；每次管理请求和 Rust introspect 重新查询现有账号。改密/改名/删除账号后后续旧 token 失败，数据库不可用返回 503。它不依赖反爬 Redis，不给匿名验证授予管理权限，不新增账号字段或重写旧哈希。已进入处理阶段的请求不承诺被远程中断；本轮没有新增 refresh token 或独立退出撤销名单。
- 所有文章列表/搜索 SQL 上限 100，说说 SQL 上限 100；原分页默认 4、上限 100。接口仍返回数组，超过 100 条的页面分页交互尚需按业务继续建设，不能把列表长度当全站总数。
- 后台设置仅返回 OpenAI/GitHub/网易云凭据的 Configured 标志。更新的 secret 指针 nil 表示保持，空串表示明确删除；SQL COALESCE 在原事务内保留未修改凭据，避免先读取后回写造成并发覆盖。HTTP DTO 不允许提交只读标志。
- 图片删除崩溃后遗留对象周期只读核对已完成（见单机 HA）；没有引入消息队列、分布式事务或自动删除不明对象。

## 验证结果（2026-10-18）

- 格式、Vet、Race、Go 测试、临时 PostgreSQL、静态无调试/符号段 release、契约漂移及源站 Nginx 限流通过。原 bbolt 依赖和状态路径代码已移除，测试用 miniredis 未链接进服务器二进制。
- 真实 Redis 8.8、AOF appendfsync always，两个独立 Go 客户端同时争用同一主体，100 请求恰好 20 放行 / 80 要求验证。Docker Desktop Linux 环境获配 20 vCPU / 33,490,108,416 bytes 内存，Go Race 开启；一次本机样本 wall 537 ms、P50 322 ms、P95 504 ms、P99 527 ms，Redis 当时约 3.05 MB。这个偏保守的热点主体样本不代表生产 SLA 或全站吞吐量。
- 真实 Redis 填充 50,000 条合成记录后，新主体被拒绝而既有主体预算保留；过期状态有界清理后准入恢复。没有通过淘汰活跃记录或重置预算恢复容量。内存/OOM 仍是运维边界，提供记录数/上限、过期积压、内存与 CAS 重试指标。
- 两个实际非 root scratch Go 容器，以 production 配置、独立数据库连接池、相同 Redis 经 Nginx 轮询，无粘性会话。同一 Secure 签名 Cookie 的 65 次请求共 40 次 200 / 25 次 429，观察到两个节点；Go 节点重启及 Redis SIGKILL + AOF 恢复后预算仍保留；Redis 不可用为 503，未启用本地放行。
- 实际 release 容器的健康、请求 ID、管理/公开契约、指标鉴权、9 MiB multipart 上传删除通过。Redis 私密配置文件明确交给 redis 用户，避免官方镜像降权后读不到 0600 配置。
- 既有服务器备份恢复到隔离 core2_check，全业务流程通过；真实 app.Run 启动和公开/管理只读前后 public/media 数据、结构、序列指纹完全一致。改密旧 JWT 拒绝、秘钥不回显/省略保留/明确清空、数据库实际 105 条样本的 100 条查询上限均通过。
- 前端类型、Lint、84 项测试、构建以及 Chromium/Firefox/WebKit 12 项流程通过；两份 Compose 和 Nginx 解析通过。CI 新增独立真实 Redis，测试拒绝非测试密码/地址，不连接生产。

原始证据为本机 gitignored 的 deploy-runtime/shared-*.log。未连接或升级生产服务器，未更改 Rust 音乐对象/协议或业务库结构。生产切换仍须使用同一已提交 SHA 的前后端，按切换手册显式初始化新 Redis；普通发布不运行初始化。Redis 自动跨机故障转移与完整告警平台未部署。
