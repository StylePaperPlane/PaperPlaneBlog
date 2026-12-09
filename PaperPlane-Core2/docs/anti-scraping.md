# 整站反爬：实现设计与运维约束

## 范围与依赖方向

Nginx 负责 HTML、静态文件、图片及接口的粗限流和连接上限；Go 的公开博客接口负责匿名访问主体、文章批量遍历、持久化预算和异常验证。Rust 音乐风控保持独立。公开内容仍可被正常浏览器保存，分布式真人采集不能被完全阻止。

实现目录与职责（先设计，再实施）：

| 文件/模块 | 职责 |
| --- | --- |
| `internal/reader/rules.go` | 明确时间和风险事实下的纯规则，稳定原因码；不依赖 HTTP |
| `internal/reader/state.go`、`internal/readerstate/` | 状态接口、Redis 原子 CAS、多主体配额、共享租约及过期清理；不访问业务 PostgreSQL |
| `internal/reader/service.go` | 签名匿名身份、IP 隐私摘要、并发许可、验证挑战与单次消费 |
| `internal/httpapi/reader.go` | 公共接口分类、可信 IP、Cookie、403/429/503、挑战接口 |
| `internal/turnstile/verifier.go` | 服务端校验 hostname、action、cdata，保留严格的登录校验 |
| 前端 `features/site-access/` | 单例异常状态、并行请求合并验证、重试、验证弹层 |
| Nginx 配置 | Cloudflare 源地址验证、限流、静态内容独立预算 |

依赖：`httpapi → reader`，`readerstate → reader.Store`，`app → reader / turnstile / httpapi`。reader 只依赖一个窄的验证接口；规则不创建网络客户端，不解析代理头。公开文章列表只查询和返回摘要，正文只有单篇接口返回，前后端同步切换，无旧接口分支。

## 默认策略

- 匿名身份为服务端签名、HttpOnly、SameSite=Lax Cookie，24 小时过期；生产使用 Secure、`__Host-` 前缀。换 Cookie 不清除 IP 预算，换 IP 不清除 Cookie 预算。
- 请求令牌桶：每匿名主体容量 40、每秒补 2；每 IP 容量 160、每秒补 8。命中返回 429 和 Retry-After，验证不重置预算。
- 10 分钟窗口内不同文章：匿名主体超过 20 篇需验证，验证后最多 60 篇；IP 超过 180 篇需验证，最多 600 篇。已读取文章不重复消耗篇数，但请求仍限流。
- 每 IP 10 分钟创建超过 30 个匿名主体，新增主体需验证；不直接封禁整个共享 IP。
- 同一 IP 窗口最多建立 300 个持久主体，超过后拒绝新增主体并给出窗口恢复时间，既有读者仍受自身预算保护；防止不断清 Cookie 撑满全局状态文件。
- 同时处理最多 128 个公开请求，每主体最多 6 个、每 IP 最多 16 个。超限立即 429，无无限等待队列。
- 异常时才显示 Turnstile；使用现有 Widget，action 为 `site_access`。挑战绑定签名主体、IP 摘要和随机 cdata，5 分钟过期，最多 5 次提交，事务内单次消费。验证成功有效 10 分钟，不重置请求和文章预算。异常验证有独立并发上限。
- 公开 API 的来源只接受明确的 Nginx 对端与其覆盖的 X-Real-IP；开发忽略代理头。IP 的 IPv6 地址按 /64 聚合后 HMAC，不记录原始 IP、Cookie、token。UA、Referer、robots.txt 不作为授权依据。
- 反爬存储不可用返回可重试 503，不自动放行。接口响应始终 no-store。冷却与验证失败不注销管理员。

## 独立持久化，不改业务库

`CORE_CRAWL_REDIS_URL` 连接私有独立 Redis DB 0；`CORE_CRAWL_SECRET` 为所有 Go 实例共同使用的独立 base64 32 字节以上随机密钥。生产 Redis 配置为 AOF、appendfsync always、aof-load-truncated no、noeviction，私有网络且不发布 6379。密码独立生成并 URL 编码，不能复用 JWT 密钥。应用每次存储操作验证协议/规则/HMAC 配置指纹及状态计数，不一致或丢失返回 503，不自动初始化或降级。

首次部署先单独启动 Redis，并用 Go 镜像的 `/app/reader-state --init` 显式初始化全新空库；现有状态不可覆盖。随后启动 Go 和配对前端。全部实例使用同一逻辑命名空间；换节点不重置预算，不需要粘性会话。原 bbolt 实现、文件路径环境变量和本地自动降级已移除。Go 尚未部署生产，无在线 bbolt 数据需要搬迁。

预算和验证均采用原子快照/CAS：冲突有限重试（最多 128 次，总计 2 秒），只有成功提交后授权；Redis 时间决定桶、窗口和租约。挑战先以随机预占 ID 防止并行调用，8 秒供应商调用后原子消费，预占/全局供应商并发跨实例共享。供应商故障只退还本次预占对应的尝试，不清零任何预算。认证模块及管理员 JWT 不参与匿名挑战。

每次公开请求持有 30 秒共享并发许可，HTTP 上下文与写截止时间为 20 秒；完成后按唯一许可 ID 幂等释放。节点崩溃后许可到期回收，迟到释放不会扣减其他请求。读者/IP/全局并发限制跨实例生效。

最多 50,000 个状态，闲置 24 小时到期。每次快照最多清理 128 个过期状态并处理当前主体的过期记录；不用无界扫描，也不淘汰活跃预算。记录数达到上限时拒绝新增状态，已有完整主体/IP 状态仍可更新；Redis 内存不足/写失败仍可能关闭读取，不能承诺容量耗尽完全不影响正常访客。Redis 256 MB 内存上限和 noeviction 是保护边界，需要监控容量并提前扩容。

内部 metrics 提供记录数/上限、过期积压、Redis used_memory/maxmemory、CAS 重试，以及既有 reader_store 故障/拒绝原因。建议容量比例或内存比例超过 80% 持续 5 分钟告警，reader_store 故障增加或状态指标消失立即告警。仓库提供指标，尚未部署外部 Prometheus/告警平台。

备份 Redis 的完整 multipart AOF 目录和私密配置/共享密钥；停止 Redis 后复制或使用经过验证的持久化备份流程，禁止只复制一个正在重写的 AOF 片段。恢复后验证元数据、AOF 状态和共享预算，再恢复读取。状态丢失时保持 503，由运维恢复，不能通过清空数据重置风控。共享状态不等于 Redis 自动高可用；异步副本切换的数据丢失语义需独立评估。详见 [共享状态设计与验收](shared-reader-state.md)。

Nginx 对 API 超限返回带原因码的 JSON 429；页面/图片超限返回 429，不能伪装成成功 HTML。JS/CSS/字体有单独宽松预算，避免正常首屏加载误伤。Cloudflare 缓存命中的静态响应不经过源站限流；边缘全网风控仍需 Cloudflare WAF/Bot 配置，不能把源站规则称为已开启 Cloudflare Bot Management。

## 协议

`POST /api/v2/site-access/challenge` 取得 `{challengeId, expiresAt}`；`POST /api/v2/site-access/verify` 提交 `{challengeId, token}`。仅用于恢复公开博客访问。拒绝响应含 `reason`、`retryAfter`、`verificationRequired`；403 表示需验证，429 表示冷却，503 表示依赖不可用。前端只自动重试被拒绝的公开只读请求一次，验证失败支持手动重试，不重放写操作。

公开和管理员列表均不含 `noteContent`，只有单篇详情返回正文；所有文章列表和搜索最多返回 100 条，原分页接口仍按 4 条默认分页，说说最多 100 条。文章标题、摘要、标签与时间仍可用于目录、搜索与归档。

参考：[Turnstile 服务端验证](https://developers.cloudflare.com/turnstile/get-started/server-side-validation/)、[Nginx 请求限流](https://nginx.org/en/docs/http/ngx_http_limit_req_module.html)、[Nginx 连接限流](https://nginx.org/en/docs/http/ngx_http_limit_conn_module.html)、[Redis 原子脚本](https://redis.io/docs/latest/develop/programmability/eval-intro/)。


### 单机多容器与主节点切换

生产支持独立选择 1/2 个 Go，以及 1 Redis 或 3 Redis + 3 Sentinel；私有 172.30.99.0/27 不发布 6379/26379。首次空库与空检查点显式初始化，运行时不初始化丢失状态。共享本地检查点与 Redis 原子提交标识相同才能恢复；副本落后或证据缺失持续 503，不再固定等待风险窗口。静态页面和 Rust 音乐独立。配置、诊断与限制见 [部署模式](deployment-modes.md)、[恢复设计](recovery-checkpoint-design.md) 和 [运行手册](cutover.md)。
