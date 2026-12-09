# 可配置部署模式

Go 实例数量与 Redis 拓扑独立选择；默认 2 Go + Sentinel。没有外部 Redis 模式、粘性会话或自动降级。

| 参数 | 可选值 | 结果 |
| --- | --- | --- |
| `--instances` | `1`、`2` | 一个 Go 或两个 Go + Nginx 轮询；数据库连接总预算 10 |
| `--redis-mode` | `standalone`、`sentinel` | 1 Redis + 0 Sentinel，或 3 Redis + 3 Sentinel |

## 生成部署配置

先将现有 Compose 保存为未展开凭据的 JSON，准备同一提交 SHA 的 Go/前端镜像和新 Nginx 配置，再生成新的私密文件。例如：

```sh
node scripts/prepare-core2-cutover.mjs \
  --compose=/private/current.json --out=/private/next.json \
  --core-image=paperplane_core2:<40位提交SHA> \
  --frontend-image=paperplane_blog:<同一SHA> \
  --nginx-config=/opt/paperplane/releases/<SHA>/nginx.conf \
  --upstream-config=/opt/paperplane/releases/<SHA>/go-upstream.conf \
  --reader-scripts-dir=/opt/paperplane/releases/<SHA>/reader \
  --instances=1 --redis-mode=standalone
```

分别使用 1/standalone、2/standalone、1/sentinel、2/sentinel 即得到四种组合。脚本写出新的 Compose 和匹配的 upstream 文件，拒绝覆盖；不执行部署。它精确保留 PostgreSQL/Rust 服务定义及原对象/上传挂载。`node scripts/preflight-core2.mjs --compose=<新文件> --project=<现有项目名>` 检查私网冲突、共享卷及进程数量。

`CORE_CRAWL_REDIS_MODE`、无凭据的 `CORE_CRAWL_REDIS_URL` 由拓扑生成器自动配对；只需提供一个原始 `READER_REDIS_PASSWORD`，程序内部编码一次。不要再提供带用户名/密码的连接 URL。Nginx 使用只读生成 upstream，源码默认值由 `node scripts/render-core2-topology.mjs` 校验。

## 状态与切换约束

所有 Go 共享相同密钥、规则、上传目录、Redis，以及独立本地卷 `reader_checkpoint`，其路径固定为 `/data/reader-checkpoint/state.json`。镜像预置 UID 10001 的私有可写目录；检查点不保存访客记录。恢复使用 [共享检查点设计](recovery-checkpoint-design.md)，不再按进程身份等待固定风险窗口。生产只支持 Linux 单机本地文件系统。

Go 1↔2 保留同一个 Compose 项目及上述卷即可调整。Redis standalone↔sentinel 是状态迁移：必须保留当前完整状态及同一检查点、迁移 AOF/角色配置并验证复制后再切换，不能单改环境变量、删除旧卷或新建空 Redis。现有 `topology-mode` 不一致会拒绝启动。缩小拓扑只减少服务定义，生成器保留原卷声明，不执行卷删除。

首次部署在 Redis 与检查点均为空时显式 `reader-state --init`；常规发布不初始化。此前仅用于隔离验证的计时恢复格式不提供兼容读取，已有非空旧格式环境需另行离线迁移；生产 Go 尚未部署。

## 验证入口

`node scripts/check-core2-matrix.mjs` 依次创建四组临时拓扑：验证实际 release 容器、Nginx、共享限流、上传及 Redis 原卷重启；双 Go + standalone 另在同一项目实际切换 2→1→2，确认状态卷沿用；2 Go + Sentinel 验证完整副本自动恢复和真实落后副本提升后持续隔离。所有测试仅使用独立 core2_check 和临时卷，不接受生产地址。固定私网使两组此类演练不能并行运行。
