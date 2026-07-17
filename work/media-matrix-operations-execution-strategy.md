# Media Matrix Operations Execution Strategy

## Ownership

The root agent owns the approved plan, canonical progress ledger, worktree creation, task assignment, review, integration, conflict resolution, broad validation, and cleanup. Implementation agents own only their assigned node, must commit cohesive changes in their branch, and must not merge, rebase, reset, or change unrelated files.

## Dependency Waves

| Wave | Nodes | Worktree / Branch | Assignment | Integration gate |
| --- | --- | --- | --- | --- |
| Core | T01 -> T02 -> T03 | `/home/ruifa/Project/Geopress-matrix-core` / `plan/media-matrix-core` | One continuity agent, one node per turn | Root accepts each node; merge the serial branch after T03 |
| Operations | T04 -> T05 -> T06 -> T07 | `/home/ruifa/Project/Geopress-matrix-ops` / `plan/media-matrix-ops` | One continuity agent, one node per turn | Starts from integrated core; merge after T07 |
| Growth A | T08 -> T09 | `/home/ruifa/Project/Geopress-matrix-engagement` / `plan/media-matrix-engagement` | Engagement agent | Starts from integrated P1; merge before lead verification |
| Growth B | T10 | `/home/ruifa/Project/Geopress-matrix-commercial` / `plan/media-matrix-commercial` | Commercial agent | Independent after P1, root integrates after review |
| Growth C | T11 | `/home/ruifa/Project/Geopress-matrix-intelligence` / `plan/media-matrix-intelligence` | Intelligence agent | Independent after P1, root integrates after review |

## Contract And Migration Allocation

- T02 owns migration `0034` for sync execution leases/retries.
- T03 owns migration `0035` for stable historical metric pagination indexes.
- T04 owns migration `0036` for topology, assignments, and bulk-operation audit evidence.
- T06 owns migration `0037` for matrix alerts.
- T07 owns migration `0038` for saved matrix reports.
- T08 owns migration `0039` for engagement inbox storage.
- T09 owns migration `0040` for leads and follow-ups.
- T10 owns migration `0041` for commercial metric events.
- T11 owns migration `0042` for watchlists and intelligence observations.

## P1 Integration Gates

- T04 must introduce workspace-role mutation guards and normalized account assignment history with `effective_from` / `effective_to`. T07 must join metrics to the assignment effective at the metric time; if only current assignments are available, responses must declare `dimensionBasis=current_assignment_at_evaluated_at`.
- T04 bulk authorization remains out of scope. Credential, QR, SMS, and browser-profile binding stay single-account workflows; bulk sync requests reuse T02 enqueue/idempotency semantics.
- T05 owns only matrix publish workload reads and shared UI orchestration. Prepare, run/retry, manual confirmation, and package validation remain Publish-owned APIs. Manual confirmation must be state-guarded and idempotent before Matrix exposes it.
- T06 treats unsupported, never-collected, and semantically unavailable metrics as indeterminate rather than unhealthy. Account health signals must preserve an active publish-risk restriction across unrelated profile syncs.
- T07 derives deltas only from comparable observed endpoints, selects one latest cumulative content point per publication before aggregation, keeps exposure and view separate, and never averages engagement rates with different bases.
- Matrix CSV export uses structured encoding, prevents spreadsheet formula injection, and excludes credentials, sessions, dynamic headers, and full raw evidence.

Parallel growth branches must place feature-specific Go models, repositories, handlers, frontend API/types, and UI under focused files or packages. Central router, workspace snapshot, navigation, and matrix registry edits must remain minimal so the root can integrate them deliberately.

## Acceptance

Each node includes its migration, contracts, backend behavior, frontend behavior, tests, and relevant documentation. Required handoff is a summary, commit SHA, exact verification, residual risks, and blockers; root review covers tenant isolation, state transitions, idempotency, concurrency, data provenance, UI failure states, and compatibility before the ledger moves to `completed`.
