# 部署、离线迁移与切换

后续 Go 博客后端替换请遵循 [Core2 切换说明](../../PaperPlane-Core2/docs/cutover.md)。Rust/PPM2 已上线，不能在 Go 切换时重新执行下述音乐迁移；使用配置准备工具保留正在运行的 Rust image、对象路径、环境和数据库服务。仓库生产样例现已面向 Go，Go 占专用网络 `.4`，Nginx 和 Rust 仍为 `.2` / `.3`。

本轮只在本地和隔离环境演练。生产仍需目标服务器参数、两个真实 Turnstile widget、TLS 证书和 Cloudflare 缓存清理凭据。部署前提交并构建同一源代码版本，以 COMMIT_SHA 标记三个镜像；当前工作区修改本身不是可发布的提交标识。

## 配置和信任链

生产链路为 Cloudflare → Nginx → Rust。运行 node scripts/update-cloudflare-ranges.mjs 获取官方 IPv4/IPv6 网段，审查差异并执行 nginx -t。Nginx 拒绝非 Cloudflare 的 TLS 对端，覆盖 X-Media-Client-IP；Rust 只接受专用代理网络 172.30.98.2 这个 Nginx 对端。上游固定 172.30.98.3，避免双网络 DNS 选择到另一个对端。媒体端口没有宿主机映射；预检拒绝代理网段冲突。

MEDIA_ENV=production 必须提供不同的随机 32 字节 MEDIA_MASTER_KEY、MEDIA_SESSION_HMAC_KEY，显式 MEDIA_TRUSTED_PROXY_PEERS，真实 MEDIA_TURNSTILE_SECRET 与 MEDIA_TURNSTILE_HOSTNAME。前端构建必须提供真实 VITE_MEDIA_TURNSTILE_SITE_KEY 和 VITE_LOGIN_TURNSTILE_SITE_KEY；生产拒绝 Cloudflare 测试 key。环境文件只在私密部署目录保存，不进入源码、镜像上下文或日志。开发模式只使用连接 IP，忽略所有代理头；没有配置验证服务时，异常验证返回可重试错误。

数据库迁移凭据与运行凭据分开，迁移后以数据库所有者执行 deploy/roles.sql 并设置运行角色密码。Compose 中的角色、库名和对象目录应与目标服务器实际配置匹配。根目录 Compose 适用于源码部署，deploy/docker-compose.production.yml 适用于服务器部署布局。

Turnstile 的音乐 widget action 固定 media_playback，cData 是服务端挑战 UUID。服务端检查 success、hostname、action、cdata、会话与设备，挑战 5 分钟过期且单次消费。参见 [Cloudflare 验证文档](https://developers.cloudflare.com/turnstile/get-started/server-side-validation/) 和 [Nginx realip 文档](https://nginx.org/en/docs/http/ngx_http_realip_module.html)。

## 停播窗口前完成

1. 完整备份数据库、对象、所有密钥和版本、Compose、环境文件、Nginx、证书及当前镜像。将校验和和恢复命令一并保存在私密备份。原始服务器备份保留，不在演练中覆盖。
2. 在隔离 PostgreSQL 恢复完整服务器数据库与全部 21 首对象。源库设为只读，目标库独立；转换只写目标。冻结音乐管理变更，或在停播前比较源目录及歌单的元数据指纹；源变化时重新准备，不能覆盖新增音乐。
3. 使用私密离线迁移包运行 --dry-run，再 --apply；中断后重复 --apply 复核并恢复，只有明确重建隔离目标时使用 --rebuild。包包含旧读取器及对应新格式源码快照，主项目不包含旧读取器。新资产使用独立目标主密钥，禁止误用旧主密钥部署。
4. 确认报告 expectedTracks=convertedTracks、failedTracks=0、verified=true；编码帧哈希一致，按 primingSamples/sampleCount 截取后的 PCM 哈希一致。运行 node scripts/verify-ppm2-assets.mjs --objects=<staged-root> --migration-report=<private-report>，再次核对所有公开对象的内容地址、长度和时间边界。
5. 预先生成仅替换 media schema 与媒体 SQLx 迁移记录的事务脚本，保留音乐 ID、标题、歌手、排序、上下架状态、时间及歌单顺序；不要恢复整个旧数据库覆盖博客新内容。预先复制新资产到不公开的目录，校验权限和目标主密钥。切换包不包含旧会话。
6. 构建三个镜像、通过 node scripts/check.mjs --docker、三浏览器矩阵、nginx -t 和隔离恢复演练。执行 node scripts/deploy-preflight.mjs --migration-report=<private-report> --compose=<target-compose>；该命令不输出展开后的凭据。
7. Cloudflare 对 /v2/* 绕过缓存，对内容寻址的 /assets/* 缓存密文和 manifest。确认没有旧接口的缓存规则；将所有旧 .ppm 地址保存为私密 JSON 数组，运行 node scripts/purge-legacy-media.mjs --inventory=<file> 预演。

## 最长 5 分钟的音乐停播窗口

1. 只关闭音乐 /v2 授权及旧 /v1 入口并停掉媒体服务，博客 /api 和静态页面继续服务。开始计时；保留最新音乐 schema、密钥、对象目录和镜像引用的私密快照。
2. 再次核对冻结后的目录/歌单指纹，以 ON_ERROR_STOP 和单事务执行已验证脚本，更新运行角色授权。数据库事务失败立即回滚并保持音乐关闭；此时不运行转换。
3. 原子切换新对象目录、目标主密钥、媒体及前端镜像。将旧资产移出 Nginx alias 的公开根目录；旧会话不导入，新服务只运行 /v2。预先验证过的权限配置随切换包一起应用。
4. 执行 node scripts/purge-legacy-media.mjs --inventory=<private-old-urls> --apply --report=<private-purge-report>，凭据仅通过 CLOUDFLARE_API_TOKEN 和 CLOUDFLARE_ZONE_ID 提供。检查目录、MP3/FLAC 开播、拖动、授权 no-store、下架及撤销，再恢复音乐入口。原地址应为 410；不得让 Nginx 继续提供旧文件。
5. 任何检查失败或接近 300 秒就保持音乐暂停，恢复已经验证的新协议配置或数据快照继续排查。不能重新开放旧整曲取钥接口。博客保持在线。

隔离演练的数据库替换耗时单独记录，不把它当作生产部署总耗时；镜像重启、TLS、网络和 CDN 清理必须在真实环境再次计时。私密离线包和回滚资料保留，旧读取工具不回到主项目。

## 日常处置

音乐管理页的“播放风控”显示最近 200 条处置、受限设备和会话；可解除设备限制、封禁或撤销会话。解除限制不补充音频预算。下架和重新启用递增授权版本；疑似密钥泄露使用“重新生成密钥”，生成新根密钥、资产版本及密文并撤销旧租约。

风险事件每小时清理 7 天前的记录，日志不包含原始 IP、原始指纹、Cookie、验证 token 或密钥。令牌桶、已授权分段去重和设备限制跨会话保留；不能为解决异常采集而清空设备表。旧密文即使仍在 CDN，也只能用已保存的旧密钥解密，禁止声称能远程抹除已获取的音频。

## 压测

在隔离实例运行 node scripts/load-media.mjs http://localhost:4173 --sessions=100 --out=<report>，观察同 IP 新设备挑战分布。全授权链路测试额外使用 --admit-fixtures 和 CHECK_ADMIN_TOKEN，由隔离 Core 适配器显式解除测试设备限制；这个模式不模拟真实 Turnstile 成功。可用 --server-container=<isolated-container> 同步采样 Docker 内存，或在报告旁记录进程 RSS。记录硬件、镜像、调试/发布构建、延迟和拒绝原因后再调整阈值。
