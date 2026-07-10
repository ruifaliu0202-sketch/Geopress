1. [T01] Correct generation-plan visibility, result handoff, and channel format contracts.
   Make the accepted run expose the effective subscription tier and immutable pipeline plan so the live drawer never labels unknown state as Free, and hand the terminal content artifact into the shared draft detail surface immediately after persistence. Separate Xiaohongshu long-article and image-note creation contracts, including honest automatic-versus-manual publishing capability, so the selected format changes generation and validation behavior instead of only changing a UI label.

2. [T02] Persist content generation runs and ordered events as durable workspace resources.
   Add tenant-scoped run and event models, PostgreSQL schema, repository operations, and handler integration so run snapshots and event replay survive process restarts. Preserve in-memory test mode while making PostgreSQL the production source of truth, with explicit lifecycle states, immutable request/plan snapshots, ordered events, terminal content linkage, and safe recovery of interrupted work.

3. [T03] Add idempotent creation, resumable SSE consumption, and cancellation semantics.
   Prevent retries from creating duplicate runs or draft contents by defining a workspace/user-scoped idempotency contract and returning the existing run for repeated accepted requests. Support event resumption from the last acknowledged event and a legal queued/running-to-canceled transition that propagates cancellation to execution, persists a terminal event, and leaves terminal runs immutable.

4. [T04] Introduce master content and first-class channel variants without breaking existing contents.
   Keep `contents` as the canonical fact-bearing draft and add tenant-scoped variants that own platform, publish format, optional account voice, channel-ready copy, status, and generation provenance. Provide stable list/detail/create contracts and compatibility behavior so existing manual content, campaigns, schedules, and publish preparation continue to work while new flows can address a specific variant.

5. [T05] Extend creation into a multi-channel variant workflow and reusable review surface.
   Let users select one or more channel/format/account targets, generate or materialize variants from the accepted master draft, and inspect them alongside the canonical content using existing Composer and content-detail patterns. Keep system-derived capability constraints separate from user-selected targets, expose loading/empty/error/manual-handoff states, and avoid copying one platform body blindly across all targets.

6. [T06] Materialize idempotent multi-account batch schedules and publish jobs from variants.
   Add a transactional batch command that validates workspace ownership, variant-platform compatibility, connected account readiness, publishing capability, and requested times before creating one schedule/job pair per target. Return per-target outcomes for recoverable conflicts, preserve existing single-target APIs, and expose a workspace action that lets operators review targets before queueing them.

7. [T07] Build an attributed creation-performance read model across publishing and metrics.
   Connect generation requests, retrieved knowledge chunks, skill package versions, master contents, variants, media accounts, publish jobs/results, and content metrics into a tenant-scoped insight model. Produce evidence-backed aggregates with data-freshness and minimum-sample diagnostics so downstream recommendations do not treat missing or stale measurements as negative performance.

8. [T08] Feed attributed performance insights into subsequent creation decisions.
   Make generation optionally consume the workspace insight model as bounded system-owned context, record the selected evidence in generation provenance and trace output, and surface concise recommendations in the creation experience. Preserve factual and tenant boundaries, avoid self-reinforcing low-sample recommendations, and keep the workflow functional when no trustworthy feedback data exists.
