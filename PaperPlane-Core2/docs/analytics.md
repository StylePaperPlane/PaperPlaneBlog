# 访问与播放统计

- 管理端使用 `GET /api/v2/admin/analytics`。概览按北京时间汇总今天及之前六个自然日。
- 公开文章详情请求成功时，累计站点访问和文章访问各一次。其他公开页面由前端每次进入时上报一次站点访问。统计单位是访问次数。
- 音频进入 `playing` 状态后，上报当前播放租约。服务端用现有媒体表验证有效租约，并用租约哈希去重。累计、每日计数和去重记录在同一个 PostgreSQL 事务提交。
- PostgreSQL 业务库使用独立的 `blog_analytics` schema。部署前执行 `migrations/0001_analytics.sql`，应用启动只检查其中表是否可访问。备份 PostgreSQL 时包含该 schema。
- `CORE_ANALYTICS_MEDIA_DATABASE_URL` 使用只读角色，授予 `media` schema 的 USAGE 和 `tracks`、`playback_leases`、`playback_sessions` 的 SELECT。Go 无需媒体数据写权限。
- 现有业务记录保留。历史访问和播放明细没有来源时从零累计。
