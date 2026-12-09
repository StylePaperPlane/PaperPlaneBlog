# PaperPlane-Core2

Java 博客后端的 Go 替代实现。入口 `cmd/server`，依赖和工具链锁定于 `go.mod/go.sum`；只有一套 `/api/v2` 博客接口，不代理 Java、不接受旧 JWT、不回退旧接口。

模块、关键文件和依赖方向见 [编码前设计](docs/design.md)。文章、分类标签、说说、友链、图片与文件夹、站点资料、登录鉴权分别拥有业务模块；PostgreSQL、文件系统/OSS、Turnstile 和 HTTP 是独立 Adapter。

独立读写模型、请求追踪、内部指标和业务测试见 [工程化实施说明](docs/engineering-improvements.md)；全部博客接口与前端生成调用见 [完整契约实施说明](docs/contract-completion.md)。业务实体不携带 JSON 协议；HTTP DTO、业务模型和 SQL 投影分别定义。

## 数据库约束

直接使用现有 public 表、字段、约束、序列、时间值、账户摘要和 BCrypt 数据。不提供迁移、初始化、默认管理员、补列、数据清洗或密码转换。启动只核验现有列并读取存储配置；不执行任何 DDL 或业务写入。缺少结构直接启动失败。

Go 不读写 Rust 的 media schema、媒体迁移记录或 public.music_tracks。已有 `/uploads/...` 引用不需要改数据库；本地文件继续绑定原上传目录。`sys_config` 中未使用的历史配置保留不动，新签名密钥只来自部署环境。

公开博客现有独立反爬模块：匿名签名身份、访客/IP 双重预算、批量取文检测、并发上限与异常 Turnstile 验证；Nginx 另管页面、接口与静态内容限流。公开列表只返回摘要，正文按篇获取。风险状态使用独立私有 Redis 的原子共享状态和并发租约，不更改业务数据库。规则、运维限制及接口见 [整站反爬](docs/anti-scraping.md)。音乐批量取钥检测和设备限制继续由 Rust 独立负责。

## 启动与配置

安装 go.mod 指定的 Go 版本，将 `.env.example` 中的配置注入进程后运行 `go run ./cmd/server`。程序不隐式装载任何 .env 文件。`CORE_DATABASE_URL` 指向现有数据库，凭据中保留字符须做 URL 编码；`CORE_UPLOAD_ROOT` 指向原上传目录。

`CORE_JWT_SECRET` 使用独立随机密钥（`openssl rand -base64 32`）；`PAPERPLANE_INTERNAL_SERVICE_TOKEN` 与 Rust 相同。登录验证使用真实 Turnstile 凭据，hostname 匹配网站，action 固定 `admin_login`。服务不可用时拒绝登录并返回可重试错误。

另生成独立 `CORE_CRAWL_SECRET`，所有节点共用；设置 `CORE_CRAWL_REDIS_URL` 连接私有持久 Redis DB 0。首次空库须显式执行 `/app/reader-state --init`，运行时不自动初始化；保留 Redis AOF 和共享密钥，限流不会因换节点、验证成功或重启而重置。生产要求密码、AOF、appendfsync always 和 noeviction。阅读异常验证复用现有 Widget，action 固定 `site_access` 并校验挑战 cdata，与登录、音乐验证隔离。

生产设置 `CORE_ENV=production` 和 `CORE_TRUSTED_PROXY_PEERS=172.30.98.2`。Nginx 通过专用网络连接 Go 的 `172.30.98.4:8080`，覆盖客户端 IP 头；开发直接使用连接 IP。Go 的 8080 端口不对公网发布。

`CORE_STORAGE=local|oss` 显式选择图片存储；省略时只读使用 sys_config 的 local.enable / ali.enable，要求且仅允许一个启用。OSS 使用原有七个存储配置项，没有自动切回本地的分支。未使用的 Java MinIO 工具不属于 Go 运行链路。

图片上传仅接受内容识别出的 JPEG、PNG、GIF、WebP、AVIF，体积上限由 `CORE_MAX_UPLOAD_BYTES` 控制且不超过 100 MiB。超过 8 MiB 的 multipart 暂存到私有进程临时目录；文件以随机名称登记，数据库失败补偿删除。文件删除在数据库删除后幂等执行，清理失败明确返回 503，重复同一删除可完成清理。不会下载或删除第三方远程图片。

## 唯一接口

JSON 响应为 `{code,message,data}`，错误同时使用正确 HTTP 状态；管理请求只接受 `Authorization: Bearer <token>`。

文章列表（公开和管理）均只返回摘要，详情才包含 noteContent。文章及动态创建/修改不接受客户端提供的 createTime/updateTime 等服务器字段；分类写入不接受 categoryKey/noteCount，友链写入不接受 friendKey，标签级别由路径决定。管理设置读取不再返回 userPassword；更新时留空保持原密码。文章 publishTime 使用 `YYYY-MM-DD HH:mm:ss`；未知字段直接 400。所有真实服务响应含服务端生成的 X-Request-ID，普通错误 JSON 同时返回 requestId 供查日志。

| 资源 | 访客 | 管理员 |
|---|---|---|
| 登录 | POST /api/v2/sessions | 新 JWT，旧登录状态作废；每次管理请求核验账号当前凭据 |
| 资料 | GET /api/v2/profile、/social | GET /api/v2/admin/settings；PUT 更新 |
| 文章 | GET /api/v2/notes、/notes/top、/notes/page、/notes/{id}；POST /notes/search | GET/POST/DELETE /api/v2/admin/notes；GET/PATCH /notes/{id}；POST /notes/search |
| 分类 | GET /api/v2/categories | POST/DELETE /api/v2/admin/categories；PATCH /categories/{id} |
| 标签 | GET /api/v2/tags/1、/tags/2 | POST /api/v2/admin/tags/{level}；DELETE /tags，body 为 {levelOne:[],levelTwo:[]} |
| 说说 | GET /api/v2/talks | POST /api/v2/admin/talks；PATCH/DELETE /talks/{id} |
| 友链 | GET /api/v2/friends | POST/DELETE /api/v2/admin/friends |
| 图片 | GET /uploads/{filename} | GET/POST/DELETE /api/v2/admin/images；PUT /images/folder；GET/POST /image-folders；GET /files/{filename} |
| Rust 鉴权 | 不公开 | POST /api/internal/auth/introspect，服务 token + Bearer，成功 204 |

表内管理路径的简写均继承 `/api/v2/admin`，访客路径继承 `/api/v2`。批量删除文章/分类/友链为 ID 数组，图片删除为 URL 数组；JSON 严格拒绝未知字段。时间字符串为 Asia/Shanghai 的 `YYYY-MM-DD HH:mm:ss`，现有 PostgreSQL timestamp 原值不移动。

全部 `/api/v2` OpenAPI 由 Go DTO 和唯一的路由声明生成：在 Core2 目录执行 `go run ./cmd/export-contract contracts/openapi.json`，再在前端执行 `npm run blog:types`，生成 TypeScript 类型和路由表。`blogRequest` 从操作名推导路径参数、查询、正文及响应，复用原 Axios 鉴权与阅读验证；阅读验证本身使用独立 fetch 防止递归重试。Go 测试与 `blog:types:check` 检查三份生成物，统一检查入口及 CI 已包含。图片上传明确为 multipart、下载为二进制，内部指标/鉴权、健康检查和公开文件入口不属于业务 OpenAPI。

`GET /api/internal/metrics` 提供请求计数、耗时直方图、正在处理数、风控拒绝与数据库池指标，要求 `X-PaperPlane-Service-Token`。该入口仅供私有网络采集，公网 Nginx 继续拒绝所有 `/api/internal/`。健康检查会检查数据库与反爬状态可读性。部署指标接口不等于已经部署监控采集器或告警平台。

## 验证

跨平台推荐 `node ../scripts/check-core2.mjs --docker`（从仓库根目录执行则为 `node scripts/check-core2.mjs --docker`）。它创建并删除独立 PostgreSQL，执行格式、vet、race、单元/集成测试和去符号静态 release 构建，不连接现有数据库。测试种子 SQL 是 Java 现有结构的冻结副本，只能在 `core2_check` 中显式执行，永不进入运行镜像。

也可设置 `CORE2_TEST_DATABASE_URL` 后执行 `go test ./...`；集成测试拒绝任何非本机/专用测试容器地址及非 `core2_check` 库名。未设置时只有集成测试跳过，不能将其声称为数据库验证通过。`CORE2_TEST_INIT_SCHEMA=1` 仅供全新隔离测试库；现有备份副本验证不设置它。

已从原服务器完整备份恢复隔离副本验证启动与所有只读查询前后全库表内容、结构和序列不变。详细结果见 [验证记录](docs/validation.md)。发布与 Rust 衔接见 [切换说明](docs/cutover.md)。本轮未自动部署 Go 到生产。

## 共享状态及安全补充

共享状态、原子性、故障恢复及部署边界见 [共享状态设计](docs/shared-reader-state.md)。reader 依赖窄的 Store/Verifier，Redis Adapter 依赖 reader 状态类型，HTTP 和身份认证不直接操作 Redis 记录。Redis 不存储原始 IP、Cookie、JWT 或验证 token。JWT 的账号凭据版本证明通过服务端 HMAC 绑定当前数据库用户名摘要/密码哈希，管理请求和 Rust introspect 每次重新查询；账号删除/重命名或密码提交变更后，后续旧 JWT 请求返回 401，数据库故障返回 503。没有增加账号字段或改写历史密码，没有旧 token 解析分支。本轮没有引入 refresh token 或独立退出撤销表。

文章的所有列表/搜索（含管理）及说说列表在 SQL 层每页最多 100 条，响应保留 data 数组并返回 total、page、pageSize。主页、分类、归档和说说使用共享加载更多交互，后台列表使用受控分页；总数来自服务端计数，筛选切换取消旧请求，超过 100 条仍可继续浏览。已通过 105 条以上内容的跨页、重试、筛选与末页删除测试。

管理设置不回显 OpenAI/GitHub token 或网易云 Cookie，只返回 `*Configured` 布尔状态。更新时省略或 null 表示保持，显式空串表示清除；普通资料保存不会覆盖密钥。修改账号或密码后前端要求重新登录。已增加启动及每 6 小时的文件核对：24 小时宽限期，跨实例互斥，只读检查登记/正文等引用及存储目录，输出候选和缺失汇总，不自动删除。


## 单机多容器

默认部署为 Nginx + 两个 Go 实例（共享上传目录和密钥）+ 一主两从 Redis + 三 Sentinel。构建/切换共用 `scripts/core2-topology.mjs`；`node scripts/render-core2-topology.mjs` 防止两份 Compose 漂移；`node scripts/preflight-core2.mjs --compose=<配置> --project=<项目名>` 只读检查私网冲突。业务池每实例 5 个连接，审计锁每实例最多另用 1 个短连接，不修改业务库表。

恢复使用独立共享检查点卷：Redis 原子提交标识与文件相同才恢复授权，不再使用固定 630 秒等待。副本完整时自动恢复；落后、文件缺失或不确定写入时持续隔离，不能清零或重启绕过。见 [恢复设计](docs/recovery-checkpoint-design.md) 与 [运行手册](docs/cutover.md)。Go 1/2 与 Redis 1/6 进程独立选择，见 [部署模式](docs/deployment-modes.md)。单机本地卷是运行前提，磁盘或整机故障不保证自动恢复；Go 尚未部署生产。
