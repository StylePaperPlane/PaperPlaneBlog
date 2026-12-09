# 验证与生产部署记录

2026-10-19 已将生产博客后端由 Java 切换至 Go，当前为 **1 个 Go + 1 个 standalone Redis，0 个 Sentinel**。原 PostgreSQL `memory`、Rust 音乐协议和对象保留；随后仅升级 Rust 的 release 优化参数。下方旧日期条目是历史验证记录，现行部署见 [生产部署与验证](production-20261019.md)。

## 构建与自动检查

- `node scripts/check.mjs --docker --offline` 通过：Go 格式/vet/race/集成/release、前端类型与 Lint、70 项前端测试、生产检查构建、26 项 Rust 测试、12 项 Java 参考测试、三浏览器 24 项音乐回归。
- 最后新增的 Spring BCrypt 样本、分类更新、空 PATCH 拒绝、文件夹创建及设置第二步失败回滚，再通过原备份副本上的完整 Go 测试及 `node scripts/check.mjs --scope=go --docker` 的全新隔离库 race 检查。
- `node --test scripts/core2-cutover.test.mjs` 两项通过：新配置严格保留现有 PostgreSQL/Rust 定义，并拒绝混合前后端版本或占用代理地址。
- 两份部署 Compose 解析通过；Nginx 1.30.6 使用隔离自签证书执行 `nginx -t` 通过，未使用/替换生产证书。

## 数据不变的证据

从既有完整服务器备份恢复到新建的 `core2_check` 副本，不初始化/迁移原数据库。对副本运行真实 `app.Run` 并访问全部公开及管理只读接口，前后对 public/media 的表内容、列、约束、索引、序列指纹进行比较，完全一致。

写入测试仅使用这个副本及全新 `core2_check`。测试入口同时限制库名和地址，生产 memory/paperplane 数据库不能作为测试目标。测试种子 SQL 只在全新隔离库显式装载，不进入运行镜像；源码启动链路没有 DDL 或种子写入。

## 业务与安全场景

- 文章创建、更新、删除、详情、分页、置顶、搜索；private/draft 对访客不可见，后台通过新 JWT 查询；时间保存不发生时区偏移。
- 分类创建/更新/文章计数/删除；并行创建文章和删除分类时不会产生无分类文章。
- 一级/二级标签创建和查询、按明确层级删除、有子标签时拒绝单独删除父标签。
- 说说创建/更新/删除，友链创建/重复冲突/删除。
- 图片上传/下载、文件夹创建/计数、移动/删除、路径穿越和符号链接逃逸拒绝、数据库登记失败删除刚上传的文件。
- 站点设置与账户事务；账号冲突时不部分提交，账户更新成功后站点更新失败时也完整回滚。
- Spring Security 实际生成的 cost-12 BCrypt 样本由 Go 验证成功；SHA-256 账户摘要一致，不改写既有密码数据。
- 新 JWT 签名/issuer/audience/过期/并发签发；拒绝裸 token、篡改或外来 issuer；没有旧 Java 接口别名。
- Turnstile hostname/action、token 重放拒绝、无效 secret 和供应商故障失败关闭；真实远端验证在本轮使用隔离提供方，不伪称 Cloudflare 人工挑战已通过。
- Rust 内部核验请求通过相同端点、服务 token 与 Bearer，成功 204，错误服务 token 返回 401。

## 最终运行制品

`paperplane_core2:local-check` 是本地验证镜像，本轮已重新构建验证；非 root UID/GID 10001、scratch 根文件系统、CA、嵌入时区、可写上传/临时/私有反爬目录。实际容器健康检查、公开读取、管理员读取以及 9 MiB multipart 上传与删除通过。

Linux release 使用 `CGO_ENABLED=0`、`-trimpath`、`-ldflags='-s -w -buildid='`；ELF 检查无解释器、符号表或调试段。该镜像标记为本地验证，并非已提交的生产发布；发布时须按切换手册构建同一提交的 Go/前端镜像。

## 尚未执行

- 生产 Go + 前端切换、真实管理员登录和真实 Turnstile 人工挑战。
- 真实 OSS 凭据下的远端上传/删除（Adapter 已编译，当前使用本地存储完成验证）。
- Cloudflare 账户中的 WAF / Bot Management 边缘规则变更；当前实现为仓库内 Go、前端、源站 Nginx 的反爬，生产尚未切换。

## 整站反爬追加验证

- Go 单元/HTTP/隔离数据库集成及 race 检查通过：签名 Cookie、读者与 IP 双预算、IPv6 /64 聚合、100 个并行读请求最多授权 20 篇不同文章、IP/Cookie 轮换、读文章预算在验证后不清零、重复文章不重复扣篇数、过期清理、容量限制和存储故障关闭读取。
- 挑战绑定主体/IP/cdata，5 分钟过期、单次消费；错误 action、hostname 和 cdata 拒绝，供应商故障不消耗失败尝试。HTTP 恢复流程验证后仍受 60 篇上限约束。
- 原服务器完整备份恢复到隔离 `core2_check`，真实 app.Run 的启动及公开/管理只读请求前后 public/media 数据、结构、序列指纹一致；文章创建、详情、置顶/分页/搜索返回行为继续通过，公开列表不含 noteContent，单篇返回正文。
- 前端类型、Lint、78 项测试及构建通过；新增 8 项测试验证并行请求合并、取消/超时、只读重试一次、写操作不重放、不误删管理员登录、cdata 绑定及供应商故障不放行。
- Chromium、Firefox、WebKit 各 2 项、共 6 项阅读保护流程通过：绑定挑战后恢复并行读取，冷却显示等待且不自动重试。浏览器使用隔离响应与验证组件，未声称已完成真实 Cloudflare 人工验证。
- 两份 Compose 解析、私有状态卷声明、Nginx 1.30.6 配置检查通过。`node scripts/check-reader-edge.mjs` 运行生产博客 location 的隔离副本，只有 TLS/来源限制和上游替换为本机测试环境：HTML 连续 40 次中 19 次 429；API 连续 170 次中出现 429，JSON 原因码及 Retry-After 正确；静态 JS 在 HTML 预算耗尽后仍为 200；内部核验入口为 404。具体允许次数随运行速度变化，测试不硬编码该数量。
- `scripts/check-core2.mjs --docker` 和 CI 纳入此源站限流检查。具体规则、限制和上线所需私有配置见 [整站反爬说明](anti-scraping.md)。没有向服务器部署本次 Go/前端/Nginx 变更，没有改现有业务库。
- 实际非 root release 容器挂载全新私有命名卷后健康、读写与 9 MiB 上传正常；连续读取触发 429，重启同一容器后继续使用原 Cookie 仍触发限流，证明预算没有因重启而清零。测试结束删除测试容器、私有环境文件和仅由该测试创建的卷。

## 工程化完善追加验证

- 文章摘要/详情/创建/修改类型独立，业务实体去除 JSON 标签；SQL 列表投影不含正文，公开与管理列表/搜索均无 noteContent，管理详情和公开详情包含正文。原始 createTime/updateTime/noteKey/noteCategoryName 请求字段拒绝，前端不再发送。
- Go DTO 与同一份路由定义导出 OpenAPI，前端生成类型并经 CI 一致性检查；业务表和序列不因该协议完善修改。Go 的全新隔离 PostgreSQL、vet、race、静态 release 检查通过。
- 新增文章业务规则、图片补偿/清理期限、DTO 与契约、HTTP 追踪/故障恢复、并发与有界指标等 18 个顶层 Go 单元测试场景（包含额外表驱动子场景）。验证授权范围不能由查询参数改变、创建/修改时间归服务端、空修改拒绝、原请求取消后仍补偿、补偿有截止时间及重复删除安全。
- 请求 ID 不接受外部伪造；错误 JSON 与日志可关联；日志/指标不包含测试中的 Cookie、Authorization、查询 token、原始个人路径、驱动原始错误消息。panic 仅记录函数/位置堆栈，部分响应后的 panic 中止流而不追加 JSON；慢指标接收端不会锁住请求计数。
- 指标包含请求计数、累计延迟直方图、在途请求、拒绝原因及数据库连接池；未知方法/路径/原因折叠为有界标签。服务 token 验证通过才可读取，公网源站隔离测试确认 metrics 入口 404。
- 前端生成类型检查、TypeScript、Lint、82 项测试及构建通过；Chromium、Firefox、WebKit 共 9 项通过，新增真实页面的首页/归档摘要展示及文章详情渲染。浏览器请求使用隔离数据并禁止外站访问，没有连接生产。
- 从既有备份恢复的隔离数据库上完成全业务测试，真实 app.Run 启动和公开/管理只读请求前后，public/media 内容、结构与序列指纹仍完全一致。
- 实际非 root release 容器的请求 ID、内部指标鉴权与池指标、9 MiB 上传删除及重启预算保留通过。未部署生产，未部署 Prometheus/告警平台，真实 OSS/Turnstile 验证和跨实例共享状态仍不在本轮完成范围。

## 完整博客契约追加验证（2026-10-18）

- 全部 39 个 `/api/v2` 操作使用统一路由/权限声明；OpenAPI、TypeScript 网络类型与运行时路由表均从 Go 声明生成并校验漂移。文章专用旧契约文件及导出函数已移除，无别名。multipart 上传、二进制下载、路径级别与文件夹查询均有明确契约。
- 分类、标签、动态、友链、设置、图片、登录、阅读验证均使用显式 HTTP DTO；业务模型移除 HTTP JSON 标签。管理设置不返回 userPassword，动态时间由服务端管理，分类主键/计数、友链主键、正文中的标签级别均拒绝写入。
- Go 格式、Vet、Race、全新 PostgreSQL 集成测试、源站限流检查和去符号/无调试段的静态 release 编译通过。新增路由鉴权矩阵、传输类型与权限声明检查、资源读写映射、动态时钟/错误及字段拒绝测试；真实集成成功响应按契约检查字段、必填项、空数组和嵌套类型。
- 原服务器既有备份在隔离 core2_check 恢复后，全业务流程通过；app.Run 启动及公开/管理只读请求前后的 public/media 内容、结构、序列指纹完全一致。写入测试仅发生在隔离副本，不连接生产库。
- 前端生成物一致性、TypeScript、Lint、84 项单元测试和构建通过；Chromium、Firefox、WebKit 共 12 项页面流程通过，覆盖文章、阅读验证、公开动态/友链展示及管理设置保存。浏览器只使用隔离响应，外站请求被禁止。既有大包体积提示仍存在。
- 修正类型检查暴露的分类数字 ID 比较与动态 Redux 分发错误；标签 Redux 复用同一展示转换，避免重复手写响应形状。
- 重建本地 paperplane_core2:local-check 并通过实际非 root scratch 容器验证：健康、请求 ID、公开/管理契约、内部指标鉴权、9 MiB multipart 上传/删除以及持久反爬预算在重启后保留。临时环境文件、测试容器及本轮私有测试卷在结束时清理。
- 当前仅完成本地/隔离验证，未部署 Go 到服务器；业务数据库、Rust 音乐协议和对象未变。bbolt 仍为单实例状态存储；真实 OSS、Cloudflare 人工验证及生产切换仍按切换手册执行。

本轮原始日志位于本机 gitignore 的 deploy-runtime/contracts-*.log，不包含凭据，未纳入仓库。验证制品标记为 local-contract-validation，正式发布需构建同一已提交 SHA 的 Go 与前端镜像。

## 共享状态及 P1 修复追加验证（2026-10-18）

当前实现已替换历史单实例 bbolt。完整设计、测试环境、压测数字及限制见 [共享状态与验证报告](shared-reader-state.md)。

- 共享预算、IP 新主体计数、挑战预占/消费、全局/主体/IP 并发许可，密钥/规则错配、缺失元数据、容量、崩溃过期和迟到释放均有测试。真实 Redis 100 并发及 50,000 条容量测试通过。
- 两个实际 Go release 容器 + Nginx + 私有认证 Redis（production 配置）验证跨节点 Cookie、40/65 共享桶、Go 重启、Redis SIGKILL/AOF 恢复和存储不可用 503。没有本地备用计数。实际镜像、9 MiB 上传、健康和指标通过。
- JWT 绑定当前账号凭据版本，管理接口/内部核验每次查询；改密后的旧 token 拒绝。写入后不可回显的设置凭据支持省略保持、明确空串清除；普通资料更新不覆盖它们。数据库真实查询验证文章列表/置顶/搜索/管理列表及说说最多 100 条。
- Go fmt/Vet/Race/测试/release、前端类型/Lint/84 单测/构建、三浏览器 12 流程、两份 Compose/Nginx 配置通过。原备份在隔离库验证数据/结构/序列只读不变。Java 原源码及数据库定义未动，没有生产操作。
- 待完成范围仍包括 Redis 高可用/外部告警平台、真实 Cloudflare 人工验证/OSS 远端操作、生产 Go 切换；文件孤儿定期核对留作 P2，超过 100 条的页面分页交互也需后续完善。

本轮镜像为 local-shared-state-validation，本地日志 shared-checks-passed.log、shared-backup-check.log、shared-runtime-final.log、shared-frontend-check.log、shared-config-check.log；历史验证条目为先前时点，不代表当前仍运行 bbolt。


## 2026-10-18 单机多容器、文件核对与 Redis Sentinel

本轮仅在 Docker Desktop 的隔离环境完成，未连接或更改生产服务器。开始前核对既有改动，并在 `single-host-ha.md` 写明结构、模块职责及依赖；既有业务 PostgreSQL 表/数据及 Rust 音乐服务定义不变。

- `node scripts/check-core2-ha.mjs`：真实 Nginx upstream、两个 production 配置的非 root scratch Go、三个 Redis 8.8（AOF always/noeviction/min-replicas 1）、三个 Sentinel quorum=2。9 MiB 上传/读取/删除、管理鉴权、Rust introspect、指标鉴权、请求 ID 均通过。一个签名访客 Cookie 的 65 次请求跨两个节点共 41 次 200 / 24 次 429（顺序请求中令牌按真实时间补充，不以 40 为该实验固定断言）。
- 停止一个 Go：连续健康请求仍成功，Nginx 隔离失败节点。SIGKILL 原 Redis 主节点：Sentinel 自动提升副本，两 Go 的受保护读取均返回 503。原主节点重新加入后成为副本。
- 重启两 Go：共享恢复截止时间完全不变。**实际等待默认 630 秒，不修改 Redis 时间或恢复元数据**；期间受保护读取持续 503，到期自动恢复 200，不重新初始化、不清空风险记录。三个 Sentinel 一起重启后仍保留新主节点与拓扑。
- Go 格式、vet、全量 race 单元/临时 PostgreSQL 集成测试通过；静态 release 构建没有 ELF 调试段、符号表或动态解释器。真实 Redis 并发场景 100 请求仍为 20 放行/80 挑战；50,000 条记录容量恢复场景及新增主节点恢复栅栏、跨客户端重开、缺失 HA 元数据拒绝用例通过。
- 文件核对：本地多页清单、符号链接/子目录跳过、取消、24 小时宽限、正文等引用保护、延后登记再检查、部分失败不发布成功、跨实例 advisory lock 互斥通过。额外验证单个业务池连接时仍能扫描，不被锁占满连接池。OSS 官方 SDK 的分页/前缀/游标与存在性检查通过本地 HTTP 模拟；未访问真实 OSS。
- 原完整服务器备份恢复到独立 core2_check，再次通过全部已有业务流程及新增只读核对。核对及启动读取前后业务表内容、结构、序列指纹完全不变；未重新备份、导出或操作生产数据库。
- 两份 Compose 与共用生成器一致，切换工具测试保证 Rust/PostgreSQL 服务定义保持一致、两 Go 共用挂载及配置、Redis/Sentinel 六个进程均无发布端口。Nginx 实际公开路由限流及内部端点隔离通过；预检接受本项目既有网段并拒绝其他项目网段冲突。`git diff --check` 通过。
- 新增 HA 验证进入 GitHub Actions（20 分钟超时），本地验证不等于已经在 GitHub 执行 CI。前端业务类型、Java/Rust 源码本轮未改，未重复执行此前完整浏览器/Java/Rust套件。测试容器、卷、网络及临时私密配置在结束后清理。

证据：本机忽略目录 `deploy-runtime/ha-runtime-check.log`、`ha-final-checks.log`、`ha-backup-check.log`、`ha-image-build.log`。最终镜像仅带本地验证标签，发布仍需提交后的同一 SHA 配对构建，生产 Go 尚未切换。单机容器 HA 无法覆盖整机/磁盘/Nginx/业务 PostgreSQL 故障；切换后的 630 秒保护等待是明确的可用性代价，不声称 Sentinel 零丢失或强一致。


## 2026-10-19 分页、可配置拓扑与共享检查点恢复

本节替代此前“超过 100 条尚未分页”和固定恢复期限的现行行为描述，旧条目保留为历史证据。所有操作仅在本地/临时容器执行，未连接生产。业务数据库没有新增库、表或数据改写。

- 前端类型生成一致性、TypeScript、Lint、87 单测、构建及 Chromium/Firefox/WebKit 24 流程通过。105 条以上主页、分类、归档、说说和后台可继续浏览；错误重试、筛选取消及末页删除均覆盖。分页职责与限制见 pagination.md。
- Go fmt、vet、全量 race/临时 PostgreSQL 集成测试与去符号静态 release 构建通过。原有 JWT 主动失效、凭据不回显、文件核对、业务事务及分页总数/上下界检查保留。
- 恢复检查点测试覆盖独立句柄并发、已落地响应丢失后不重放、未落地意图持续隔离、文件缺失/损坏/身份不匹配、状态回退、锁等待取消以及提交阶段客户端取消。没有固定期限恢复或旧格式自动读取。
- 真实 Redis 8.8，两个独立 Go 客户端，100 并发同主体：20 放行、80 挑战；总耗时 2.358 秒，p50 2.047 秒、p95 2.324 秒、p99 2.349 秒，Redis used_memory 1,923,680 字节。环境为 Docker Desktop Linux、Go 1.27.2 带 Race，额外 fsync/串行化成本明确存在，不据此推断生产极限。50,000 条容量耗尽、既有主体保持额度及有界过期清理恢复通过。
- 四种实际拓扑均通过：1/2 Go × standalone（1 Redis）/sentinel（3 Redis+3 Sentinel）。验证非 root scratch 容器、9 MiB 上传、鉴权/introspect/指标、共享额度、Nginx 故障节点隔离及网络冲突预检。单 Redis 原 AOF 重启按检查点恢复，没有风险窗口睡眠。
- 2 Go + Sentinel：完整副本自动提升后约 6.385 秒恢复，逐项比较原风险记录一致。Go 与 Sentinel 重启保留拓扑和状态。另暂停一个副本，完成一笔真实状态写入，再失去两个最新节点，迫使落后副本成为主节点；两个 Go 持续 503，重启仍隔离，诊断为 checkpoint_mismatch。未修改 Redis 时间、伪造恢复截止时间或清空额度。
- 演练修复 Redis 镜像入口重复追加模块参数与 CONFIG REWRITE 冲突，导致旧主再次重启失败的问题；部署脚本改为直接执行固定二进制并显式 setpriv 降权。最终矩阵使用修复后的脚本。
- 两份 Compose 与唯一生成器一致，8 项拓扑/切换纯测试通过；完整生产 Nginx 配置使用隔离证书执行 nginx -t 通过，凭据端点与原始密码分离。发布仍需同一提交 SHA 的配对镜像，当前无生产切换。

同一临时 Compose 项目另执行双 Go → 单 Go → 双 Go 的实际配置更新与 Nginx reload，整个过程确认 Redis 提交标识不变，沿用原上传与检查点卷，不执行初始化；见 checkpoint-resize-validation.log。

本地忽略日志：pagination-final-validation.log、checkpoint-go-final.log、checkpoint-deployment-final.log、checkpoint-resize-validation.log、checkpoint-config-validation.log。测试数据/卷/网络由各入口清理，故障场景只针对其自行创建的项目。未执行真实 Cloudflare 人工验证、OSS 远端操作、自动 AOF 分叉合并或磁盘灾难恢复；缺少确认历史时持续暂停是明确行为，不宣称任意故障零丢失及快速恢复。
