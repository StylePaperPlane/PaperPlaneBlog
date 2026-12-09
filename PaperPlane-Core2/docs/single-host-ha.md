# 单机多容器与存储核对

2026-10-19 更新。业务 PostgreSQL 表、内容、Rust 音乐服务及其资产不变。

## 结构与依赖

- `internal/redisconn/connection.go`：解析直连/哨兵连接配置，创建固定使用主节点的客户端；禁止不明确的写入重试。不包含风控判断。
- `internal/readerstate`：原子预算、挑战和许可；所有生产操作通过 recovery 的共享检查点，所有 Lua 变更同时推进提交标识。业务层仍只依赖 `reader.Store`。
- `internal/fileaudit/service.go`：依赖只读引用源、分页文件目录及独占执行接口；流式核对、宽限期、汇总结果。不依赖 HTTP、pgx 或 Redis，不删除业务记录或文件。
- `internal/postgres/fileaudit.go`：只读检查现有图片登记、文章正文/封面、说说、分类图标、友链头像、站点头像的引用；专用连接持有 PostgreSQL advisory lock，多个 Go 实例只有一个执行核对；无需新表。
- `internal/filestore/inventory.go`：本地目录与 OSS 的有界分页文件清单。服务层不理解路径、SDK 或分页实现。
- `internal/app`：组装核对服务，管理后台任务的取消、截止时间和退出顺序；只记录汇总及受限样本的哈希，不输出 URL/凭据。
- `deploy/redis-*.sh`：三 Redis（初始一主两从）、三 Sentinel（quorum=2），持久化配置保留切换后的角色；独立私网与密码、AOF always、noeviction、至少一个在线副本才接受写入。
- `scripts/core2-topology.mjs`：独立选择 1/2 实例、共享上传与检查点卷、私有 Redis/Sentinel 的唯一部署拓扑生成器；源码 Compose 和保留现网 Rust/数据库的切换工具使用同一拓扑。
- Nginx upstream：两个固定 Go 地址，轮询分流、被动故障隔离；不启用 non_idempotent；POST/PATCH 发送后不重试，PUT/DELETE 保持 Nginx 默认幂等语义。

## Redis 失败语义

Sentinel 异步复制本身不保证已确认写入不丢失。独立共享本地检查点记录最后确认的随机标识，所有 Go 使用 flock 串行提交。Redis 状态与标识一起原子修改；副本标识完整则恢复，落后则持续隔离。没有固定等待、清零或本地备用状态。流程与故障模型见 [恢复设计](recovery-checkpoint-design.md)，数量选项见 [部署模式](deployment-modes.md)。

## 文件核对

默认每 6 小时核对一次，启动时执行；单次最多 15 分钟，文件清单每页 200、最多 100,000 个文件。24 小时内的文件跳过，防止上传尚未登记或编辑未提交。对数据库引用和本机/OSS 文件执行只读核对，报告候选孤儿、登记缺失文件、扫描数量、是否完成。扫描失败不把局部结果发布成成功报告。只检查当前图片存储根/OSS 前缀，不扫描 Rust 音乐目录。候选不自动删除：正文可能经插件生成引用、临时草稿尚未保存，需要操作员复核。

## 单机限制

两个 Go 共用原上传挂载，JWT 密钥、反爬密钥、Redis 地址必须一致；业务连接池总量为实例数乘单实例上限，核对锁每实例最多另外使用 1 个短连接。三个 Redis 与三个 Sentinel 位于同一主机，只应对容器/进程故障；主机、磁盘、Docker 网络、Nginx 与 PostgreSQL 仍有单点。副本不是备份，仍保留现有私密备份恢复流程。


## 实现细节与依据

`internal/recovery` 只管理小型检查点和提交状态机，不依赖 Redis 或风控类型；readerstate 提供远端检查与原子操作，redisconn 只发现连接目标。未知写入不能自动重放；若待确认标识确实已在 Redis 出现，可完成检查点提交。文件缺失/损坏、身份错配或落后历史持续拒绝，重启不解除隔离。检查点与 Redis 一起回滚、NFS、多宿主机或磁盘永久损坏不在保证范围内。

[Redis Sentinel 一致性说明](https://redis.io/docs/latest/operate/oss_and_stack/management/sentinel/)指出异步复制可能丢失已确认写入；本实现通过额外本地持久检查点检测缺少确认历史并拒绝放行，不声称能自动重建丢失事实。

文件引用检查使用有界文件页，SQL 检查现有内容、URL 编码和 HTML 转义引用；只读摘要报告不构成删除证明。未被登记但仍在正文/头像/封面等字段使用的文件不会仅因未登记而列为候选。扫描期间新登记的文件会再检查是否存在，避免清单时间差导致误报。
