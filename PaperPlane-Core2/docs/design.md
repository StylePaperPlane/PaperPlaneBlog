# Go 博客后端设计（编码前记录，2026-10-18）

## 已核查的现状

- 根目录尚无 Core2、go.mod 或 Go 实现。Java 的 controller、service、dao、mapper、实体、SQL、登录验证和文件存储已逐项检查。
- 当前未提交改动包含 PPM2/Rust 风控、播放器、代理和构建流程；这些改动原样保留，不重置、不覆盖。Rust 已于本日上线，21 首音乐、838 段和两个歌单已验证。
- Java 实际业务：文章与置顶/分页/搜索、分类及文章计数、两级标签、说说、友链、图片/文件夹/上传下载、站点设置/社交资料、SHA-256 账户查询与 BCrypt 密码、Turnstile 管理员登录、JWT 及 Rust 内部鉴权。
- PostgreSQL 的 public.app_user/categories/friends/images/image_folders/notes/tag_level_1/tag_level_2/talks/web_info/sys_config 是 Go 读取和正常业务操作的现有表。public.music_tracks 是遗留数据，不转入 Go 音乐接口、不删除。media schema 和 public._sqlx_migrations 仅由 Rust 管理。
- Java 启动初始化会写默认资料、迁移密码等，Go 不照搬：没有迁移器、AutoMigrate、初始化账号、种子数据或启动修复写入。

## 目录与关键文件

```text
PaperPlane-Core2/
  go.mod / go.sum                     固定 Go 工具链和依赖
  cmd/server/main.go                  信号、进程退出；唯一入口
  internal/app/app.go                 创建连接池、读取部署/数据库配置、装配模块、优雅停机
  internal/config/config.go           强类型环境配置、参数校验；不包含生产凭据
  internal/domain/errors.go           业务错误与校验；不依赖 HTTP/SQL
  internal/notes/{model,service}.go    文章可见性、发布时刻、分页搜索、写入规则
  internal/taxonomy/{model,service}.go 分类规范化、两级标签、删除及计数
  internal/talks/{model,service}.go    说说内容及时间规则
  internal/friends/{model,service}.go  友链内容和地址校验
  internal/identity/{model,service,token}.go
                                      账户摘要、BCrypt、登录流程、仅新 JWT、管理员核验
  internal/settings/{model,service}.go
                                      站点设置与登录资料的事务更新、公开资料投影、密码不回传
  internal/images/{model,service}.go  上传/数据库登记补偿、文件夹、移动、删除、下载
  internal/filestore/{local,oss}.go   本地/阿里 OSS 存储实现，路径限制、有界流式 IO；显式选择
  internal/turnstile/verifier.go      服务端验证 success/hostname/admin_login，超时失败关闭
  internal/postgres/
    store.go                         pgx 连接与事务、schema 只读核验、错误转换
    notes.go / taxonomy.go / talks.go / friends.go / identity.go / settings.go / images.go
                                      明确字段与参数化 SQL，各文件只负责对应业务的数据访问
  internal/httpapi/
    router.go / middleware.go / response.go
                                      唯一路由表、Bearer 鉴权、可信代理、请求上限、错误/日志
    notes.go / taxonomy.go / talks.go / friends.go / identity.go / settings.go / images.go
                                      解析和响应；业务判断交给模块
  tests/integration/                  现有结构隔离副本上的 HTTP/SQL/事务/并发验证
  Dockerfile / .dockerignore / .env.example
                                      非 root、静态 release、-trimpath、-ldflags=-s -w
  README.md / docs/design.md / docs/cutover.md
                                      使用、职责、切换和数据库不变证据
```

依赖方向：`cmd → app → httpapi / postgres / filestore / turnstile → 业务模块 → domain`。业务模块定义实际消费的存储/验证 Interface，PostgreSQL 和外部验证是 Adapter；HTTP 不拼 SQL，PostgreSQL 不返回 HTTP，业务模块不读取环境变量。只为真实外部依赖建立 Interface，不生成通用 BaseService、万能 CRUD 或空目录。

## 唯一新协议与调用方切换

- 博客统一 `/api/v2`：`POST /sessions`；公开 `/profile`、`/social`、`/notes`、`/notes/top`、`/notes/page`、`/notes/{id}`、`POST /notes/search`、`/categories`、`/tags/1`、`/tags/2`、`/talks`、`/friends`。
- 管理接口统一 `/api/v2/admin`：文章列表/搜索/详情/创建/PATCH/批量删除；分类/两级标签/说说/友链；图片上传/列表/删除/移动、文件夹；站点设置 GET/PUT。公开文章查询只返回 public，后台查询必须鉴权，修复旧实现通过公开接口读取私密/草稿的职责混淆。
- 所有管理员请求唯一使用 `Authorization: Bearer <new token>`。新令牌指定 issuer、audience、subject 和时效；不验旧 Java JWT，不接受裸 token，不维持 Java 路由别名。
- Rust 当前依赖的 `/api/internal/auth/introspect` 是仍在使用的跨服务契约，保持这一个明确端点：相同服务 token 加新 Bearer JWT，成功 204，失败 401。Rust 不需要读取 Go 的数据库或签名密钥。
- 前端博客调用与音乐管理请求同步改 Bearer。移除未使用的 `/api/login/auth` 调用。前端显式区分公开/管理文章查询；不按失败状态回退到旧端点。
- `/uploads/{filename}` 是数据库中现有图片引用，不改写保存的 URL；路径校验属于文件资源职责，并非旧后端兼容分支。既有数据库时间列保持 timestamp 语义，JSON 保持站点时间格式，集中转换而不修改历史值。

## 数据与安全不变量

- 不修改现有数据库结构，不清空或为重构改写任何业务数据；所有开发写入测试只发生在新建的隔离数据库。Go 启动和只读请求前后核对结构、行内容与序列指纹。
- 明确 schema 为 public；Go 不触及 media 或媒体迁移记录。生产数据库不进入 CI。测试只允许本机/专用容器中的 core2_check 数据库。
- `sys_config` 仅只读装载仍需要的配置；新 JWT 签名密钥来自部署环境。BCrypt 和账户 SHA-256 是现存数据格式，直接验证，不迁移/回写密码。
- 设置修改在一次事务内更新 web_info 与对应的 app_user，不全表覆盖账户；空密码不改凭据，不向响应返回密码散列。
- 存储明确选择 local 或 OSS，配置错误启动失败，不自动降级。无调用方的 MinIO 工具类和旧音乐 CRUD 不带入新实现。
- 上传有体积上限、随机文件名、类型检查、流式写入，数据库失败补偿删除刚上传文件；文件和数据库不能组成分布式事务，删除失败必须明确报告并允许幂等重试，不谎称原子性。
- 开发忽略代理头；生产仅接受显式可信 Nginx 对端的规范化客户端 IP。日志不记录授权头、密码、数据库 URL、Turnstile token 或原始 IP。

## 验收与发布边界

Go 单元/HTTP 测试、隔离 PostgreSQL 集成测试、`go vet`、race 测试（可用平台）、release 构建、前端类型/Lint/测试/构建、Rust 内部鉴权衔接。隔离副本上验证全业务读写、私密文章隔离、事务回滚、路径穿越、认证和启动无写入。

本轮实现与验证先在本地和隔离环境完成，不自动覆盖刚上线的 Rust 服务或生产数据库。提供完整的 Go + 前端切换配置及运维步骤，切换时重新登录，Rust 播放协议/对象/密钥/租约保持原样。
