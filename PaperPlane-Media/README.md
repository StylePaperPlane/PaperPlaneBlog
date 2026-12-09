# PaperPlane Media

同一个 Rust crate 管理音乐目录、上传发布、分段授权和风控。博客后端由 PaperPlane-Core2 提供，Rust 通过其内部接口验证管理员身份。所有音乐 API 使用 `/v2`。协议由 Rust 类型导出为 [OpenAPI](contracts/openapi.json)，前端从该契约生成类型。

| 模块 | 对外职责 | 隐藏的工作 |
| --- | --- | --- |
| risk | 事实和时间 → RiskDecision | 阈值、处置优先级、稳定原因码 |
| playback | 会话、租约、定位、分段密钥 | 设备密钥校验、封装、异常验证 |
| media_format | PPM2 索引、加密、重加密 | fMP4 帧边界、HKDF、AAD |
| ingest | 有界上传及发布、重新生成密钥 | ZIP 校验、FFprobe/FFmpeg、原子发布 |
| persistence | 事务及授权状态 | 行锁、预算去重、撤销、风险审计 |
| http | 请求和响应 | 可信代理、Cookie、参数和错误转换 |
| catalog / storage / crypto / auth | 目录、内容寻址、密钥保护、管理员鉴权 | 批量查询、文件范围读取、Core 接口 |

业务模块不产生 HTTP 响应，也不读取代理头。上传队列最多容纳 3 个任务，实际同时处理 1 个；处理命令最长 90 秒、输出有大小限制。音频索引和加密按范围读取，播放器保留有限分段与约 12 秒预取，不将明文放入 CacheStorage 或 IndexedDB。

运行整个仓库检查：`node scripts/check.mjs --docker`（在仓库根目录）。本机已有受控工具链时使用 `node scripts/check.mjs`，必须显式指定隔离 `media_check` 数据库；可通过 `--scope=frontend|rust|java` 单独检查。集成测试会建临时数据库，检查入口拒绝生产地址。

已有完整检查镜像及依赖缓存时，`node scripts/check.mjs --docker --offline` 复用检查镜像，仍执行全部源码检查；浏览器系统依赖在镜像构建时安装。首次准备镜像和依赖需要网络。

更新协议：先在本目录运行 `cargo run --locked --bin export_contract > contracts/openapi.json`，再在前端运行 `npm run media:types`。检查会阻止 Rust、OpenAPI 和前端类型漂移。

生产使用 `cargo build --release --locked --bins`。release 配置显式启用 `opt-level=3`、完整 LTO、单代码生成单元，关闭调试信息和增量编译，并裁剪符号表。发布时检查实际 ELF 中不存在 `.symtab`、`.debug*` 或 `.zdebug*` 段；动态链接所需的导入导出信息保留。使用通用目标架构，避免把本地 CPU 的专有指令带入服务器。

见 [部署与切换](docs/deployment.md)、[设计决策](docs/adr/0003-segment-grants-and-revocation.md) 和 [验证记录](docs/validation.md)。
