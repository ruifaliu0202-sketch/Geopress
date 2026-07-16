# AGENTS.md

## Project Overview

Geopress is a multi-tenant content auto-publishing platform for individuals and companies.

Core product loop:

```text
login -> choose workspace -> maintain knowledge base and media accounts -> generate draft from keywords -> edit/review -> schedule publish -> execute publish job -> collect result
```

The project is currently a working product skeleton. Core business read/write paths are backed by PostgreSQL through handler-level persistence helpers; the next cleanup step is to split those paths into repository/service packages.

## Tech Stack

- Backend: Go + Gin.
- Frontend workspace console: React + MUI + Vite.
- Frontend platform admin: `react-admin` on React + MUI.
- Database target: PostgreSQL.
- AI/RAG target: PostgreSQL + `pgvector` for embeddings and semantic retrieval.
- Future queue/cache recommendation: Redis for worker queue buffering, locks, cache, and rate limits.

## Repository Layout

```text
backend/
  cmd/api/main.go                  API process entrypoint
  internal/app/server.go           Gin router and application wiring
  internal/config/config.go        Environment config
  internal/database/database.go    PostgreSQL connection and seed helpers
  internal/database/snapshot.go    PostgreSQL snapshot/read-write persistence helpers
  internal/database/system_config.go
                                      PostgreSQL-backed system settings and secrets helpers
  internal/database/media_account_login_session.go
                                      PostgreSQL-backed media account login session helpers
  internal/database/agent_sessions.go
                                      PostgreSQL-backed agent session/message persistence helpers
  internal/database/campaign_workflows.go
                                      PostgreSQL-backed campaign Agent workflow persistence helpers
  internal/database/content_generation_runs.go
                                      Durable content generation runs and ordered event persistence
  internal/database/content_variants.go
                                      Canonical content channel variant persistence
  internal/database/variant_publish_batches.go
                                      Idempotent multi-account variant scheduling persistence
  internal/database/creation_performance.go
                                      Tenant-scoped creation performance evidence query
  internal/http/handler/           HTTP handlers
  internal/http/middleware/        Auth, tenant, CORS middleware
  internal/integration/browserplatform/
                                      Shared browser login/publish adapters for article platforms
  internal/knowledge/              Knowledge asset extraction, chunking, and OCR boundary
  internal/model/models.go         Domain models
  internal/service/               Content variant, batch scheduling, and performance selection services
  internal/systemconfig/           System configuration loaders/persistence adapters
  internal/web/                    Embedded frontend static asset server and build output
  migrations/                      PostgreSQL schema migrations

frontend/
  src/App.tsx                      Tenant workspace console
  src/admin/AdminConsole.tsx       Platform admin UI using react-admin
  src/admin/dataProvider.ts        react-admin dataProvider for admin APIs
  src/api.ts                       Workspace API client
  src/appTypes.ts                  Workspace app navigation/dialog types
  src/components/                  Shared workspace UI, data tables, AI Thinking, and tour components
  src/components/workflowModel.ts  Generic step workflow state helpers
  src/components/WorkflowDrawer.tsx
                                      Shared right-side workflow drawer
  src/components/assistant/        Pluggable floating AI assistant components and action registry
  src/components/agent/            Generic floating Agent conversation overlay
  src/components/layout/           Workspace shell layout components
  src/features/workspace/          Workspace views and workflow dialogs
  src/features/workspace/campaigns/agent/
                                      Campaign Agent conversation, workflow blocks, and state helpers
  src/features/workspace/campaigns/dialogs/
                                      Campaign workbench dialogs split out of the page container
  src/features/workspace/productPages.tsx
                                      Productized workspace pages for media matrix, campaigns, creators, skill packages, and compliance
  src/types.ts                     Shared frontend types
  src/theme.ts                     MUI theme
  src/utils/formatters.ts          Shared frontend formatting helpers
  vite.config.ts                   Vite config and API proxy

docs/
  architecture.md                  Architecture notes
  buffer-inspired-ui-spec.md       Buffer-inspired workspace UI direction, IA, visual tokens, and page patterns
  product-plan.md                  Product nodes and implementation plan

work/
  buffer-inspired-ui-tasks.md      Commit-level Buffer-inspired workspace UI refactor task plan
  content-creation-run-matrix-tasks.md
                                      Content creation run/matrix delivery plan
  content-creation-run-matrix-tasks-progress.md
                                      Completed node, commit, verification, and residual-risk ledger

scripts/
  build-native.sh                  Builds frontend assets into backend/internal/web/dist and emits dist/geopress-api
  migrate.sh                       Migration runner
  browser-platform-metadata-probe.mjs
                                      Observation-only browser probe for logged-in media account pages and sanitized matrix/network evidence
  lib/geopress-browser-login.mjs   Shared QR browser login worker helper
  lib/geopress-browser-publish.mjs Shared browser article publishing worker helper
  xiaohongshu-browser-login.mjs    Playwright worker for Xiaohongshu QR login
  xiaohongshu-account-metadata.mjs Playwright worker for Xiaohongshu creator-home account metadata and overview metric snapshots
  xiaohongshu-content-metadata.mjs Playwright worker for Xiaohongshu published-content metric reconciliation
  xiaohongshu-browser-publish.mjs  Playwright worker for Xiaohongshu browser publishing
  netease-browser-login.mjs        Playwright worker for NetEase/网易号 QR login
  netease-browser-publish.mjs      Playwright worker for NetEase/网易号 publishing
  toutiao-browser-login.mjs        Playwright worker for Toutiao/头条号 QR login
  toutiao-account-metadata.mjs     Playwright worker for Toutiao/头条号 account metadata and account metric snapshots
  toutiao-browser-publish.mjs      Playwright worker for Toutiao/头条号 publishing
  sohu-browser-phone-login.mjs     Playwright worker for Sohu/搜狐号 phone/SMS login
  sohu-account-metadata.mjs        Playwright worker for Sohu/搜狐号 account metadata and onboarding/health state
  sohu-browser-publish.mjs         Playwright worker for Sohu/搜狐号 publishing

deploy/
  backend.Dockerfile               Optional Docker backend image with Node, Chromium, Playwright, migrations
  frontend.Dockerfile              Optional Docker frontend static image
  nginx.conf                       Optional Docker Nginx frontend/API proxy
  .env.example                     Optional Docker Compose environment template
```

## Implemented Capabilities

- Demo login, password login, database-backed sessions, and open registration.
- First-run onboarding after registration: industry selection, multi-select writing tone, subscription selection, and optional subscription skip.
- Subscription plan model with `free` and `vip`; VIP currently has a 100 USD monthly AI token budget.
- AI token usage accounting for generation requests with per-event token/cost records and monthly user usage totals.
- Personal/company workspace selection.
- Workspace-scoped business data.
- Knowledge base list/create, soft-delete to trash, restore, permanent delete, and 30-day expired trash purge.
- Workspace knowledge assets are the tenant content-asset entity. Assets can be created from text or uploaded files, assigned to one or more knowledge bases, removed from bases, moved to trash, restored, permanently deleted, and retried for extraction/chunking.
- Workspace knowledge assets persist original upload bytes in PostgreSQL `knowledge_assets.source_data` so failed or stale parsing can be retried without asking the user to upload again.
- Knowledge asset ingestion supports plain text, markdown, DOCX, legacy DOC detection, PDF, and images. Text/markdown/DOCX are extracted locally; legacy DOC is accepted but extraction currently fails without an external converter; PDF and image extraction require AI vision OCR.
- Knowledge asset parsing creates `knowledge_processing_tasks` and `knowledge_chunks`. Default chunking is deterministic code-based chunking; optional AI enhancement is a VIP-only asynchronous job that can refine chunk text/metadata after baseline extraction succeeds.
- Plain knowledge asset upload does not auto-vectorize baseline chunks. Baseline chunks are stored with `embeddingStatus=disabled` unless an explicit embedding rebuild or AI enhancement path vectorizes them.
- Knowledge asset AI enhancement can be applied later to assets that were originally created without AI enhancement through `POST /api/knowledge-assets/:assetId/ai-enhancement`; it reuses the asynchronous enhancement task path instead of retrying failed parsing.
- Knowledge asset AI enhancement is treated as an AI enhancement service and can automatically vectorize the replaced enhanced chunks when an embedding provider is configured. The embedding rebuild is recorded as a `knowledge_processing_tasks` row and stores chunk provider/model/dimension/status metadata.
- Knowledge base embeddings can be rebuilt per base through `POST /api/knowledge-bases/:baseId/embeddings/rebuild`; this requires a configured embedding provider and writes queryable chunk embeddings for ready, enabled chunks.
- Knowledge chunk semantic retrieval is supported through PostgreSQL `pgvector` storage and cosine search. Campaign knowledge scanning prefers vector retrieval when configured embeddings are available, adds keyword-only evidence for chunks without usable vectors, and falls back to keyword scoring when embeddings are unavailable.
- Knowledge scan results include retrieval mode, vector/keyword scores, index coverage, confidence assessment, and a system recommendation: continue, supplement facts, or warn that facts are insufficient.
- Knowledge asset management supports assigning one asset to multiple knowledge bases and moving selected assets into a target knowledge base/category while keeping delete/trash actions available.
- Workspace knowledge asset list/detail UI uses Chinese labels and styled status chips for task states. The asset table operation column is intentionally narrow and only keeps the primary "查看知识片段" action plus conditional actions: "重试" only for failed assets, delete/trash actions, and `VIPFeatureButton`-backed "AI增强" when enhancement is available.
- `internal/ai` exposes an `OCRProvider` boundary. The current OCR strategy is the OpenAI-compatible vision/document path; the mock provider intentionally does not fake OCR. Image/PDF assets created by non-VIP users or without a configured OpenAI-compatible provider are persisted but marked failed during parsing.
- Platform-maintained knowledge base/item marketplace model for future knowledge product sales.
- Media platform list includes Xiaohongshu/小红书, NetEase/网易号, Toutiao/头条号, and Sohu/搜狐号 seed definitions.
- Media platform definitions are platform-admin managed; the tenant workspace only binds tenant accounts.
- Tenant media account list/create.
- Media platform capabilities include explicit `connectMethods` with id, label, authorization type, connection mode, required fields, unlocked capabilities, recommendation flag, and operator notes. Tenant account creation requires `connectMethodId`, derives the internal `loginMethod` from the selected method, persists `media_accounts.connect_method_id`, and stores method metadata in `credential_meta` for operational visibility.
- Default channel connection methods are platform-specific: Xiaohongshu, NetEase, and Toutiao expose QR browser connection plus manual publish fallback; Sohu exposes phone/SMS browser connection plus manual publish fallback.
- The tenant channel connect dialog uses a Composer-style two-column flow. The top channel rail is driven by enabled system media platforms, displays downloaded official `.ico` channel icons, scrolls horizontally with left/right controls when items overflow, and dynamically switches the binding panel for the selected channel.
- New account binding saves the user-defined account name, external account id, selected channel, and selected connect method before starting any browser login session. Browser-based methods then continue in the right-side connection panel with QR confirmation or phone/captcha/SMS controls, session reuse/renewal indicators, and account-list refresh if the user closes after account creation.
- The previous media account login drawer component is intentionally retained for existing-account reconnect or future long-running auth surfaces; new-account binding no longer jumps into the old drawer after account creation.
- Media account authorization is strategy-based. QR browser strategies use `qr_login`; interactive phone/SMS browser strategies use `phone_sms`; future platforms should add or select a strategy instead of forcing all login flows through the shared QR script.
- Xiaohongshu, NetEase, and Toutiao media account QR binding use server-managed Playwright persistent browser contexts.
- Xiaohongshu account metadata sync has a minimum browser-assisted chain: `scripts/xiaohongshu-account-metadata.mjs` reads the creator home page from the saved browser profile, `internal/integration/xiaohongshu.PlaywrightAccountMetadataCollector` parses the worker output, and `go run ./cmd/sync-xhs-metadata` updates `media_accounts.matrix_metadata`, marks account health/sync state, writes `media_account_metric_snapshots`, and records a completed `media_account_sync_jobs` row.
- Xiaohongshu content metadata sync has a minimum browser-assisted reconciliation chain: `scripts/xiaohongshu-content-metadata.mjs` opens the creator notes management/detail surfaces from the saved profile, `internal/integration/xiaohongshu.PlaywrightContentMetadataCollector` parses matched content metrics, and `go run ./cmd/sync-xhs-content-metadata` writes `content_metrics` and sync job state for a publish job with a known `externalContentId`/URL.
- Sohu media account binding uses an interactive phone/SMS Playwright flow: switch to phone login, collect phone number in the channel connection panel or retained reconnect drawer, screenshot the graphical captcha, send the SMS code request, collect SMS code, check agreements, and confirm login state.
- Toutiao account metadata sync has a minimum browser-assisted chain: `scripts/toutiao-account-metadata.mjs` observes the logged-in creator center endpoints `creator_center/user_info` and `home/merge_v2`, `internal/integration/toutiao.PlaywrightAccountMetadataCollector` parses the worker output, and `go run ./cmd/sync-toutiao-metadata` updates `media_accounts.matrix_metadata`, writes an account snapshot, and stores `media_account_sync_jobs` provenance. The observed stable fields include display name, avatar URL, Toutiao user ID, media ID, follower count, content count, and total read/play count when the account exposes them.
- Sohu account metadata sync has a minimum browser-assisted chain: `scripts/sohu-account-metadata.mjs` observes logged-in `account/info`, `account/register-info`, and `account/listV2` responses, `internal/integration/sohu.PlaywrightAccountMetadataCollector` parses the worker output, and `go run ./cmd/sync-sohu-metadata` updates account identity, health notes, platform metadata, snapshots, and sync jobs. Current observed Sohu accounts may expose onboarding states such as `账号新手期`; these should be represented as warning health state instead of treated as a login failure.
- Media account browser login sessions are persisted in PostgreSQL, not only process memory. Watchers write `geopress-login-state.json` and, for interactive flows, read `geopress-login-command.json` inside the account profile directory.
- Browser login watchers report structured state for QR waiting, phone/captcha/SMS steps, manual intervention, profile-in-use, action failure, expiration, and connected states.
- Manual content create.
- Keyword-based draft generation through an `AIProvider` interface with mock and OpenAI-compatible providers.
- `internal/ai` now separates generation/OCR providers from `EmbeddingProvider`. OpenAI-compatible embeddings and Gemini embeddings are supported behind the same embedding interface.
- Workspace knowledge chunk retrieval from ready, enabled, non-trashed assets, writing skill selection, structured draft validation, and generation request logging.
- Content generation freezes the effective subscription tier and generation pipeline when a run is accepted. The workflow trace therefore reflects the actual `free` or `vip` execution plan instead of recomputing the label from mutable user/config state while the task is running.
- Long-article and image-note creation use explicit publish-format contracts. Supported article formats can continue into browser automation; image-note or unsupported formats are preserved as drafts/channel variants with manual publish handoff instead of being sent through an incompatible article publisher.
- Content generation has durable PostgreSQL run tracking through `content_generation_runs` and ordered `content_generation_run_events`. Request, effective execution plan, trace, terminal content linkage, error, and event sequence snapshots survive API process restarts; non-terminal runs recovered without an executor owner fail closed instead of remaining permanently running.
- Generation run creation requires a workspace/user-scoped `Idempotency-Key`. Reusing a key with a different bound-request snapshot hash returns a conflict, while exact retries replay the existing run and cannot create duplicate drafts.
- Generation run SSE supports sequence-based resume through `afterSequence` or `Last-Event-ID`, ordered durable replay, bounded frontend reconnect, and terminal event reconstruction. Runs can be canceled through the run cancel API; cancellation propagates to provider work and terminal states are immutable.
- The generation Composer streams run nodes into `WorkflowDrawer`, closes the thinking surface at success, and automatically opens the generated draft in the shared `ContentDetailDrawer`. The same drawer reviews the canonical master draft and its channel variants without overlapping drawers.
- `contents` remains the canonical/master draft entity. `content_variants` stores tenant-scoped channel adaptations with platform, publish format, optional account target, generation request/run linkage, and source provenance; one master can have multiple variants while legacy contents remain valid with none.
- Multi-target channel variant generation uses the master draft as the only expandable fact source. Platform/account context may change structure, length, tone, and presentation but cannot introduce facts outside the master and its recorded knowledge evidence; target uniqueness and transactional persistence prevent duplicate variant records.
- Channel variants can be scheduled to multiple accounts through durable `variant_publish_batches`. Batch commands are workspace/user scoped and idempotent, return per-target outcomes, create schedule/job pairs transactionally, preserve automatic versus manual handoff semantics, and recover cross-process target uniqueness conflicts as explicit target failures.
- Publish schedules and jobs carry optional `contentVariantId` and `variantPublishBatchId`. Publish preparation resolves variant copy before canonical content copy, and variant lifecycle state advances through scheduled and published outcomes without breaking the existing single-content APIs.
- Automatic publish success and manual confirmation atomically upsert one durable `publish_results` record per job together with job/content/variant state. Repeated confirmation is idempotent, so downstream metric reconciliation has a stable final-result anchor.
- Creation performance attribution connects source and variant generation requests, generation runs, retrieved knowledge evidence IDs, skill package versions, master contents, channel variants, media accounts/platforms, publish jobs/results, and the latest metric snapshot per publish job. The tenant-scoped `GET /api/creation-performance` read model exposes summary and dimension aggregates plus full evidence lineage.
- Creation performance excludes missing and stale metrics from averages, reports those gaps separately, and requires at least three fresh measured samples before a group is comparison-eligible. Knowledge identifiers are lineage evidence only and are never presented as causal attribution.
- Subsequent keyword generation can explicitly opt in with `usePerformanceInsights`. The backend ignores client-supplied metric payloads, selects only tenant-owned, target-relevant, comparison-eligible observations, caps context at four groups, twelve evidence IDs, and 4 KiB, and labels all guidance as non-causal and subordinate to knowledge, brand, channel, and publish-format constraints.
- The selected performance decision, aggregate keys, evidence IDs, freshness/sample snapshot, fallback reason, and context version are persisted in generation provenance and run trace. Insufficient data or lookup failure leaves the generation prompt unchanged; the visible node order is `input_analysis -> knowledge_retrieval -> performance_feedback`.
- VIP-only AI formatting remains available for generation keywords. Knowledge entry formatting has moved to the knowledge asset AI enhancement flow instead of the removed workspace `knowledge-items/format` endpoint.
- Shared workflow drawer/overlay for long-running server steps remains available. `AIThinkingOverlay` is an adapter over `WorkflowDrawer`; AI generation/formatting traces and existing-account reconnect flows can keep using the right-side drawer pattern, while new media-account binding now uses the Composer-style two-column connection panel.
- Publish schedule create.
- Publish job list.
- Xiaohongshu publish preparation, manual publish confirmation, and run-now publish job execution through the publisher interface.
- NetEase, Toutiao, and Sohu have browser article publish adapters and platform-specific Playwright publish scripts wired through `internal/integration/browserplatform`.
- Xiaohongshu browser publish success detection treats leaving the editor/settings screen after clicking publish as a submitted/published outcome.
- Publish execution now has durable per-attempt run tracking through `publish_job_runs` and ordered node events through `publish_job_run_events`. `publish_jobs` remains the business queue item, `publish_schedules` remains the planned schedule, and `publish_results` remains the final platform result/provenance record.
- Publish run events use explicit node status values: `pending`, `running`, `succeeded`, `failed`, `skipped`, `manual_required`, `timeout`, and `canceled`. Browser publishing scripts emit JSONL event envelopes that are persisted by the backend and streamed to the workspace UI.
- Publish preparation starts a background run through the new run API and streams node updates into `WorkflowDrawer`; the page is no longer blocked until the browser worker returns. The drawer is the visible progress surface for account validation, browser profile loading, editor filling, platform checks, submission, result capture, and persistence.
- Platform admin authorization.
- Platform admin resource lists for users, workspaces, members, media platforms, tenant media accounts, platform knowledge bases, and platform knowledge items.
- Platform admin create/update for media platforms and platform knowledge marketplace resources.
- Platform admin AI provider configuration persisted through PostgreSQL system settings/secrets. Environment variables seed defaults and remain the fallback source.
- Platform admin AI configuration includes generation provider/model/key, generation pipeline settings, embedding provider/model/dimensions, and a separate embedding API key. OpenAI-compatible generation keys and Gemini embedding keys are stored in `system_secrets` and only masked previews are returned.
- PostgreSQL health check via `DATABASE_URL`.
- PostgreSQL seed/save/read paths for demo workspace metadata and core business resources.
- PostgreSQL migrations for users, sessions, subscription plans, AI token usage, system settings/secrets, workspaces, knowledge bases, legacy knowledge items, knowledge assets/chunks/tasks, chunk embeddings, platform knowledge resources, media platforms/accounts, media account login sessions, agent sessions/messages, campaign workflows/nodes/actions/artifacts, contents/versions, generation requests/runs/events, content variants, variant publish batches, publish schedules/jobs/runs/events/results, creation performance indexes, and audit logs.
- Tenant workspace frontend is split into app shell, workspace views, workflow dialogs, common components, data tables, and utility formatters instead of keeping all workflow code in `App.tsx`.
- Tenant workspace shell now uses a Buffer-inspired product layout: a collapsible desktop side menu, mobile drawer menu, center workspace content, right-side context rail, and a top shortcut area for workspace selection, refresh, guide restart, platform-admin entry, user identity, and logout.
- The workspace console has a preference-driven MUI product theme with neutral SaaS surface tokens, subtle dimensional backgrounds, shadows, compact card/paper treatments, and selectable `sage`, `ocean`, and `plum` palettes persisted in localStorage.
- Shared frontend components include reusable highlighted and VIP feature buttons. `VIPFeatureButton` owns the VIP background raster asset, gold border, looping sweep highlight, reduced-motion handling, and selected pressed-shadow state.
- The previous inline workspace workbench has been replaced by a pluggable floating AI assistant surface. The default persona is a Corgi-themed assistant implemented as a replaceable component asset, with typed action callbacks for generating content, creating knowledge bases/assets, binding media accounts, creating schedules, replaying the onboarding guide, and refreshing workspace data.
- The floating assistant is intentionally contract-based: persona assets, actions, disabled-state fallbacks, and action handlers live behind typed descriptors so future IP avatars or assistant panels can be swapped without rewriting business workflows.
- Campaign creation now uses a dedicated floating Agent conversation window instead of the legacy workflow drawer. The window can be opened, hidden, or canceled, uses MUI `Zoom` transition, message bubbles, fixed AI/user avatars, and structured artifact blocks inside the conversation stream.
- Campaign Agent sessions are durable workspace resources with messages and allowed actions. A session can be created from the campaign page, hidden without canceling the workflow, or canceled with workflow discard semantics.
- Campaign Agent workflow `campaign_creation_v1` is durable and node-based: goal brief generation/validation, knowledge context selection, account resource selection, content planning, content materialization, content generation, and publish plan confirmation.
- Campaign goal brief generation converts a user's raw campaign goal into structured objective, target audiences, products, period, and success metrics. User edits are validated through the AI validation path before the brief is accepted.
- Campaign knowledge context scanning uses system-owned tenant-scoped retrieval rather than letting the LLM query data directly. The backend builds retrieval plans, runs vector/keyword search inside workspace boundaries, then asks the model to explain candidates and recommendations.
- Campaign account resource scanning reads workspace media account facts and produces recommended account IDs plus readiness guidance before content planning.
- Campaign content planning produces executable content tasks only: what to write, audience, account IDs, platform fit, content format, knowledge references, publish window suggestion, success metric, and status. It does not generate body text or create publish jobs.
- Campaign content materialization turns an accepted content plan into real system resources: a campaign, campaign topics, and campaign calendar items. Agent materialization uses the content-plan item limit, so more than six plan items are not blocked by the older manual plan-draft topic limit.
- Campaign content generation uses the accepted/materialized calendar items to create real draft `contents` records and a `campaign_content_generation` artifact. User confirmation binds generated content IDs to campaign calendar items and advances the workflow to publish planning.
- Campaign publish planning creates a `campaign_publish_plan` artifact with candidate account/time rows and blockers. User confirmation materializes ready rows into `publish_schedules`, queued `publish_jobs`, and scheduled campaign calendar items.
- Campaign Agent UI is componentized under `frontend/src/features/workspace/campaigns/agent/` with separate blocks for brief, knowledge context, account resource, content plan, materialization, content generation, and publish plan. The shared overlay lives under `frontend/src/components/agent/`.
- Campaign workbench dialogs such as calendar item detail and publish link have been split into `frontend/src/features/workspace/campaigns/dialogs/`.
- Tenant workspace navigation is grouped into Buffer-inspired modules: `Home`, `Create`, `Publish`, `Library`, `Matrix`, and `Settings`. Existing views map into this IA: overview to Home, generate/contents/campaigns/skill packages to Create, schedules/jobs to Publish, knowledge to Library, media matrix/creators to Matrix, and accounts/compliance/workspace settings/admin entry to Settings.
- Home is now an operational start page with account readiness, available materials, publishable content, queued/manual/failed publish work, next actions, recommended creation templates, and diagnostics built from existing workspace data.
- Create is now a workspace center with Ideas, Templates, Drafts, and Agent tabs. Template cards are local UI definitions for the first phase and route into the existing generation, content, campaign Agent, and publish-preparation workflows.
- Publish is now a publishing center over existing schedules, publish jobs, and publishable drafts, with list/calendar modes plus status, platform/account, content-type, and date filters for queue, drafts/ready, manual handoff, failed, and sent work.
- The generate and publish-preparation dialogs now use a Composer-style two-column surface: the left side collects platform/context/editor inputs and the right side previews metadata, platform checks, copy blocks, warnings, and publish state. The flow still calls the existing generation, publish prepare, run publish, and manual confirmation APIs.
- The campaign page has one primary Agent entry for AI-assisted campaign creation, while tabs keep manual edit/recovery operations for overview, topics, content, publish, accounts, review, and optimization.
- Tenant workspace product pages are visible in the left navigation for media matrix, campaigns, creator collaboration, skill package marketplace, and brand compliance/reporting. These pages use the existing workspace API client and include list, create, action, loading, empty, and error states where supported by backend endpoints.
- The media matrix workspace page now uses the existing media matrix APIs instead of mock data. The minimum UI has `总览`, `搜狐号`, `小红书`, `头条号`, and `网易号` tabs, and only exposes the current minimum product loop: personal/workspace media account assets and account state, publish task backflow, account follower snapshots, and per-content read/engagement metrics. Platform planning panels, visible-field checklists, and manual snapshot forms are intentionally kept out of the first implementation path.
- Media matrix pages include data-gap diagnostics so users can distinguish missing account authorization, stale account snapshots, missing publish tasks, and missing content metric backflow.
- Creator collaboration pages express the operational path from candidate filtering to brief, order, deliverable, and settlement. Skill package pages support search/category/install-state discovery and explain how installed packages flow into AI generation and campaign content generation. Brand compliance pages summarize risk posture, guardrails, findings, remediation tasks, and report sections.
- Installed creative skill packages can be selected from the content generation dialog through `skillPackageVersionId`, connecting marketplace purchase/install flows to the AI generation request path.
- Workspace tables and product pages include responsive hardening: horizontal table containers, stable metric cards, wrapping text, empty rows, mobile-friendly section actions, and overflow controls for long titles, IDs, URLs, and generated content.
- Workspace console has an in-product onboarding tour with overlay, target highlighting, automatic page switching, Back/Next/Enter/ESC controls, and manual restart from the top bar. It teaches the full workflow: choose workspace, create knowledge base package, create or upload guide assets, connect a media account, generate from keywords, create publish task, and confirm publish result.
- Native deployment builds the Vite frontend into `backend/internal/web/dist` and embeds those assets in the Go API binary. The same backend process serves `/api/*` and the SPA frontend, with unknown non-API routes falling back to `index.html`.
- Optional Docker Compose deployment remains available, but native single-binary deployment is the preferred deployment path for this skeleton.

## Demo Auth

Demo users:

- `demo@geopress.local`: platform admin, token `demo-token`.
- `growth@geopress.local`: normal user, token `growth-token`.

Demo passwords are `demo`. Registered users receive database-backed session tokens. In in-memory test mode, registered sessions are stored in the handler's local session map through a custom auth token resolver.

Protected workspace APIs require:

```text
Authorization: Bearer <token>
X-Workspace-ID: <workspace-id>
```

Admin APIs require a platform admin token.

## Backend API Shape

Main workspace APIs:

- `POST /api/auth/login`
- `POST /api/auth/register`
- `GET /api/me`
- `GET /api/workspaces`
- `GET /api/subscription-plans`
- `POST /api/onboarding/complete`
- `GET /api/overview`
- `GET|POST /api/knowledge-bases`
- `POST /api/knowledge-bases/:baseId/embeddings/rebuild`
- `POST /api/knowledge-bases/:baseId/trash`
- `POST /api/knowledge-bases/:baseId/restore`
- `DELETE /api/knowledge-bases/:baseId`
- `GET|POST /api/knowledge-assets`
- `GET /api/knowledge-assets/:assetId`
- `PUT /api/knowledge-assets/:assetId/bases`
- `POST /api/knowledge-assets/:assetId/trash`
- `POST /api/knowledge-assets/:assetId/restore`
- `POST /api/knowledge-assets/:assetId/retry`
- `POST /api/knowledge-assets/:assetId/ai-enhancement`
- `DELETE /api/knowledge-assets/:assetId`
- `GET /api/knowledge-assets/:assetId/chunks`
- `GET /api/knowledge-assets/:assetId/tasks`
- `GET /api/knowledge-trash`
- `POST /api/knowledge-trash/purge-expired`
- `GET /api/media-platforms`
- `GET|POST /api/media-accounts`
- `POST /api/media-accounts/:accountId/browser-login/start`
- `POST /api/media-accounts/:accountId/browser-login/complete`
- `POST /api/media-accounts/:accountId/auth/start`
- `GET /api/media-accounts/:accountId/auth/status`
- `POST /api/media-accounts/:accountId/auth/actions`
- `GET|POST /api/contents`
- `POST /api/contents/generate`
- `POST /api/contents/generation-runs`
- `GET /api/contents/generation-runs/:runId`
- `GET /api/contents/generation-runs/:runId/events`
- `POST /api/contents/generation-runs/:runId/cancel`
- `GET|POST /api/contents/:contentId/variants`
- `POST /api/contents/:contentId/variant-generations`
- `GET /api/content-variants/:variantId`
- `POST /api/content-variant-publish-batches`
- `GET /api/creation-performance`
- `GET|POST /api/publish-schedules`
- `GET /api/publish-jobs`
- `POST /api/publish/prepare`
- `POST /api/publish-jobs`
- `POST /api/publish-jobs/:jobId/run`
- `POST /api/publish-jobs/:jobId/runs`
- `GET /api/publish-runs/:runId`
- `GET /api/publish-runs/:runId/events`
- `POST /api/publish-jobs/:jobId/confirm`
- `POST /api/agent-sessions`
- `GET /api/agent-sessions/:sessionId`
- `POST /api/agent-sessions/:sessionId/hide`
- `POST /api/agent-sessions/:sessionId/cancel`
- `GET|POST /api/campaigns`
- `PUT /api/campaigns/:campaignId`
- `POST /api/campaigns/plan-drafts`
- `POST /api/campaigns/:campaignId/plan-confirmations`
- `GET|POST /api/campaigns/:campaignId/topics`
- `GET|POST /api/campaigns/:campaignId/calendar-items`
- `POST /api/campaigns/:campaignId/calendar-items/:itemId/generate-content`
- `POST /api/campaigns/:campaignId/calendar-items/:itemId/publish-link`
- `POST /api/campaigns/:campaignId/content-enrollments`
- `GET /api/campaigns/:campaignId/report-summary`
- `GET /api/campaigns/:campaignId/optimization-suggestions`
- `POST /api/campaigns/:campaignId/optimization-suggestions/:suggestionId/apply`
- `POST /api/campaign-workflows/goal-briefs`
- `POST /api/campaign-workflows/:workflowId/goal-briefs/regenerate`
- `POST /api/campaign-workflows/:workflowId/goal-briefs/confirm`
- `POST /api/campaign-workflows/:workflowId/knowledge-context`
- `POST /api/campaign-workflows/:workflowId/knowledge-context/continue`
- `POST /api/campaign-workflows/:workflowId/account-resource`
- `POST /api/campaign-workflows/:workflowId/account-resource/continue`
- `POST /api/campaign-workflows/:workflowId/content-plan`
- `POST /api/campaign-workflows/:workflowId/content-plan/continue`
- `POST /api/campaign-workflows/:workflowId/content-materialization`
- `POST /api/campaign-workflows/:workflowId/content-generation`
- `POST /api/campaign-workflows/:workflowId/content-generation/confirm`
- `POST /api/campaign-workflows/:workflowId/publish-plan`
- `POST /api/campaign-workflows/:workflowId/publish-plan/confirm`
- `POST /api/campaign-workflows/:workflowId/discard`

Platform admin APIs:

- `GET /api/admin/overview`
- `GET /api/admin/users`
- `PUT /api/admin/users/:userId/subscription`
- `GET /api/admin/workspaces`
- `GET /api/admin/workspace-members`
- `GET|POST /api/admin/platform-knowledge-bases`
- `PUT /api/admin/platform-knowledge-bases/:knowledgeBaseId`
- `GET|POST /api/admin/platform-knowledge-items`
- `PUT /api/admin/platform-knowledge-items/:knowledgeItemId`
- `GET|POST /api/admin/media-platforms`
- `PUT /api/admin/media-platforms/:platformId`
- `GET /api/admin/media-accounts`
- `GET|PUT /api/admin/ai-config`

## Local Development Commands

Backend:

```bash
cd backend
go mod tidy
go run ./cmd/api
```

Frontend:

```bash
cd frontend
npm install
npm run dev
```

Frontend tooling uses the system-installed Node.js 26 runtime. Run `npm run dev`, `npm run build`, and `npm run lint` with Node 26. In nvm shells, make sure Node 26 is active before running npm scripts; otherwise the npm wrapper may still invoke an older Node binary.

Validation:

```bash
cd backend
go test ./...

cd ../frontend
npm run build
npm run lint
```

Native build:

```bash
./scripts/build-native.sh
```

This runs the frontend build, copies `frontend/dist` into `backend/internal/web/dist`, and emits `dist/geopress-api`. The generated `dist/geopress-api` and `frontend/dist` are ignored build outputs; `backend/internal/web/dist` is the embedded asset source used by Go builds.

Manual Xiaohongshu metadata sync validation:

```bash
cd backend
GEOPRESS_PROJECT_ROOT=/path/to/Geopress \
GEOPRESS_BROWSER_IDENTITY_SECRET=replace-with-at-least-16-random-bytes \
GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT=/path/to/Geopress/runtime/browser-engines \
go run ./cmd/sync-xhs-metadata \
  --workspace-id wks_personal \
  --account-id acc_xhs_personal \
  --timeout 120s
```

This command reuses `runtime/browser-profiles/{workspaceId}/{accountId}`. It is intended as the first local chain for account metadata and account-level metrics before the same collector is wired into a durable scheduler or worker.

Manual media metadata sync validation:

```bash
cd backend
GEOPRESS_PROJECT_ROOT=/path/to/Geopress \
GEOPRESS_BROWSER_IDENTITY_SECRET=replace-with-at-least-16-random-bytes \
GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT=/path/to/Geopress/runtime/browser-engines \
go run ./cmd/sync-xhs-metadata --workspace-id wks_personal --account-id acc_xhs_personal --timeout 120s

GEOPRESS_PROJECT_ROOT=/path/to/Geopress \
GEOPRESS_BROWSER_IDENTITY_SECRET=replace-with-at-least-16-random-bytes \
GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT=/path/to/Geopress/runtime/browser-engines \
go run ./cmd/sync-toutiao-metadata --workspace-id wks_personal --account-id <toutiao-account-id> --timeout 120s

GEOPRESS_PROJECT_ROOT=/path/to/Geopress \
GEOPRESS_BROWSER_IDENTITY_SECRET=replace-with-at-least-16-random-bytes \
GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT=/path/to/Geopress/runtime/browser-engines \
go run ./cmd/sync-sohu-metadata --workspace-id wks_personal --account-id <sohu-account-id> --timeout 120s

GEOPRESS_PROJECT_ROOT=/path/to/Geopress \
GEOPRESS_BROWSER_IDENTITY_SECRET=replace-with-at-least-16-random-bytes \
GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT=/path/to/Geopress/runtime/browser-engines \
go run ./cmd/sync-xhs-content-metadata --workspace-id wks_personal --account-id <xiaohongshu-account-id> --publish-job-id <publish-job-id> --timeout 120s
```

These commands reuse `runtime/browser-profiles/{workspaceId}/{accountId}` and write through existing media matrix entities. Do not run a metadata collector while a login or publish worker is actively using the same profile.

The backend defaults to `http://localhost:18080`. The frontend dev server defaults to `http://localhost:5173` and proxies `/api` to `http://localhost:18080`.

Relevant environment variables:

- `DATABASE_URL`: PostgreSQL connection string required by the API process.
- `AI_PROVIDER`: `mock` or `openai` for generation/OCR/campaign prompt providers.
- `OPENAI_API_KEY`: OpenAI-compatible provider key.
- `OPENAI_BASE_URL`: OpenAI-compatible API base URL.
- `OPENAI_MODEL`: generation model name.
- `AI_REQUEST_TIMEOUT_SECONDS`: generation request timeout.
- Embedding provider/model/dimensions/key are currently configured through the platform admin AI configuration and persisted in `system_settings`/`system_secrets`. The runtime supports `mock`, `openai`, and `gemini` embedding providers; environment variables only seed the generation provider path unless config loading is extended.
- `GEOPRESS_NODE_BIN`: Node.js binary used by browser Playwright workers.
- `GEOPRESS_BROWSER_ENGINE`: fixed to `fingerprint_desktop_chromium`; managed browser workers fail closed for stock Chromium selections.
- `GEOPRESS_BROWSER_PERSONA`: host compatibility policy, fixed to `cn_home_linux_desktop` for the pinned Linux x64 fingerprint artifact. The account identity group selects the concrete surface cohort; the persona is not an account fingerprint.
- `GEOPRESS_BROWSER_IDENTITY_SECRET`: worker-owned HMAC secret used to derive stable account/group fingerprint seeds. It must contain at least 16 bytes.
- `GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT`: root containing the checksum-verified pinned browser installation and `geopress-install.json` record.
- `GEOPRESS_FINGERPRINT_CHROMIUM_PATH`: optional explicit fingerprint Chromium executable. When empty, the engine discovers it from the verified install record.
- `GEOPRESS_BROWSER_USER_AGENT`: must remain empty because fingerprint Chromium owns UA and Client Hints.
- `GEOPRESS_CHROMIUM_ARGS_JSON`: optional JSON string array of custom Chromium flags. Use it to pass a mounted configuration file or supported flags to a custom Chromium build. The shared runtime rejects profile, headless, locale, debugging, sandbox, screen, and automation flags that conflict with managed Playwright options.
- `GEOPRESS_BROWSER_MIN_ACTION_INTERVAL_MS`: minimum interval between Xiaohongshu publisher/collector actions; defaults to `350` ms.
- `GEOPRESS_BROWSER_ACTION_WINDOW_MS`: rolling action-rate window for Xiaohongshu publisher/collector actions; defaults to `5000` ms.
- `GEOPRESS_BROWSER_MAX_ACTIONS_PER_WINDOW`: maximum Xiaohongshu publisher/collector actions in one rolling window; defaults to `8`.
- Xiaohongshu action cadence entropy is diagnostic only. It reports uniform or highly variable runtime timing but must not generate cursor paths, random delays, or bypass platform challenges. Each worker also accepts matching `--min-action-interval-ms`, `--action-window-ms`, and `--max-actions-per-window` overrides.
- Xiaohongshu publish clicks use a shared preflight pipeline: wait for visibility, scroll into view, reject disabled or geometry-less targets, wait for DOM stability, then use the normal Playwright click. Preflight diagnostics store counts only and never retain element coordinates.
- `GEOPRESS_XHS_BROWSER_LOGIN_SCRIPT`: override path for the Xiaohongshu browser login script.
- `GEOPRESS_XHS_ACCOUNT_METADATA_SCRIPT`: override path for the Xiaohongshu account metadata script.
- `GEOPRESS_XHS_METADATA_TIMEOUT_SECONDS`: Xiaohongshu account metadata collector timeout.
- `GEOPRESS_XHS_CONTENT_METADATA_SCRIPT`: override path for the Xiaohongshu content metadata script.
- `GEOPRESS_XHS_CONTENT_METADATA_TIMEOUT_SECONDS`: Xiaohongshu content metadata collector timeout.
- `GEOPRESS_XHS_BROWSER_PUBLISH_SCRIPT`: override path for the Xiaohongshu browser publish script.
- `GEOPRESS_NETEASE_LOGIN_URL`, `GEOPRESS_NETEASE_PUBLISH_URL`: override NetEase/网易号 browser login and publish URLs.
- `GEOPRESS_NETEASE_BROWSER_LOGIN_SCRIPT`, `GEOPRESS_NETEASE_BROWSER_PUBLISH_SCRIPT`: override NetEase/网易号 Playwright worker scripts.
- `GEOPRESS_TOUTIAO_LOGIN_URL`, `GEOPRESS_TOUTIAO_PUBLISH_URL`: override Toutiao/头条号 browser login and publish URLs. The default login URL is `https://mp.toutiao.com/auth/page/login/`.
- `GEOPRESS_TOUTIAO_BROWSER_LOGIN_SCRIPT`, `GEOPRESS_TOUTIAO_BROWSER_PUBLISH_SCRIPT`: override Toutiao/头条号 Playwright worker scripts.
- `GEOPRESS_TOUTIAO_ACCOUNT_METADATA_SCRIPT`: override path for the Toutiao/头条号 account metadata script.
- `GEOPRESS_TOUTIAO_METADATA_TIMEOUT_SECONDS`: Toutiao/头条号 account metadata collector timeout.
- `GEOPRESS_SOHU_LOGIN_URL`, `GEOPRESS_SOHU_PUBLISH_URL`: override Sohu/搜狐号 browser login and publish URLs. The default phone login URL is `https://mp.sohu.com/mpfe/v4/login`.
- `GEOPRESS_SOHU_BROWSER_LOGIN_SCRIPT`, `GEOPRESS_SOHU_BROWSER_PUBLISH_SCRIPT`: override Sohu/搜狐号 Playwright worker scripts.
- `GEOPRESS_SOHU_ACCOUNT_METADATA_SCRIPT`: override path for the Sohu/搜狐号 account metadata script.
- `GEOPRESS_SOHU_METADATA_TIMEOUT_SECONDS`: Sohu/搜狐号 account metadata collector timeout.
- `GEOPRESS_BROWSER_HEADLESS`: must remain `false`; managed browser workers reject headless mode.
- `GEOPRESS_CHROMIUM_NO_SANDBOX`: set to `true` only when the runtime requires no-sandbox Chromium launch flags.

Service startup rule for agents:

- If the user already has backend or frontend dev servers running, prefer those for validation and do not stop them.
- If an agent must start temporary validation services, use alternate free ports, report the ports while testing, and stop the processes before finishing the turn unless the user explicitly asks to keep them running.
- Do not leave background dev servers running as a side effect of validation.
- Native production runtime can run only `dist/geopress-api`; it does not need a separate frontend server. If Nginx or Caddy is used in front, it should reverse proxy all paths to the backend service for HTTPS/host handling rather than serving a separate static directory.

## Deployment Guidance

Preferred deployment is native single-binary:

```text
browser -> Nginx/Caddy optional HTTPS proxy -> geopress-api
                                      /api/* -> backend handlers
                                      /*     -> embedded frontend SPA
```

Native build and run:

```bash
./scripts/build-native.sh
DATABASE_URL='postgres://geo_app:<password>@localhost:5432/geo?sslmode=disable' ./scripts/migrate.sh
APP_ENV=production \
HTTP_ADDR=127.0.0.1:18080 \
FRONTEND_ORIGIN=https://your-domain.example \
DATABASE_URL='postgres://geo_app:<password>@localhost:5432/geo?sslmode=disable' \
AI_PROVIDER=mock \
./dist/geopress-api
```

For systemd deployments, keep the binary under `/opt/geopress/geopress-api`, runtime state under `/var/lib/geopress/runtime`, and environment in `/etc/geopress/geopress.env`. Set `GEOPRESS_PROJECT_ROOT=/var/lib/geopress` so browser profiles persist under `/var/lib/geopress/runtime/browser-profiles`.

If browser login or publishing is used outside Docker, the host must provide Node.js, frontend `node_modules` containing Playwright, CJK fonts, a display server, and the checksum-installed fingerprint Chromium artifact. Configure `GEOPRESS_NODE_BIN`, `GEOPRESS_BROWSER_IDENTITY_SECRET`, `GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT`, and `GEOPRESS_BROWSER_HEADLESS=false` explicitly in production.

Optional Docker Compose deployment:

- `docker-compose.yml` now defaults to connecting containers to host PostgreSQL through `host.docker.internal:5432`.
- `api` and `migrate` include `extra_hosts: host.docker.internal:host-gateway` for Linux Docker.
- The local bundled PostgreSQL service is behind the `local-db` profile and should be treated as a development fallback.
- Docker runtime state is persisted in the `geopress-runtime` volume.

## Browser Media Login Notes

Media account binding should use a server-managed browser session and a platform-specific authorization strategy.

QR login flow:

```text
workspace user clicks bind/login -> backend resolves QR browser strategy -> backend opens the platform login page -> frontend displays QR image in WorkflowDrawer -> user scans in the platform app -> backend confirms session -> browser profile is saved -> media account becomes connected
```

Implementation direction:

- Keep legacy QR endpoints as `start browser QR login` and `complete browser QR login` for QR-capable platforms.
- Use `/api/media-accounts/:accountId/auth/start`, `/auth/status`, and `/auth/actions` for strategy-based interactive flows such as Sohu phone/SMS login.
- Strategy resolution lives behind `mediaAuthStrategy`: `qr_browser` supports `qr_login`, and `phone_sms_browser` supports `phone_sms`.
- Store the browser profile under `runtime/browser-profiles/{workspaceId}/{accountId}`.
- Use a Playwright persistent browser context, not a mock login session.
- All Playwright entry points must use `scripts/lib/geopress-browser-runtime.mjs`. The runtime policy owns locale, timezone, screen, viewport, DPR, browser source, headless mode, and the account-level Profile lease; platform scripts must not assemble their own launch args.
- Profile leases are stored beside the Profile as `<profileDir>.geopress-browser-lease`. Login, publish, metadata collection, content reconciliation, smoke tests, and observation tools share the same lease, so only one sensitive browser operation can own an account at a time.
- The backend starts a persistent Chromium context for the workspace/account profile, opens the platform login page, screenshots the visible QR/captcha element when needed, and returns that image data to the frontend.
- The complete step must re-open/read the same persistent browser profile and confirm the platform login state before marking the media account connected.
- Browser login session metadata is stored in `media_account_login_sessions` so the start/complete flow survives handler memory loss. Account credential metadata remains a compatibility fallback.
- Keep the QR login watcher browser alive while the user scans; do not close the browser immediately after taking the QR screenshot.
- Watchers write `geopress-login-state.json` inside the account browser profile. Use it to debug confirmation state, current URL, visible page text, cookie names, captcha screenshots, and action status.
- Interactive watchers read `geopress-login-command.json`; backend actions include a generated `commandId`, and returned state should echo `lastCommandId` so the API does not hand the frontend a stale pre-action state.
- Do not start a second Chromium process against the same persistent profile. If the script reports `profile_in_use`, reuse the active session state or close the owning browser process; do not blindly delete `SingletonLock`.
- For local visual debugging, set `GEOPRESS_BROWSER_HEADLESS=false` before starting the backend so the Playwright browser window is visible.
- If a platform triggers a slider or risk challenge, Playwright should report `manual_intervention_required`; do not try to bypass the challenge. The operator must complete it in the visible browser, then trigger `continue_check`. Production remote operation will need a browser visibility path such as VNC/noVNC before these challenges are ergonomic.

Platform-specific login notes:

- Xiaohongshu uses QR browser login and still must not model or persist dynamic web headers such as `x-s`, `x-s-common`, or `x-t`; those should be generated naturally by the platform page running inside the managed browser.
- NetEase/网易号 uses the shared QR browser login helper through `scripts/netease-browser-login.mjs`.
- NetEase/网易号 can produce a transient cookie-present state that does not survive reopening the creator console. Treat a later creator-console login page as `needs_authorization`/not stable rather than assuming the QR session is connected.
- Toutiao/头条号 uses the shared QR browser login helper through `scripts/toutiao-browser-login.mjs`; the default login URL is `https://mp.toutiao.com/auth/page/login/`.
- Sohu/搜狐号 uses `scripts/sohu-browser-phone-login.mjs`, not the QR helper. It switches to phone login, accepts `submit_phone`, returns `captchaScreenshotData`, accepts `submit_captcha`, requests SMS, accepts `submit_sms_code`, checks agreements, and then confirms login. The script also reports `blank_page` with console/request diagnostics and supports `reload_page` because Sohu CDN static JS/CSS can be blocked by Chrome ORB when the wrong user agent receives HTML 403 responses.

## Browser Media Publish Notes

- Xiaohongshu browser publish execution is represented by `internal/integration/xiaohongshu.BrowserLongArticlePublisher` and `scripts/xiaohongshu-browser-publish.mjs`.
- The workspace console can prepare a platform-specific publish package from a content item and a connected media account.
- Prepared posts contain title, body, hashtags or platform keywords where applicable, copy blocks, checklist, warnings, character count, and prepared time.
- `POST /api/publish/prepare` only creates a side-effect-free preview. It does not create a job or schedule and does not update content state.
- `POST /api/publish-jobs` confirms the preview, freezes the complete publish package snapshot, and optionally creates a one-time system schedule when `scheduledAt` is provided.
- `POST /api/publish-jobs/:jobId/run` executes only the frozen job snapshot and records the returned external URL when available.
- `POST /api/publish-jobs/:jobId/runs` creates a durable `publish_job_runs` attempt from the frozen snapshot and starts asynchronous browser publishing.
- `GET /api/publish-runs/:runId` returns the current run, including terminal status, prepared post, publish result, and error message.
- `GET /api/publish-runs/:runId/events` streams Server-Sent Events for all persisted run node events, then continues with live events until the run reaches a terminal state.
- `POST /api/publish-jobs/:jobId/confirm` lets an operator paste a manually published URL and mark the job/content as published.
- Durable run nodes currently use this ordered execution shape: `prepare_post`, `validate_account`, `start_publish_adapter`, `load_browser_profile`, `check_login_state`, `open_editor`, `fill_content`, `platform_precheck`, `submit_publish`, `capture_result`, `persist_result`, and `schedule_reconcile`.
- Browser script nodes emit JSONL envelopes with `type:"event"` for node progress and `type:"result"` for the final publish result. The Go adapters preserve backward compatibility with the older single JSON result output.
- Frontend publish preparation uses `WorkflowDrawer` as the progress surface. Waiting states render animated ellipsis, running states render loading indicators, terminal success renders a check icon, terminal failure renders a red error icon, and the drawer shows simulated progress while real node events are arriving.
- The Playwright publish worker records `publishOutcome.leftEditor=true` when the page leaves the Xiaohongshu editor/settings surface after clicking publish. The backend treats that signal as successful submission/publish instead of leaving the job as manual pending.
- NetEase, Toutiao, and Sohu browser article publishing use `internal/integration/browserplatform.Publisher` plus `scripts/{platform}-browser-publish.mjs`; they should reuse the saved browser profile instead of calling private web APIs directly.
- The shared browser article publish helper attaches network listeners before the final publish click, stores sanitized publish-response captures under runtime, infers a content `externalId` only from strong observed content ID candidates, and returns `publishIdentity`, `networkCapturePath`, and `networkCandidates` in the Go `PublishResult.RawResponse`. If no strong content ID is observed, keep the publish as submitted and rely on manual confirmation or later content reconciliation.
- Sohu browser publishing uses the same pinned Sohu user agent as login so the creator console JS/CSS is not blocked by Sohu CDN/Chrome ORB behavior.
- Browser publishing keeps the manual confirmation fallback for platform challenges, account relogin, missing strong external content IDs, and future reconciliation gaps.

## Media Matrix Product Notes

The media matrix is the workspace's media account asset and operations control surface, not only an account list. It should answer:

- Which platform accounts the workspace owns or operates.
- Whether each account can currently log in, publish, and refresh metrics.
- Which accounts need operator action.
- How the recent and scheduled publishing workload is distributed.
- How account-level and content-level metrics are changing over time.

Layout direction:

- Use platform tabs as the primary navigation: `总览`, `搜狐号`, `小红书`, `头条号`, `网易号`. Do not duplicate this with a separate top platform filter. Reserve secondary filters for status, account group, owner, date range, and metric freshness.
- `总览` should show all-platform aggregate metrics, platform cards, pending accounts, and recent publish result backflow. It should be scan-first and should not expose every account field.
- Each platform tab should show platform-scoped aggregate metrics, account asset table, account detail, sync action, and publish/content metric rows.
- The minimum page should not include future planning panels, visible-field checklists, or manual snapshot forms. Add those only when the corresponding backend workflow exists.
- Sohu/搜狐号 is the first chain to make concrete because it already has a phone/SMS browser login flow and browser publish adapter. Other platforms should reuse the same product shape and only customize the platform adapter details.

Media account metadata should be modeled in layers:

- Identity: platform, display name, external account ID or handle, homepage URL, avatar URL, introduction, verification status, and account type such as main account, sub-account, test account, creator account, or brand account.
- Ownership and access: workspace, owner, operations group, account group, ownership type such as owned, client-authorized, creator-operated, or agency-operated, login method, authorization status, and capability summary such as article publishing, image/text publishing, scheduling, and metric reading.
- Positioning: account persona, content positioning, target audience, categories, suitable content types, compliance notes, prohibited topics, and account objective.
- Operational state: health status, last login check time, last profile sync time, last metric sync time, recent publish time, next scheduled action, warning reason, and operator notes.
- Metric provenance: source type, captured time, freshness status, and whether the value came from manual entry, browser-assisted page reading, browser-context request, official API, or publish-result backflow.
- Platform-specific fields should live in typed `platformMetadata` or JSON metadata until the field becomes cross-platform. Examples include Sohu masked phone and backend IDs, Xiaohongshu profile/handle fields, Toutiao account benefits, and NetEase account identifiers.

Metrics should be snapshot-based:

- Store account metric snapshots for follower count, following count when visible, content count, total reads/views, likes, comments, favorites/shares when visible, engagement rate, captured time, and data source.
- Store content metric snapshots for each successfully published task: external content ID, external URL, publish job ID, read/view count, like count, comment count, share/favorite/click counts when visible, captured time, and data source.
- Do not require real-time metric collection. Scheduled refresh is enough for the first product version.
- Keep historical snapshots and let the service compute totals, trends, deltas, stale-data flags, and platform summaries. Do not only store the latest computed total because that loses trend and auditability.
- Use staged refresh windows for published content, such as 1 hour, 6 hours, 24 hours, 3 days, 7 days, 14 days, and 30 days after publish. After the stable window, stop frequent refresh unless an operator requests manual sync.
- Avoid crawling every historical work on every run. Refresh recently published tracked content, stale accounts, and operator-selected accounts first.

Collection strategy:

- Prefer official APIs only when the platform clearly provides the needed account and content metrics for the workspace's authorization scope.
- The baseline implementation should be browser-assisted and based on the same server-managed persistent Playwright profile used for login and publishing.
- Direct browser-context requests can be used inside a platform adapter when they are observed to be stable and share the logged-in browser state, but they should have a fallback to visible page reading or manual snapshot entry.
- Do not build the product around private reverse-engineered web APIs as the primary contract. Logged-in cookies may make some requests work, but private endpoints often depend on dynamic headers, signatures, CSRF tokens, risk controls, and page version changes.
- If a platform shows slider verification, risk review, or manual confirmation, the adapter should report `manual_intervention_required`; operators complete the challenge in the visible browser and then continue the sync.
- For a new platform or a new data surface, first run `scripts/browser-platform-metadata-probe.mjs` against the existing persistent profile and archive screenshots plus sanitized `network-capture.json` under `runtime/<platform>-metadata-probe/...`. Do not implement selectors or endpoint parsing from search results or guesses.
- When a browser page is blank, collect screenshot, page text, console messages, and failed requests before changing selectors. A blank page may be a platform/CDN resource issue rather than a login or selector issue.

Planned backend model alignment:

- `media_accounts`: account master data, authorization state, platform metadata, operations metadata, and capability summary.
- `media_account_metric_snapshots`: account-level metric snapshots and provenance.
- `content_metrics`: content-level metric snapshots tied to `publish_jobs` and external content IDs. This is the current project entity for per-published-content metrics; do not add a duplicate `publish_job_metrics` table unless the existing table can no longer express the product contract.
- `media_account_sync_jobs`: scheduled and manual sync attempts, status, error reason, capture source, and next retry time.
- `media_account_login_sessions`: browser login session state and persisted browser profile metadata.

## AI Generation Implementation Notes

- `internal/ai` defines the generation provider interface, OCR provider interface, embedding provider interface, runtime configuration, prompt contracts, writing skill selection, mock provider, OpenAI-compatible provider, and Gemini embedding provider.
- `internal/knowledge` owns workspace knowledge asset extraction, OCR handoff, text cleanup, deterministic chunking, and chunk search text construction.
- Workspace generation retrieves scoped knowledge chunks, selects a system-controlled writing skill and publish format, builds a structured prompt, validates structured output, saves a draft, and records generation metadata.
- Generation is a configurable multi-stage pipeline: input analysis, knowledge retrieval, content plan, draft generation, quality check, optional rewrite rounds, and draft persistence.
- Pipeline settings can differ between free and VIP subscription tiers through the platform admin AI configuration.
- The tenant user supplies keywords, selected knowledge bases, and content type; system templates own the output contract and prompt boundaries.
- Generation responses include a trace drawer payload for the tenant UI.
- Formatting generation keywords uses a dedicated formatter prompt boundary. The model is asked to return structured markdown that improves prompt clarity without fabricating facts or overriding system-selected content type/output rules.
- Knowledge asset AI enhancement reuses the formatter capability asynchronously after baseline extraction/chunking. The default path always performs code-based chunking first; AI enhancement is an optional VIP feature and exposes progress/status through the asset and processing task records.
- Knowledge asset AI enhancement can trigger chunk embedding rebuild after enhanced chunks replace baseline chunks. Ordinary upload remains cheap and deterministic: no automatic embeddings unless the user explicitly requests AI enhancement or an embedding rebuild.
- AI vision OCR is represented by `ai.OCRProvider`. `NewOCRProvider` currently returns the OpenAI-compatible provider only when `AI_PROVIDER=openai`; otherwise OCR is unavailable. PDF/image OCR is gated by active VIP status and fails parsing for non-VIP users or unconfigured providers.
- Text embeddings are represented by `ai.EmbeddingProvider`. `NewEmbeddingProvider` supports OpenAI-compatible `/embeddings` and Gemini `embedContent`; generation through the Responses/inference endpoint is not used for embeddings.
- Embedding token usage is recorded as AI token usage events for query embedding and chunk embedding rebuilds.
- AI token usage is persisted to `generation_requests` and `ai_token_usage_events`; user monthly token usage totals are updated after successful generation.
- Campaign Agent prompts are provider-backed contracts under `internal/ai`: goal brief generation/validation, knowledge retrieval planning/context explanation, and content plan generation. These prompts require strict JSON output and are normalized/validated before persistence.
- Admin AI configuration is exposed in the platform admin and persisted to `system_settings`; provider API keys are stored in `system_secrets` and are not echoed back. On startup, environment values seed missing database configuration and persisted configuration becomes the runtime source.
- PostgreSQL persistence is used for generated contents, generation requests, knowledge bases, knowledge assets, knowledge chunks, knowledge processing tasks, media accounts, contents, schedules, and publish jobs.

## Campaign Agent Workflow Notes

Campaign creation is modeled as a controlled Agent workflow, not free-form chat. The Agent window is only the interaction surface; the backend workflow state determines which user actions are legal.

Current workflow definition:

```text
goal_intake -> goal_brief -> knowledge_context_selection -> account_resource_selection -> content_plan -> content_materialization -> content_generation -> publish_plan -> completed
```

State model:

- `agent_sessions`: user-facing Agent session state, active workflow pointer, current node key, allowed actions, and window state.
- `agent_messages`: durable conversation messages, artifacts, system notices, and action records shown in the Agent window.
- `campaign_workflows`: durable workflow instance with objective, automation mode, current node, structured brief, and optional materialized campaign ID.
- `campaign_workflow_nodes`: node lifecycle, inputs, outputs, errors, and whether user action is required.
- `campaign_workflow_actions`: audit trail for user, AI, and system actions, including generation request IDs.
- `campaign_workflow_artifacts`: versioned node outputs such as goal brief, knowledge context, account resource recommendation, content plan, content materialization result, generated content result, publish plan draft, and publish materialization result.

Behavioral rules:

- The Agent should only expose actions allowed by the current backend node. Do not let the UI submit arbitrary free-form actions once the workflow has started.
- Hide/minimize changes only `agent_sessions.window_state`; it must not cancel or discard the workflow.
- Cancel/discard is explicit and terminal. The UI must confirm before discarding and should close the Agent panel after success.
- Goal brief artifacts are editable by the user, but edited briefs go through AI validation before the node is accepted.
- Knowledge context and account resource nodes read system facts through backend-owned workspace-scoped retrieval. The LLM explains and recommends; it does not own tenant isolation or raw database access.
- Content planning creates executable task plans only. Actual content drafts, schedules, publish jobs, and browser publishing stay in later explicit workflow steps.
- Content materialization persists a planned campaign, topics, and calendar items atomically through `SaveCampaignWorkflowContentMaterialization`; it must not create final content drafts, publish schedules, publish jobs, or external platform actions.
- Content generation may create real `contents` draft records, but the workflow remains `waiting_user` with a `campaign_content_generation` artifact until the user confirms. Confirmation is the point where generated contents are bound to campaign calendar items.
- Publish planning is deterministic/system-owned. It builds a `campaign_publish_plan` artifact from calendar rows that already have confirmed content, account, approval, and timing readiness. It may return blocked draft rows instead of failing when rows are not ready.
- Publish plan confirmation is the scheduling boundary: it creates enabled `publish_schedules`, queued `publish_jobs`, updates calendar rows to scheduled, accepts the publish-plan artifact, writes a publish-materialization artifact, and marks the Agent session/workflow completed.
- If content generation has no eligible calendar items, the node is put back into pending/retryable state with an error message instead of trapping the user in a running state.

## Knowledge RAG And Embedding Notes

- Tenant RAG uses `knowledge_assets` as durable source assets and `knowledge_chunks` as retrieval units. `knowledge_bases` classify assets and constrain retrieval.
- `knowledge_chunks.embedding` is stored in PostgreSQL `pgvector`; chunk rows also keep `embedding_status`, provider, model, dimensions, and error text.
- Valid embedding statuses are `disabled`, `pending`, `processing`, `ready`, `failed`, and `skipped`. The default is `disabled`.
- `POST /api/knowledge-bases/:baseId/embeddings/rebuild` rebuilds embeddings for ready chunks in a base using the configured `EmbeddingProvider`.
- Campaign knowledge scan first builds a model-generated retrieval plan, then the backend performs vector search inside the workspace boundary when embeddings are usable. Keyword matching is used as fallback and as supplementary evidence for chunks that do not have ready embeddings.
- Retrieval candidates include index coverage so the UI can distinguish vector-ready evidence, keyword-only evidence, failed embeddings, and total chunks.
- Scan confidence is computed by backend heuristics from vector quality, keyword quality, brief coverage, evidence depth, and penalties. The UI should display the resulting recommendation instead of asking the user to manually edit many retrieved chunks.

## System Configuration Notes

- Runtime AI configuration is stored as a typed JSON setting under `system_settings`.
- Provider secrets such as OpenAI-compatible API keys are stored separately in `system_secrets`.
- Environment variables remain useful for bootstrap and local fallback, but administrator changes should go through the platform admin UI and persist to the database.
- Use dedicated system configuration helpers under `internal/systemconfig` instead of scattering direct env reads through handlers.

## Registration And Subscription Notes

- Registration creates a global user, a personal workspace, and an owner membership.
- A newly registered user has `onboardingCompleted=false` and is routed to the workspace onboarding page before the normal console.
- Onboarding saves the selected industry and selected tones to the initial workspace.
- Onboarding subscription selection writes `users.subscription_plan_id`, `subscription_tier`, status, current period, and monthly AI token budget.
- The VIP plan is seeded as `price_cents=10000`, `currency=USD`, and `monthly_token_budget_cents=10000`.
- Skipping subscription selection keeps the user on the free plan with zero monthly AI token budget.

## Database Guidance

Use a dedicated application database user instead of the PostgreSQL superuser.

Recommended names:

- Database: `geo`
- Application role: `geo_app`

Recommended connection format:

```bash
DATABASE_URL='postgres://geo_app:<password>@localhost:5432/geo?sslmode=disable'
```

Run migrations:

```bash
DATABASE_URL='postgres://geo_app:<password>@localhost:5432/geo?sslmode=disable' ./scripts/migrate.sh
```

If `CREATE EXTENSION vector` requires elevated privileges, create the extension once with a PostgreSQL admin account, then run application migrations with the lower-privilege application role.

Tenant knowledge assets use `knowledge_assets`, `knowledge_asset_bases`, `knowledge_chunks`, and `knowledge_processing_tasks`. The legacy workspace `knowledge_items` tables remain in early migrations and compatibility/migration helpers, while new workspace product behavior should use the asset/chunk model. Platform-admin marketplace resources continue to use `platform_knowledge_bases` and `platform_knowledge_items`.

For Docker containers connecting to host PostgreSQL, the host PostgreSQL service must listen on the Docker gateway address and `pg_hba.conf` must allow the active Docker bridge subnet for `geo_app`. Common local subnets include `172.17.0.0/16` and Compose-created networks such as `172.18.0.0/16`.

## AI Implementation Plan

Use RAG + writing skill templates + structured output first. Do not start with fine-tuning.

Recommended flow:

```text
keywords -> selected knowledge bases -> retrieve relevant knowledge asset chunks -> select WritingSkill -> build prompt -> call AIProvider -> validate structured output -> save draft -> review/edit -> schedule publish
```

Implementation notes:

- Tenant knowledge should stay in the database and be retrieved at generation time.
- Do not send the entire knowledge base or full knowledge asset to the model.
- Workspace tenant content should use `knowledge_assets` as the durable asset entity and `knowledge_chunks` as the retrieval entity. `knowledge_items` is legacy compatibility/migration data for the workspace path and should not be extended for new tenant workflows.
- Knowledge bases classify assets and constrain retrieval scope. Assets may belong to multiple bases; generation should retrieve TopK chunks by workspace, selected knowledge bases, keywords, content type, enabled state, ready status, and non-trashed asset state.
- Store chunk embeddings in PostgreSQL via `pgvector` as semantic retrieval is expanded. The schema includes vector support, but retrieval behavior should remain correct with lexical scoring until embedding generation/ranking is fully wired.
- Keep the backend `AIProvider` interface for generation and the separate `OCRProvider` interface for document/image text extraction.
- Add `WritingSkill` records for article styles and output contracts.
- Use structured JSON output for title, summary, body, keywords, sections, used knowledge IDs, and warnings.
- Save every generation request with prompt version, skill version, provider, model, token/cost metadata, retrieved knowledge IDs, raw output, parsed output, and errors.
- AI output must become a `draft`; do not auto-publish model output.
- Fine-tuning is a later optimization for stable tone/format after enough approved examples exist. Do not use fine-tuning to store tenant-specific knowledge.

## Frontend Boundaries

- `frontend/src/App.tsx` is the tenant workspace console orchestration layer: authentication state, workspace fetch, active view routing, dialogs, AI Thinking overlay, floating assistant action wiring, and workspace tour wiring.
- Production frontend assets are built by Vite and embedded in the Go backend under `backend/internal/web/dist`; do not add a separate production frontend server unless explicitly changing deployment strategy.
- Tenant workspace feature code lives under `frontend/src/features/workspace/`.
- The workspace layout shell lives under `frontend/src/components/layout/`. Keep layout concerns such as side navigation, top shortcut placement, center content, and right context rail there instead of spreading shell structure across feature pages.
- Shared workspace UI lives under `frontend/src/components/`, including `AIThinkingOverlay`, `aiThinkingModel`, `workflowModel`, `WorkflowDrawer`, `OnboardingTour`, `common`, `dataTables`, `assistant`, and `layout`.
- `WorkflowDrawer` is the generic right-side step-progress surface for long-running server work. `AIThinkingOverlay` should stay a thin adapter over it, and media login flows should render QR, captcha, phone, and SMS controls inside this drawer instead of blocking the page with a large modal.
- Floating AI assistant code lives under `frontend/src/components/assistant/`. Keep it pluggable: use typed action descriptors, action callback maps, and replaceable persona assets; do not let assistant presentation components call workspace APIs directly.
- Floating Agent conversation overlay code lives under `frontend/src/components/agent/`. Keep it generic: modal/surface behavior, message layout, hide/cancel controls, and transition behavior belong here, while business-specific blocks remain in feature modules.
- Campaign Agent UI code lives under `frontend/src/features/workspace/campaigns/agent/`. It owns campaign-specific state adaptation, API calls, action enablement, and artifact blocks for brief, knowledge context, account resources, content plan, and materialization.
- Campaign Agent blocks should render structured artifacts as selectable/readable product UI, not as raw JSON. Brief blocks can be edited; knowledge/account/content-plan blocks should primarily show system facts, confidence, recommendations, and the allowed continue/regenerate/materialize actions.
- The Campaign Agent conversation should append generated artifacts to the message list once, not recall old structured fields again on later nodes unless the backend returns a new artifact message for that node.
- The campaign workbench must keep a single primary AI entry: `AI 创建战役` opens the Agent conversation. Do not reintroduce a separate page-level AI plan generator as an independent user path. Manual tabs are recovery/editing surfaces over the same campaign/topic/calendar/content/schedule entities.
- Campaign workbench overview should expose workflow progress from brief through publish plan and map each node to visible durable entities: campaign, topics, calendar items, generated contents, schedules, and jobs. Users should be able to recover from the list/tabs without relying on in-memory Agent state.
- Campaign content and publish tabs operate on campaign calendar items. Content generation confirmation binds `contentId` to a calendar item; publish plan confirmation binds `publishScheduleId` and `publishJobId` to a calendar item.
- Campaign page dialogs live under `frontend/src/features/workspace/campaigns/dialogs/`; keep detail/publish-link dialogs out of the main workbench container.
- `frontend/src/components/common.tsx` owns shared product primitives such as `ProductSurface`, `HighlightedActionButton`, `VIPFeatureButton`, `MetricCard`, `Section`, `InfoRow`, dialog wrappers, and select helpers. Prefer extending these primitives before adding page-local visual duplicates.
- `frontend/src/components/surfaceStyles.ts` owns reusable selected-surface treatments such as `selectedSurfaceSx`. Use it for selectable knowledge base/package cards instead of stacking page-local selected CSS.
- `frontend/src/theme.ts` owns product-level MUI theme tokens, dimensional shadows, component overrides, shared surface colors, the `ThemePreference` type, and `createAppTheme`. Theme preference is changed from the personal settings entry in the top shortcut area and persisted in localStorage.
- Workspace knowledge UI must use knowledge bases as classification/retrieval scopes and knowledge assets as content items. Knowledge base cards support selection styling, remove/trash controls, and drag-to-trash with a bottom overlay and confirmation. The selected base scopes the asset list.
- `KnowledgeAssetsTable` owns the workspace asset list behaviors: selection, open detail, assign/move selected assets to a knowledge base, remove from selected base, batch remove, move to trash, retry parsing/chunking, view chunks, apply AI enhancement, and progress/status chips for extraction, embedding, and AI enhancement.
- Knowledge asset operation columns should remain compact: remove redundant "view asset detail" and "view prompt" actions from the table, keep "查看知识片段" as the primary inspect action, show "重试" only for failed assets, and use `VIPFeatureButton` for AI enhancement instead of reimplementing the VIP style.
- Trash and personal settings belong in the top shortcut area, not the left navigation. Trash supports knowledge bases and assets, restore, permanent delete, and expired item purge messaging.
- `VIPFeatureButton` is the standard component for VIP-only feature actions such as knowledge asset AI enhancement. It should keep the `frontend/src/assets/vip-gold.png` background, gold border, looping sweep highlight, hover tooltip support, disabled state, and selected pressed-shadow state. Do not reimplement this style page-locally.
- `frontend/src/features/workspace/productPages.tsx` owns productized tenant workspace pages for media account matrix, campaigns, creator collaboration, skill package marketplace, and brand compliance/reporting. Keep tenant operator workflows here unless a feature clearly belongs to the platform admin.
- Product pages should stay operational rather than promotional: overview and module pages should surface next actions, filters, status legends, data-gap diagnosis, and empty/error states. Media matrix, creators, skill packages, and brand compliance should use existing workspace entities and API responses instead of mock-only panels.
- Media account binding UI lives in workspace dialogs. QR and phone/SMS login should share the same workflow drawer model, while account creation, platform selection, and start buttons can remain in the modal.
- `frontend/src/admin/AdminConsole.tsx` is the platform management backend.
- The registration page is a simple login/register card; successful registration routes to the onboarding workflow when `user.onboardingCompleted` is false.
- The onboarding workflow is three steps: industry, writing tone, subscription plan. The subscription step can be skipped.
- The workspace onboarding tour is separate from account onboarding. It is a reusable overlay/highlight teaching component that targets `data-tour-id` anchors and stores completion in localStorage.
- Keep tenant workflows out of the platform admin unless they are system/operator views.
- Keep global platform configuration, users, workspace/member inspection, channel definitions, and audit resources in the platform admin.
- Use MUI components and existing theme conventions.
- Build new product UI as reusable, typed, replaceable components. Prefer slots, typed registries, small adapters, and explicit callbacks for extension points; avoid one-off duplicated card/button/surface styling.
- Keep data loading and mutations in feature containers or existing API clients. Presentational components should receive view models, state, and callbacks rather than importing workspace API functions directly.
- Use generated raster assets only when the task truly needs bitmap visuals. For future assistant/IP assets, place final project-bound images under `frontend/src/assets/` and reference them from the persona contract; do not leave referenced assets in temporary image-generation directories.
- Use `react-admin` resources and `frontend/src/admin/dataProvider.ts` for admin CRUD/list behavior.

## Backend Boundaries

- Current handlers maintain in-memory snapshots loaded from PostgreSQL and write changes through database helper methods. This is a temporary structure for skeleton speed.
- Workspace tenant knowledge writes should target knowledge bases, knowledge assets, knowledge chunks, and knowledge processing tasks. Do not add new workspace behavior to the legacy `knowledge_items` route/model path.
- `internal/knowledge` owns file type detection, extraction, OCR handoff, text cleanup, deterministic chunking, and chunk search text construction. HTTP handlers should orchestrate persistence, authorization, subscription gating, and task status updates around that package instead of duplicating parsing logic.
- Knowledge asset upload must persist the original source bytes before processing so retry can rebuild chunks from `source_data`. Retry should clear old chunks, create a processing task, rerun extraction/chunking, and only require restore first if the asset is trashed.
- Baseline knowledge upload should not call embedding providers. Embedding calls belong to explicit embedding rebuilds, AI enhancement replacement, or query embedding for retrieval.
- Knowledge embedding rebuilds should update chunk embedding status/provider/model/dimensions and record task state. Provider failures should produce safe task/chunk errors without leaking provider keys.
- Knowledge base and knowledge asset trash is soft-delete first with a 30-day recovery window. Permanent delete APIs should be explicit; expired purge should remove only expired trashed resources.
- AI enhancement for knowledge assets should remain asynchronous behind the handler-managed worker/queue until a dedicated queue package is introduced. Baseline extraction and deterministic chunking must be available without AI enhancement.
- Knowledge asset retry and AI enhancement are separate operations. Retry is a failed parsing/chunking recovery path and should only be offered when the asset status is failed; AI enhancement is a later opt-in refinement path for assets that have usable baseline chunks but were not enhanced when created.
- OCR for image/PDF assets should go through `ai.OCRProvider` via the `internal/knowledge` OCR adapter. The current concrete OCR path is OpenAI-compatible AI vision/document extraction and is gated by active VIP subscription.
- Campaign Agent workflow persistence belongs to `internal/database/campaign_workflows.go` and `agent_sessions.go`. Multi-row workflow state changes should stay atomic in the database helper rather than being saved piecemeal from handlers.
- Campaign Agent workflow handlers may orchestrate node transitions while the project is still handler-centric, but tenant facts must be read by backend code with workspace/user context before they are given to the model for explanation.
- Agent session allowed actions are a backend contract. Frontend controls should mirror `allowedActions`, but backend handlers must still reject actions that are illegal for the current node.
- Campaign content materialization should only create campaign, topic, and calendar skeletons from an accepted content plan. It must not create final content drafts, publish schedules, publish jobs, or external platform actions.
- Campaign content generation creates draft content through the normal generation path and records attribution metadata that links generated content back to the workflow, campaign, calendar item, topic, knowledge bases, and optional skill package.
- Campaign content generation confirmation must re-read latest calendar rows and reject stale confirmations when a calendar item already has content, publish links, terminal status, or missing generated content.
- Campaign publish plan generation should tolerate incomplete calendar rows by returning blocked draft rows with blocker reasons; it should not create schedules or jobs until the confirmation endpoint succeeds.
- Campaign publish plan confirmation must validate latest calendar item content, approval state, media account scope, campaign/channel scope, and publish time bounds before creating schedules/jobs and updating calendar rows.
- Media account authentication should go through `mediaAuthStrategy` instead of platform-specific conditionals in handlers. Add new authorization styles by implementing a strategy and declaring platform `authorizationMethods`/capability modes.
- QR-capable platforms may use the shared `scripts/lib/geopress-browser-login.mjs` helper. Non-QR platforms should own a platform-specific interactive script that reports structured state and supported actions through `browserplatform.InteractiveLoginState`.
- Browser profile locking must be handled as an account/session concern. Reuse an active profile state when possible, and only clean profile locks after confirming no Chromium process owns the profile.
- `internal/web` owns embedded frontend static serving. Register API routes before `web.Register(router)` so `/api/*` remains backend-only and all other unknown routes can fall back to the SPA.
- Next persistence step should introduce `internal/repository` and `internal/service`.
- Repository methods must always receive workspace/tenant context for tenant-scoped resources.
- Admin-only operations must check platform-admin authorization.
- Do not let ordinary workspace users mutate global media platform definitions.

Recommended future backend layout:

```text
internal/repository
internal/service
internal/ai
internal/queue
internal/integration
```

## Security Notes

- Do not use the PostgreSQL `postgres` superuser as the application connection user.
- Do not commit real passwords, API keys, provider tokens, or media account credentials.
- Store media account credentials encrypted before persistence work starts.
- Keep AI provider keys in environment variables.
- Treat tenant knowledge base content as private data.

## Current Known Limitations

- Handler-level persistence should be refactored into repository/service layers.
- Login uses bcrypt password checks and session tokens, but full password reset, email verification, logout, and session revocation are not implemented yet.
- Payment collection is not implemented; subscription selection updates the plan and AI token budget directly.
- Knowledge chunks and pgvector schema exist, but full embedding generation, vector ranking, and hybrid semantic retrieval are still incomplete.
- PDF/image OCR only has the OpenAI-compatible AI vision/document strategy. The mock provider does not fake OCR, and non-VIP or unconfigured OCR uploads will persist the asset but fail parsing.
- OCR token/cost metadata is stored on knowledge asset metadata when available, but OCR usage is not yet folded into `ai_token_usage_events` and monthly token accounting.
- Knowledge asset AI enhancement uses an in-process async worker/queue; Redis or another durable queue is still recommended for production-grade retries, worker recovery, and rate limits.
- Publish execution has durable run/event visibility and browser-based paths for Xiaohongshu, NetEase, Toutiao, and Sohu. Redis-backed worker queues, retry orchestration, and full external result reconciliation are still recommended production hardening items.
- Sohu phone/SMS login can detect slider or risk-control interruptions, but fully remote manual resolution still needs a visible browser delivery mechanism such as VNC/noVNC in production.
- Admin delete operations are not implemented yet.
- Bundle size is larger after adding `react-admin`; code splitting can be added later.
