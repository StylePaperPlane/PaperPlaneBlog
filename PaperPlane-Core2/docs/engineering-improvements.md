# Go 工程化完善：实施结构与验证

本轮承接现有 Core2，不重复搭建、不覆盖既有 Rust/反爬改造。业务数据库、上传对象与音乐协议保持既有所有权；本轮只在本地及隔离环境验证。

## 目录与职责

| 位置 | 职责与依赖 |
| --- | --- |
| `internal/notes/model.go` | 文章摘要、详情、创建命令、修改命令、查询事实；不定义 JSON 协议 |
| `internal/notes/service.go` | 业务校验、公开可见性、服务端时间；只依赖本模块 Repository |
| `internal/postgres/notes.go` | 独立摘要 SQL 投影与详情 SQL、事务和行映射；列表不读取正文 |
| `internal/contracts/articles.go` | 文章 HTTP 请求/响应及错误协议；与业务实体分离 |
| `internal/contracts/openapi.go` | 由 Go 类型和统一路由声明生成完整博客 OpenAPI，拒绝无法表达的类型；不维护重复 JSON 模型 |
| `cmd/export-contract/main.go` | 导出已提交的 `contracts/openapi.json`，供前端生成类型与 CI 校验 |
| `internal/httpapi/notes.go`、`note_mapping.go` | 严格解码协议、映射业务命令及显式响应，不能直接输出业务实体 |
| `internal/observe/` | 有界请求指标、依赖诊断分类和安全堆栈；不记录请求头、正文、查询、原始错误消息 |
| `internal/httpapi/observability.go` | 请求 ID、响应状态/字节追踪、故障恢复、内部指标鉴权与输出 |
| 前端 `features/blog-api/` | 生成的博客契约、路由和明确的展示模型转换，不再重复手写网络模型 |
| 模块内 `*_test.go` | 文章可见性/校验/时间，图片登记补偿和重复清理，诊断隐私及并发指标测试 |

依赖方向：HTTP → contracts / notes / observe；PostgreSQL → notes；app 组装所有 Adapter。contracts 不依赖数据库，notes 不依赖 HTTP 或 contracts。observe 不读取 HTTP 凭据，HTTP 只传入受控的路由模板和方法。

## 明确的切换

所有文章列表（含管理列表）返回摘要；只有单篇详情返回正文。创建请求不接受 noteKey、createTime、updateTime 或分类展示名；修改请求不接受 updateTime，服务器管理创建/修改时间。客户端可指定 publishTime，采用 `YYYY-MM-DD HH:mm:ss`。前端使用新契约并同步去掉旧字段；无旧协议别名、自动降级或旧字段忽略分支。

后续已完成全部 `/api/v2` 的契约，详见 [完整契约实施说明](contract-completion.md)。CI 对 Go 导出文件、生成的 TypeScript 和路由表做差异校验。

## 故障诊断与运行约束

X-Request-ID 由服务器随机生成，不信任来访者提供的关联 ID。日志记录请求 ID、已匹配的路由模板、状态、耗时、字节、错误分类、允许的 SQLSTATE 与仅含函数/源码位置的堆栈；不写入原始 URL、IP、Cookie、Authorization、token、SQL 参数、panic 内容或原始错误消息。

内部指标使用现有内部服务 token 鉴权，并继续被公网 Nginx 的 `/api/internal/` 禁止。提供请求计数/延迟直方图/正在处理数、风控拒绝计数及数据库池指标；标签有界，不使用用户输入、动态 ID 或原始路径。健康检查明确检查数据库与反爬状态可读性，清理故障可观测。

共享状态已按后续明确要求改为独立 Redis 原子存储，bbolt 已移除；见 [共享状态设计](shared-reader-state.md)。

图片登记失败后的存储补偿脱离已取消的原请求，并有独立 10 秒上限；失败保留错误因果链供分类诊断，不将原始异常发送给访客。数据库与文件存储仍不声称原子提交。

## 验证

格式/vet/race、全新隔离 PostgreSQL 及既有备份副本、协议生成一致性、前端类型/Lint/测试/构建、release 容器、Nginx 指标入口不可公网访问。所有写入测试仅允许 core2_check；源码不增加 DDL、种子或业务数据修复。

协议参考：[OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.1.html)、[Prometheus 指标设计](https://prometheus.io/docs/practices/instrumentation/)、[文本指标格式](https://prometheus.io/docs/instrumenting/exposition_formats/)。
