1. [T01] Make the media-matrix surface platform-driven and establish a modular feature boundary.
   Replace the hard-coded platform union and positional fallback with enabled media-platform definitions, wire the existing account-binding workflow into the matrix entry point, and move matrix presentation behind a focused feature contract that can accept later operational sections without growing `productPages.tsx`. Preserve the current overview, platform tabs, account filters, authorization, sync, loading, empty, and error behavior while ensuring an unknown enabled platform is represented by its own identity rather than misclassified.

2. [T02] Turn media-account sync jobs into a durable executable workflow.
   Introduce an explicit sync-job state machine, bounded retry and lease semantics, a platform collector registry over the existing Xiaohongshu, Toutiao, and Sohu metadata adapters, and an API-process worker lifecycle that claims queued work without tying execution to the request context. Keep unsupported platform or sync-type outcomes explicit, preserve tenant and profile isolation, write account/content results transactionally, and expose retry provenance and terminal summaries through the existing job contract and tests.

3. [T03] Deliver historical account and content metric queries with complete metric presentation.
   Extend matrix read contracts with bounded date ranges, platform/account/content filters, cursor or bounded pagination, account snapshot series, and normalized exposure, view, like, comment, share, favorite, click, and engagement fields while retaining sanitized platform-specific evidence. Add account and content trend/drill-down views that consume historical snapshots instead of only the latest row, and keep no-data, stale-data, and partial-platform states explicit.

4. [T04] Add account topology, ownership assignment, bulk operations, and auditability.
   Model brand, region, store, employee, creator, and other account relationships through workspace-scoped parent/group/role and responsible-member assignments, then provide guarded bulk group, owner, sync-enable, sync-request, and pause operations. Record operator, before/after state, target set, and outcome in audit records; do not bulk-authorize credentials or bypass per-account interactive login requirements.

5. [T05] Integrate publish workload and recovery actions into the matrix control plane.
   Present each account's queued, scheduled, running, manual-handoff, failed, and sent work together with content variants and recent publish results, while keeping Create and Publish as the owners of editing and scheduling. Matrix actions should navigate to or invoke existing publish preparation, run, retry, confirmation, and detail workflows rather than duplicating their business rules.

6. [T06] Establish durable matrix health alerts and an operator resolution loop.
   Persist deduplicated alerts for login expiry, account health changes, stale metrics, sync exhaustion, abnormal follower movement, and publish failures, with severity, evidence, first/last observation, acknowledgement, assignment, resolution, and recurrence semantics. Evaluate alerts from durable account, snapshot, sync, and publish state, expose inbox/filter/detail actions, and avoid treating missing data as a negative business event without sufficient evidence.

7. [T07] Add cross-platform analysis, ranking, export, and matrix reporting.
   Provide comparable account, platform, group, role, region, and owner aggregates over explicit time windows, including growth deltas, content performance, freshness coverage, and confidence-aware rankings. Support tenant-scoped CSV export plus saved weekly/monthly/brand report definitions and generated report snapshots, while keeping raw platform metrics available when normalization is not semantically comparable.

8. [T08] Add a normalized comments and private-message inbox with connector boundaries.
   Persist conversations, participants, messages, comments, unread state, assignments, tags, and reply provenance behind platform connector capabilities, with manual/imported evidence available where a platform connector is not yet observed. Deliver a unified inbox with account/platform/status filters and guarded reply actions, and keep credentials and dynamic platform headers outside message storage and logs.

9. [T09] Convert eligible interactions into a tenant-scoped lead workflow.
   Let operators create or idempotently derive leads from inbox messages, comments, forms, or attributed link events, then assign owners and track stages, follow-ups, value, source, consent/contact constraints, and conversion evidence. Preserve the immutable source lineage back to platform, account, interaction, content, publish job, and campaign without turning all engagement into a lead automatically.

10. [T10] Connect revenue, cost, ROI, and creator-commercial evidence to matrix performance.
   Add normalized revenue and cost events for advertising, commerce, lead value, campaign spend, and operator-entered adjustments, and join existing creator orders, deliverables, publication proofs, and settlements to account/content/campaign performance. Expose confidence-aware revenue, cost, and ROI summaries without inventing attribution where platform or conversion evidence is missing.

11. [T11] Add hotspot, competitor, and benchmark observation as a separate matrix intelligence capability.
   Model watchlists and timestamped observations for public trends, competitor accounts, competitor content, and industry benchmarks with source, capture method, freshness, and confidence, using platform adapters or operator imports rather than coupling observations to owned-account credentials. Provide comparison and opportunity views that can inform Campaign/Create while keeping competitive observations distinct from owned-account operational metrics.
