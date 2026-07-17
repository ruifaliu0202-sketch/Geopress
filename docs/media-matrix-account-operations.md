# Media Matrix Account Operations

T04 adds an account-asset control plane without moving authorization or publishing ownership into Matrix.

## Data Contract

- `media_accounts` stores the current parent, group, operating role, brand, business line, region, store, responsible workspace member, and `topology_version`.
- `media_account_assignment_history` stores workspace-scoped effective intervals. Every change closes the prior active row at the exact timestamp used by the next row's `effective_from`.
- `media_account_bulk_operations` binds `(workspace_id, user_id, idempotency_key)` to a normalized request hash and replayable outcomes.
- Matrix audit rows store operator, target, operation ID, and credential-free before/after assignment snapshots. Assignment rows also snapshot the responsible member name for historical reporting.

Parent and responsible-member foreign keys include `workspace_id`. Parent deletion is restricted while a child still references it.

## API

- `GET /api/media-account-matrix/accounts`
- `GET /api/media-account-matrix/workspace-members`
- `PATCH /api/media-account-matrix/:accountId/profile`
- `POST /api/media-account-matrix/bulk-operations`
- `GET /api/media-account-matrix/audit-logs`

Profile and bulk mutation targets carry their current `version`. A stale version returns `409` and no target is changed. Bulk requests require `Idempotency-Key`; exact retries replay the stored operation, while a different request using the same key returns `409`.

Supported bulk actions are `assign_group`, `assign_responsible`, `set_sync_enabled`, and `request_sync`. The sync action writes the same durable T02 queue contract and per-account idempotency keys. Interactive QR, phone/SMS, API credential, and browser-profile authorization remain single-account workflows.

## Roles

- `owner` and `admin`: read, edit topology/profile, assign owners/groups, enable or pause sync, and request sync.
- `editor`: read and request sync only.
- `viewer`: read only.

Both bulk sync and the existing single-account sync endpoint enforce this role boundary.
