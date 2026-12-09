# 列表分页与超过 100 条内容

2026-10-19。直接更新前后端协议，不提供旧响应解析或自动全量查询。

## 职责

- `internal/domain/page.go`：通用 Page、页数及单页最多 100 的约束；业务 Service 依赖该模型。
- `internal/postgres/notes.go`、`talks.go`：稳定排序，LIMIT/OFFSET；计数与当前页放在只读 repeatable-read 事务中，不以受限数组长度推算总数。
- `internal/httpapi/pagination.go`：校验查询参数，将领域页映射为 `data/total/page/pageSize`；搜索分页在请求体中声明。
- Go 路由/DTO → OpenAPI → 前端生成类型；调用方同步切换。
- `src/features/pagination/usePagedFeed.ts`：加载更多、同步防重复点击、筛选取消旧请求、迟到响应忽略、失败原页重试。
- `LoadMore.tsx`：复用主页按钮尺寸、圆角、颜色和悬停样式；加载与重试有明确状态。

## 页面行为

主页/分类每页 6 条、归档 20 条、说说 10 条，沿用原页面列表样式并共享 More。分类及全站文章数量读取服务端真实计数。后台文章与说说每页 8 条，保留筛选/搜索条件；删除最后一页的唯一记录后退至有效页。修复后台删除参数由表格字符串转为数字 ID，避免严格请求校验拒绝删除。

公开分页页面的现有外层容器使用 `data-feed-viewport`，由分页样式关闭该区域的浏览器滚动锚定。追加页只延长下方内容，保留点击时的视口位置；不滚动到移动后的 More，不拦截滚轮或键盘，也不在异步响应后强制恢复旧坐标。分页数据 Hook 仍只负责请求和状态，不依赖 DOM。

最新文章、推荐/收藏和置顶轮播保持有意的少量预览；完整文章及说说列表可继续翻页，不再从前 100 条中二次筛选假装完整结果。

## 验证

前端类型生成一致性、TypeScript、Lint、87 单测与构建通过。Playwright Chromium/Firefox/WebKit 共 24 流程通过，其中新增 105 条以上内容的主页、分类、归档、说说、后台分页、错误重试与末页删除流程；测试拦截非本地网络。Go 临时 core2_check 验证总数、页间无重复、公开/管理过滤、越界空页及参数拒绝。证据在忽略目录 pagination-final-validation.log 与 checkpoint-go-final.log；不涉及生产写入。

分页使用 offset，同一次请求的计数与数据一致；多次翻页之间若有人发布或删除内容，不提供跨请求快照隔离或游标语义。
