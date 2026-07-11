# 小红书发布包与系统定时发布：主线程合并依据

## 1. 文档状态

| 项目 | 值 |
| --- | --- |
| 源 worktree | `/home/ruifa/Project/Geopress-xhs` |
| 源分支 | `xhs_workflow_iteration` |
| 基线提交 | `54674f18b1d2efe2798c13b62508c93f5f4cdc20` |
| 基线说明 | `feat: add durable publish workflow visibility` |
| 文档日期 | 2026-07-10 |
| 当前状态 | 功能已提交并合入主线程 |
| 合并目标 | 主线程的内容发布、计划发布和小红书浏览器发布链路 |

本 worktree 将“小红书内容预览、用户确认、任务快照、立即发布、系统定时发布、浏览器执行、结果回流”收敛为一个完整契约。该改动横跨数据库、后端 API、调度 worker、平台适配器、浏览器脚本和前端 Dialog，不能只挑选前端或脚本文件合并。

## 2. 合并结论

建议整体合并，但主线程必须先确认第 12 节列出的兼容性边界。最重要的两个变化如下：

1. `POST /api/publish/prepare` 从“准备并创建任务”改为纯预览，不再产生 job、schedule 或 content 状态副作用。
2. 所有自动执行都必须读取已确认的发布包快照。旧的无快照 queued job 会安全降级为 `manual_pending`，不会继续自动发布。

后端与前端应作为同一版本发布。仅部署一侧会导致旧客户端仍期待 prepare 返回 job，或新客户端调用不存在的 `POST /api/publish-jobs`。

## 3. 产品决策

| 决策 | 当前实现 |
| --- | --- |
| 发布包是否为独立业务实体 | 否。发布包是 `publish_jobs` 拥有的不可变值对象，不新增独立表 |
| Dialog 取消 | 仅销毁前端临时状态，不落 job，不改 content 状态 |
| Dialog 确认 | 创建 job，并冻结完整 `PreparedPost` 和平台选项 |
| 立即发布 | 确认 job 后创建 run，通过 SSE 展示执行节点 |
| 定时发布 | Geopress 保存一次性 schedule 和 job 快照，到点执行平台立即发布 |
| 小红书原生定时发布 | 不使用 |
| 小红书原创声明 | 不使用，不自动同意原创协议 |
| 内容类型声明 | 用户显式选择；无法应用时停止最终提交并转人工 |
| 模板选择 | 用户选择宽泛主题，运行时按已观察模板名确定性匹配，不在发布路径调用 LLM |
| 平台变化 | 视觉项可保留平台默认；语义和权限项无法确认时转 `manual_required` |

第一版不包含合集、关联笔记、活动话题、地点、群聊、路线和文件组件。

## 4. 目标流程

```mermaid
sequenceDiagram
    participant U as 用户
    participant D as 发布 Dialog
    participant API as Workspace API
    participant DB as PostgreSQL
    participant W as 定时 Worker
    participant X as 小红书浏览器适配器

    U->>D: 选择内容和账号
    D->>API: POST /publish/prepare
    API-->>D: PreparedPost 纯预览
    U->>D: 编辑文案与平台选项
    alt 取消
        U->>D: 关闭 Dialog
        D-->>U: 丢弃临时发布包
    else 立即发布
        D->>API: POST /publish-jobs
        API->>DB: 冻结快照、版本、摘要
        D->>API: POST /publish-jobs/:id/runs
        API->>X: 只读取 job 快照执行
        X-->>D: SSE 节点与结果
    else 系统计划发布
        D->>API: POST /publish-jobs + scheduledAt
        API->>DB: 原子写入 once schedule、queued job、content 状态
        W->>DB: 到点事务领取并创建 run
        W->>X: 只读取 job 快照执行
    end
```

## 5. 发布包模型与不变量

`publisher.PreparedPost` 新增 `platformPayload json.RawMessage`，用于承载平台专属且需要冻结的选项。`model.PublishJob` 新增：

| 字段 | 类型 | 用途 |
| --- | --- | --- |
| `packageSnapshot` | JSONB / `map[string]any` | 用户确认时的完整 `PreparedPost` |
| `packageVersion` | INT | 当前版本为 `1`，用于后续演进和兼容判断 |
| `packageDigest` | TEXT | 规范化 JSON 的 SHA-256 摘要 |

核心不变量：

- 预览阶段不得持久化发布资源。
- 确认阶段必须校验标题、正文、平台类型、发布格式和小红书平台载荷。
- `scheduledAt` 显式传入时必须晚于当前时间，否则返回 `400`，不得静默改成立即发布。
- run 请求中的 `preparedPost` 不得覆盖 job 快照；旧客户端即使继续发送该字段也会被忽略。
- 执行前必须校验快照版本、摘要、正文和平台一致性。
- 快照缺失、版本不支持、摘要不一致或平台不一致时，job 必须降级为 `manual_pending` 并记录 `packageFallback`。
- 成功执行、人工接管和失败都必须形成终态，不允许 run 长期停在 `running`。

## 6. API 契约变化

### 6.1 `POST /api/publish/prepare`

当前响应只包含：

```json
{
  "preparedPost": {}
}
```

该接口不再返回已创建的 job，也不处理 `runNow`。旧客户端如果依赖 prepare 直接创建或执行任务，必须与本次前端一起升级。

### 6.2 `POST /api/publish-jobs`

新增确认接口：

```json
{
  "contentId": "cnt_2001",
  "mediaAccountId": "acc_xhs_personal",
  "preparedPost": {},
  "scheduledAt": "2026-07-10T12:00:00Z"
}
```

`scheduledAt` 可省略。省略时创建 `manual_pending` job，等待立即 run；未来时间会在同一事务创建 once schedule 和 queued job，并更新 content 状态。

### 6.3 执行接口

`POST /api/publish-jobs/:jobId/run` 和 `POST /api/publish-jobs/:jobId/runs` 只读取冻结快照。queued job 归定时 worker 所有，人工提前调用执行接口返回 `409`。

## 7. 小红书平台载荷

小红书长文载荷为 `LongArticlePlatformPayload`：

| 字段 | 可选值或限制 |
| --- | --- |
| `noteTitle` | 必填，最多 20 个 Unicode 字符 |
| `caption` | 与追加话题后的总长度不超过 1000 个 Unicode 字符 |
| `topics` | 去重、去 `#`、移除空白，最多 5 个 |
| `templateIntent` | `auto`, `minimal`, `literary`, `structured`, `notebook`, `visual` |
| `cover.showAuthor` | Boolean；开启时作者名必填且最多 20 字 |
| `cover.showReadingInfo` | Boolean；正文达到 1500 字后才可启用 |
| `contentDeclaration.type` | `none`, `fictional_entertainment`, `ai_generated`, `marketing`, `content_source` |
| `contentDeclaration.source` | `content_source` 时为 `self_created` 或 `reposted` |
| `visibility` | `public`, `private`, `mutual` |
| `allowRemix` | Boolean |
| `allowCopy` | Boolean |

AI 来源内容默认建议 `ai_generated`；普通手工内容默认 `none`。默认不显示封面作者和阅读信息，可见范围为 public，合拍与正文复制默认开启。

### 7.1 模板意图映射

运行时读取 DOM 中的精确模板标题并按顺序匹配：

| 意图 | 候选模板 |
| --- | --- |
| `auto` | 保留平台当前推荐模板 |
| `minimal` | 黑白极简、简约基础、素雅底纹、清晰明朗 |
| `literary` | 文艺清新、黄昏手稿、平实叙事、札记集尘 |
| `structured` | 逻辑结构、理性现代、交叉拓扑、优雅几何、清晰明朗 |
| `notebook` | 灵感备忘、手帐书写、札记集尘、涂鸦马克 |
| `visual` | 大图纯享、杂志先锋、拼接色块、线条复古、轻感明快 |

不使用正则猜测模板名称，也不在最终发布路径调用 LLM。平台新增模板时可以更新候选目录；平台删除或改名时使用第 8 节的降级策略。

## 8. 浏览器节点与降级矩阵

| 节点 | 失败策略 | 原因 |
| --- | --- | --- |
| 加载 profile、登录态、打开编辑器 | `failed` | 无法继续形成可信发布 |
| 填写长文标题和正文 | `failed` | 核心内容不可缺失 |
| 选择模板 | `skipped`，保留平台当前模板 | 视觉差异不应阻塞发布 |
| 封面入口不可用且用户未开启增强项 | `skipped` | 平台默认封面可接受 |
| 用户开启作者或阅读信息但无法应用 | `manual_required` | 不允许静默偏离确认快照 |
| 最终笔记标题或描述输入失败 | `failed` | 核心内容不可缺失 |
| 内容类型声明无法应用 | `manual_required` | 合规语义必须与用户确认一致 |
| public 可见性无法稳定确认 | `skipped`，保留平台默认 | 当前平台默认即 public |
| private 或 mutual 无法应用 | `manual_required` | 隐私范围不得静默放宽 |
| 合拍或复制权限无法完整应用 | `manual_required` | 用户权限选择必须被执行 |
| 找不到可信最终发布按钮 | `failed` | 已移除坐标点击兜底，避免误操作 |
| 平台阻断或提交结果不明确 | `manual_required` | 停止自动判断，交由人工核对 |

脚本不会点击原创声明，也不会设置小红书原生定时发布。

## 9. 系统定时 worker

worker 仅在真实数据库环境启动，默认每 5 秒轮询，每轮最多领取 8 个任务。

领取逻辑使用：

- `FOR UPDATE SKIP LOCKED` 避免多实例重复领取同一 job。
- PostgreSQL transaction advisory lock 按 `mediaAccountId` 串行化同一浏览器 profile。
- 同一事务更新 job 为 running、创建 `publish_job_runs`、关闭 once schedule。
- 启动清扫和周期清扫会把无有效快照的 queued job 降级为 `manual_pending`，并关闭关联 schedule。
- 浏览器执行仍使用已有的 8 分钟 run 上下文与适配器超时，错误和 panic 会落为明确失败终态。

## 10. 前端交互

`PublishPrepareDialog` 现在是从内容到发布的一步式 Composer：

- 第一次点击只生成无副作用预览。
- 左侧编辑长文、最终笔记信息、模板意图、封面、声明、可见性、权限和发布时间。
- 右侧展示与任务快照一致的小红书预览、选项快照和校验结果。
- 桌面端右侧预览吸顶并独立滚动；移动端改为单列，无横向溢出。
- 点击取消时清理所有未提交状态。
- 点击立即发布时先确认 job，再创建 run 并订阅 SSE。
- 点击系统计划发布时只保存一次性计划和快照，不调用平台原生定时。
- job 已确认后字段锁定；执行失败可基于同一快照重试。
- `manual_required` 在通用 workflow model 和 drawer 中有独立状态、图标和“需接管”文案。

## 11. 文件清单

当前工作区包含 16 个已跟踪修改文件、5 个新增代码/迁移文件，以及本合并依据文档。

| 层 | 文件 | 作用 |
| --- | --- | --- |
| Domain | `backend/internal/model/models.go` | PublishJob 快照、版本、摘要字段 |
| Publisher contract | `backend/internal/integration/publisher/types.go` | PreparedPost 增加 platformPayload |
| Migration | `backend/migrations/0033_publish_job_packages.sql` | 新字段、约束、索引和旧任务降级；主线程集成时避开已有 `0028` 编号 |
| Database | `backend/internal/database/publish_jobs.go` | 摘要、降级、到期任务事务领取 |
| Database tests | `backend/internal/database/publish_jobs_test.go` | 摘要和真实 PostgreSQL 领取测试 |
| Database | `backend/internal/database/snapshot.go` | 快照扫描、保存和原子事务入口 |
| Database | `backend/internal/database/campaigns.go` | Campaign report job 扫描兼容新列 |
| Database | `backend/internal/database/media_matrix.go` | Matrix job 扫描兼容新列 |
| HTTP/application | `backend/internal/http/handler/workspace.go` | 纯预览、确认、run、worker、降级编排 |
| HTTP tests | `backend/internal/http/handler/workspace_test.go` | 预览无副作用、快照、校验、run 事件测试 |
| XHS payload | `backend/internal/integration/xiaohongshu/long_article_payload.go` | typed 平台载荷、默认值和校验 |
| XHS payload tests | `backend/internal/integration/xiaohongshu/long_article_payload_test.go` | 枚举、长度、默认值、规范化测试 |
| XHS adapter | `backend/internal/integration/xiaohongshu/browser_publisher.go` | 将规范载荷传给 Node worker |
| XHS adapter tests | `backend/internal/integration/xiaohongshu/browser_publisher_test.go` | 参数透传和浏览器结果测试 |
| XHS mock adapter | `backend/internal/integration/xiaohongshu/publisher.go` | Mock 路径同步生成默认载荷 |
| Browser worker | `scripts/xiaohongshu-browser-publish.mjs` | DOM 设置、节点事件和降级策略 |
| Frontend types | `frontend/src/types.ts` | 小红书载荷、job 快照和 API 类型 |
| Frontend API | `frontend/src/api.ts` | 新增 createPublishJob |
| Frontend workflow | `frontend/src/components/workflowModel.ts` | manual_required 通用状态 |
| Frontend workflow | `frontend/src/components/WorkflowDrawer.tsx` | 需接管图标和展示 |
| Frontend Dialog | `frontend/src/features/workspace/dialogs.tsx` | 一步式发布 Composer 和预览 |
| Merge document | `work/xhs-publish-package-integration.md` | 主线程合并依据 |

## 12. 主线程必须确认的兼容性边界

### 12.1 旧 queued job 会被改变状态

迁移 `0028` 会把缺少快照的既有 queued job 改为 `manual_pending`，并关闭关联 schedule。这是有意的数据安全动作，不是纯结构迁移。上线前应统计受影响任务并告知运营侧。

建议上线前执行只读统计：

```sql
SELECT
  count(*) AS affected_jobs,
  count(schedule_id) AS affected_scheduled_jobs
FROM publish_jobs
WHERE status = 'queued';
```

迁移前的 queued job 都没有新快照字段，因此都会受影响。迁移后可以通过 `attribution_metadata->>'packageFallback'` 复核实际降级数量。

### 12.2 旧计划和 Campaign 路径尚未生成确认快照

现有 `POST /api/publish-schedules`、Campaign publish link 和 Campaign publish-plan confirmation 仍沿用旧的 schedule/job 创建方式，不拥有用户确认的小红书平台选项。它们产生的 queued job 会被 worker 安全降级为人工任务。

主线程需要在合并时二选一：

| 选择 | 结果 |
| --- | --- |
| 接受当前边界 | 只有新的一步式发布 Dialog 支持系统自动定时；旧计划和 Campaign 先转人工确认 |
| 阻塞合并并补齐 | 为 Campaign/旧计划增加发布包确认步骤或默认策略，再允许创建 queued job |

不建议在 Campaign 中静默补默认平台载荷，因为内容声明、可见范围和权限属于用户需要确认的语义选项。

### 12.3 API 需要同版本部署

旧前端依赖 prepare 返回 job；新前端依赖 `POST /publish-jobs`。后端、前端和迁移应作为同一发布单元，不建议滚动混跑长时间不同版本。

### 12.4 浏览器 DOM 仍是外部易变边界

本实现基于 2026-07-10 实际观察到的小红书创作平台 DOM 和文案。模板与封面失败有可控降级，声明、非公开可见性和权限失败会转人工，但平台大改仍需要更新脚本和回归截图。

### 12.5 未执行真实最终发布

验证过程中没有点击真实小红书最终发布按钮。登录 profile、最终发布结果和外部内容 ID 回流仍需要在 staging 或专用测试账号完成一次人工监督的端到端验收。

## 13. 验证证据

以下验证已在本 worktree 执行通过：

```text
(cd backend && go test ./...)
(cd backend && go vet ./...)
(cd backend && DATABASE_URL='<isolated-postgres-url>' go test ./internal/database -count=1)
(cd frontend && npm run lint)
(cd frontend && npm run build)
node --check scripts/xiaohongshu-browser-publish.mjs
git diff --check
```

补充验证：

- 在全量迁移后的隔离 PostgreSQL 数据库运行了真实事务领取测试。
- 真实数据库测试发现并修复了 `jsonb_build_object` 参数类型不明确问题。
- API 预览前后 personal workspace 的 publish job 数量保持为 0。
- 定时确认返回 queued job、once schedule、`packageVersion=1` 和 64 位 SHA-256 摘要。
- 前端在 1440x1000 和 390x844 视口完成 Playwright 视觉检查，页面水平溢出为 0。
- 桌面端滚动到发布设置时，右侧预览保持吸顶可见并可独立滚动。
- 隔离环境复制真实 AI 配置后，真实生成记录确认 `provider=openai`、`model=gpt-5.5`；该环境操作不属于 Git 改动。
- Vite 构建仍有既存的单 chunk 超过 500 kB 警告，本次未引入代码分包改造。

重点新增或更新测试：

- `TestPublishPackageDigestIsCanonicalAndDetectsFallbacks`
- `TestClaimDuePublishJobRunFreezesPreparedPostAndDegradesLegacyRows`
- `TestScheduledPublishJobFreezesPackageAndCreatesOnceSchedule`
- `TestLegacyPublishJobWithoutPackageDowngradesToManual`
- `TestCreatePublishJobValidatesWorkspaceAccountAndPlatform`
- `TestPublishJobRunStreamsBrowserEvents`
- `TestDefaultLongArticlePlatformPayload`
- `TestDefaultLongArticlePlatformPayloadReservesCaptionSpaceForTopics`
- `TestResolveLongArticlePlatformPayloadPreservesExplicitValues`
- `TestNormalizeLongArticlePlatformPayloadRejectsUnsupportedVisibility`
- `TestBrowserLongArticlePublisherPassesPlatformPayloadToScript`

## 14. 建议合并顺序

如果需要拆分提交，建议按以下顺序形成四个可审查提交，但最终应在同一发布版本落地：

1. Domain、publisher contract、migration、database snapshot 和 scheduler claim。
2. 小红书 typed payload、Go browser adapter、Node browser worker 和相关测试。
3. 前端 API/types、一步式 Dialog、preview、workflow manual_required 状态。
4. Handler 集成测试、真实数据库回归修复和本合并文档。

实际合并步骤：

1. 在该 worktree 提交所有 21 个代码/迁移文件和本 Markdown，确认 5 个新增文件没有遗漏。
2. 将主线程最新提交合入或 rebase 到本分支，重点处理 `workspace.go`、`dialogs.tsx`、`types.ts` 和最新 migration 编号冲突。
3. 在 staging 备份数据库并运行迁移。
4. 检查迁移将降级的 queued job 数量和关联 schedule。
5. 同版本部署后端与前端。
6. 使用测试小红书账号验证预览、取消、立即发布转人工、系统计划发布和到点领取。
7. 监督执行一次真实最终发布，确认平台结果、run events、job 状态和 external ID/URL 回流。

## 15. 合并验收清单

- [x] 预览无 job/schedule/content 状态副作用。
- [x] 取消 Dialog 丢弃临时发布包。
- [x] 确认后冻结完整发布包并生成摘要。
- [x] run 无法被请求体覆盖快照。
- [x] 定时计划由 Geopress 到点执行。
- [x] 同账号定时任务在数据库层串行领取。
- [x] 小红书平台选项有 typed contract 和边界校验。
- [x] 不自动操作原创声明和平台原生定时。
- [x] 关键 DOM 变化会失败或转人工，不会误点坐标发布。
- [x] `manual_required` 可在 workflow drawer 中识别。
- [x] 后端、前端、脚本和真实 PostgreSQL 测试通过。
- [ ] 主线程确认旧计划和 Campaign 的降级边界。
- [ ] staging 统计并确认迁移影响的 queued job。
- [ ] staging 使用专用账号完成真实最终发布。
- [ ] 合并后更新 README 的 workspace API 列表，补充 `POST /api/publish-jobs` 和纯预览语义。

## 16. 不属于 Git 合并的本地状态

以下内容仅用于本 worktree 验证，不应提交或复制到主线程：

- 隔离数据库 `geopress_xhs_dev`。
- 运行在 `127.0.0.1:18081` 的隔离后端和 `127.0.0.1:5174` 的 Vite 服务。
- 从本机真实环境复制到隔离数据库的 AI runtime 配置和密钥。
- `runtime/debug/` 下的页面观察和 Dialog 截图。
- 当前机器上的小红书持久化浏览器 profile。

合并和部署过程中不得把密钥、profile 文件、登录状态、截图中的用户内容或本地数据库连接信息写入 Git。
