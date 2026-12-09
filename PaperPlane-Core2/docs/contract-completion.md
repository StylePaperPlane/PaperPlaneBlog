# 全部博客接口契约：实施结构

本轮在现有 Core2 上继续完善，仅在本地和隔离环境执行。业务数据库结构、既有内容、Rust 音乐对象和协议均不变。

## 文件与职责

| 位置 | 职责 |
| --- | --- |
| `internal/contracts/articles.go` | 文章读写 DTO 与通用响应 |
| `internal/contracts/resources.go` | 分类、标签、动态、友链、设置、图片、登录及阅读验证的独立读写 DTO |
| `internal/contracts/operations.go` | 所有 `/api/v2` 路由、权限、请求/响应类型、参数和内容类型的唯一声明 |
| `internal/contracts/openapi.go` | 从上述声明生成完整 `contracts/openapi.json`；不保留文章专用契约别名 |
| `internal/httpapi/resource_mapping.go` | 明确的业务模型与网络 DTO 转换；空列表输出数组；业务模块移除 JSON 标签 |
| `internal/httpapi/router.go` | 从契约路由表装配处理器和权限，启动时验证声明与实现一一对应 |
| `internal/talks/service.go` | 接收可写命令，由服务端管理创建/修改时间 |
| 前端 `features/blog-api/` | 由完整契约生成类型及 `routes.ts`；`request.ts` 按操作名推导路径/查询/正文/响应并复用 Axios；展示类型引用生成结果 |
| 前后端测试 | 只读字段拒绝、权限/路由覆盖、序列化与时间、契约漂移、真实隔离 PostgreSQL 业务流程 |

依赖方向：HTTP → contracts / 业务模块；PostgreSQL → 业务模块；app 负责组装。contracts 不依赖业务模块或数据库，业务模块不依赖 HTTP 或 contracts。前端 UI 可有展示模型，但不得另抄一份网络协议。

## 切换与约束

前后端一起切换。分类写入不再接收计数或主键；动态写入不再接收主键或审计时间；友链写入不接收主键；标签级别由路径决定，不接受正文 level。受既有数据库约束，二级标签创建仍显式提供 tagKey 和 fatherTag；一级标签主键由数据库生成。设置读取不再交付空的 userPassword 字段，更新时密码留空保持原密码。

OpenAPI 覆盖全部 `/api/v2`，包括 multipart 图片上传和二进制下载；内部鉴权/指标、健康检查和公开上传文件由运维文档记录，不冒充 JSON 业务接口。无旧字段读取、旧接口别名或自动降级。

后续已完成共享反爬状态，见 [共享状态设计](shared-reader-state.md)。这项完成不代表 Redis 自动容灾、文件共享和代理动态扩容已经部署。
