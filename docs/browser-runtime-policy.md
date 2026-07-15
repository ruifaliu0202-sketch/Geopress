# Browser Runtime Policy

Geopress treats browser execution as one account-scoped runtime contract. Platform scripts own selectors and workflow postconditions. Shared runtime components own the browser engine, persistent Profile, network egress, pointer events, semantic timing, diagnostics, and delayed publish-risk state.

The contract is used by Xiaohongshu, NetEase, Toutiao, and Sohu login, publishing, and metadata workers.

## Runtime Boundaries

| Responsibility | Component |
| --- | --- |
| Account binding | `backend/internal/integration/browseridentity` |
| Engine selection | `scripts/lib/geopress-browser-engine.mjs` |
| Profile lease and context launch | `scripts/lib/geopress-browser-runtime.mjs` |
| Network route lifecycle | `scripts/lib/geopress-network-egress.mjs` |
| Stable motor tendency | `scripts/lib/geopress-browser-motor-profile.mjs` |
| Pointer path planning | `scripts/lib/geopress-pointer-trajectory.mjs` |
| Playwright mouse events | `scripts/lib/geopress-pointer-driver.mjs` |
| Semantic action timing | `scripts/lib/geopress-browser-interaction.mjs` |
| Delayed publish outcome | `backend/internal/service/publish_risk.go` |

No platform adapter selects a proxy, computes an identity seed, or launches Chromium directly.

## Engines

### Stock Chromium

`stock_chromium` is the default and preserves the existing deployment behavior. Unbound accounts and the default Docker deployment remain on:

```text
GEOPRESS_BROWSER_ENGINE=stock_chromium
GEOPRESS_BROWSER_PERSONA=cn_managed_desktop
GEOPRESS_BROWSER_EGRESS=datacenter_direct
```

### Fingerprint Desktop Chromium

`fingerprint_desktop_chromium` uses the pinned [adryfish/fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium) Linux x64 artifact recorded in `deploy/browser/fingerprint-chromium-linux-x64.json`.

The current manifest pins:

- Chromium `148.0.7778.215`
- source commit `3f61b0dfa665e883da8824b1450601fc529dd006`
- archive SHA-256 `70d239830332e5820aa34dfcb284161cac0429eee25da642830afe04bda717f4`
- Playwright compatibility contract `1.60.x / Chromium 148`

The engine is accepted only on a visible `linux/x64` worker using `cn_home_linux_desktop`. The browser owns UA, Client Hints, platform, plugins, Canvas, Audio, WebGL, fonts, ClientRects, WebRTC, and related browser-visible values. Page scripts do not inject a second set of replacements.

Install the pinned artifact into persistent runtime storage:

```bash
node scripts/install-fingerprint-chromium.mjs \
  --manifest deploy/browser/fingerprint-chromium-linux-x64.json \
  --install-root runtime/browser-engines
```

The installer downloads to a temporary directory, validates the manifest checksum before extraction, and writes `geopress-install.json` next to the installed build. An offline archive can be supplied with `--archive PATH`.

Configure the visible worker:

```text
GEOPRESS_BROWSER_IDENTITY_SECRET=REPLACE_WITH_AT_LEAST_16_RANDOM_BYTES
GEOPRESS_FINGERPRINT_CHROMIUM_PATH=/absolute/runtime/browser-engines/fingerprint-chromium-148.0.7778.215-linux-x64/PATH_TO_CHROME
GEOPRESS_FINGERPRINT_CHROMIUM_MANIFEST=/absolute/project/deploy/browser/fingerprint-chromium-linux-x64.json
GEOPRESS_BROWSER_HEADLESS=false
```

`GEOPRESS_BROWSER_IDENTITY_SECRET` remains worker-owned. The HMAC-derived 32-bit browser seed, raw account identity, executable path, and proxy credentials are excluded from runtime descriptors.

## Desktop Personas

`cn_managed_desktop` is the compatible default:

- locale `zh-CN`
- timezone `Asia/Shanghai`
- viewport and screen `1440x960`
- device scale factor `1`
- touch disabled
- headed state controlled by `GEOPRESS_BROWSER_HEADLESS`

`cn_home_linux_desktop` is the fingerprint-engine persona:

- real host `linux/x64`
- locale `zh-CN`
- timezone `Asia/Shanghai`
- viewport and screen `1536x864`
- device scale factor `1.25`
- touch disabled
- headed mode enforced

The runtime also contains `cn_home_windows_desktop`, but the pinned fingerprint artifact in this delivery is Linux x64. A UA override does not change the host contract.

A native Windows x64 worker may select the Windows persona with stock Chrome:

```text
GEOPRESS_BROWSER_ENGINE=stock_chromium
GEOPRESS_BROWSER_PERSONA=cn_home_windows_desktop
GEOPRESS_BROWSER_CHANNEL=chrome
GEOPRESS_BROWSER_HEADLESS=false
```

The Windows persona belongs on a real Windows worker. Linux fonts, Mesa, TLS, audio, and process behavior remain Linux signals even when a Windows UA string is supplied.

## Worker-Owned Signals

The following signals come from the worker environment instead of Playwright context options:

- network egress country, region, ASN class, and route stability
- installed browser build and codecs
- real Linux x64 or Windows x64 host
- platform fonts, audio stack, GPU, TLS, HTTP/2, Canvas, WebGL, and audio output
- persistent Profile age and account history

Geopress does not persist observed Canvas, WebGL, audio, Client Hint, hardware, or transport fingerprints. The selected worker host should match the selected persona.

Managed stock Chromium contexts include `--disable-blink-features=AutomationControlled`, which makes the page-visible WebDriver declaration consistent across workers. Slider verification and platform review remain explicit manual-intervention workflow states.

## Generic Chromium Arguments

Stock Chromium may receive bounded build-specific flags through a JSON array:

```bash
GEOPRESS_CHROME_PATH=/opt/custom-chromium/chrome \
GEOPRESS_BROWSER_PERSONA=cn_home_linux_desktop \
GEOPRESS_BROWSER_HEADLESS=false \
GEOPRESS_CHROMIUM_ARGS_JSON='["--custom-browser-feature=enabled"]' \
node scripts/playwright-chrome-smoke.mjs \
  --profile-dir runtime/custom-chromium-smoke
```

The one-run `--chromium-args-json` value takes precedence over the environment. Each entry uses `--flag` or `--flag=value` form and is passed to Playwright without shell parsing.

The runtime retains ownership of user-data-dir, profile selection, headless mode, locale, screen/DPR, remote debugging, sandbox flags, fingerprint flags, and `AutomationControlled`. A conflicting custom argument fails before launch. Diagnostics report only the argument source and count; referenced configuration files stay outside the repository and should be mounted read-only.

## Account Binding

Engine and route selections are stored in the existing `media_accounts.credentials` JSONB value and exposed as non-secret `credentialMeta` fields:

```json
{
  "browserEngine": "fingerprint_desktop_chromium",
  "browserPersona": "cn_home_linux_desktop",
  "browserIdentityRevision": "v1",
  "browserEgress": "datacenter_direct"
}
```

Select one account first:

```sql
UPDATE media_accounts
SET credentials = credentials || jsonb_build_object(
  'browserEngine', 'fingerprint_desktop_chromium',
  'browserPersona', 'cn_home_linux_desktop',
  'browserIdentityRevision', 'v1',
  'browserEgress', 'datacenter_direct'
)
WHERE workspace_id = 'WORKSPACE_ID' AND id = 'ACCOUNT_ID';
```

All login, publish, account metadata, content metadata, and observation workers derive the same account identity from `workspace_id + account_id + browserIdentityRevision` and reuse `runtime/browser-profiles/{workspaceId}/{accountId}`.

Changing `browserIdentityRevision` intentionally changes the derived browser seed. Routine retries keep the same revision.

## Profile Lease

Before Chromium starts, the runtime atomically creates:

```text
<profileDir>.geopress-browser-lease/owner.json
```

The lease records operation purpose, engine, persona, egress, identity revision, PID, hostname, and start time. It remains held for the persistent-context lifetime. A concurrent operation for the same account receives `profile_in_use` before browser launch.

Chromium `SingletonLock` remains browser-owned. After an unclean worker stop, confirm the owning process has ended before removing a stale Geopress lease directory.

## Network Egress

`datacenter_direct` is the initial `NetworkEgressAdapter`. It contributes no Playwright proxy options and still exposes lifecycle methods for health checks and close handling.

A later mobile gateway adapter plugs into the same port and may own:

- account route affinity
- region and carrier class
- route generation
- authenticated proxy material
- route health and close lifecycle

Only the egress adapter may contribute Playwright `proxy` options. Descriptors retain route class and health provenance while dropping server credentials and other unapproved fields. Platform scripts remain unchanged when another adapter is registered.

## Shared Interaction Engine

Every configured platform worker uses the same interaction components.

The stable account motor profile defines speed, accuracy, dwell, hold, curvature, and correction tendencies. A separate per-session seed changes the exact path on each browser session.

Pointer movement uses:

- target sampling inside the effective hit area
- Fitts-style duration based on distance and target width along the movement axis
- minimum-jerk progress
- bounded perpendicular curvature
- optional bounded terminal correction
- retained cursor position between actions
- timed `mouse.move`, `mouse.down`, `mouse.up`, and segmented `mouse.wheel` events

Semantic actions use separate timing bands for navigation, field focus, option selection, confirmation, and final submission. Final submission has the longest think and settle interval. No idle cursor movement is generated.

Normal off-screen targets use wheel input first. `scrollIntoViewIfNeeded`, DOM fill, forced checkbox mutation, and direct locator click are named compatibility fallbacks and appear in interaction diagnostics. A pointer release error is treated as ambiguous and is never followed by a repeat locator click.

## Delayed Publish Risk

Browser submission and delayed platform health are separate states.

1. A confirmed platform submission keeps the publish job/result transport status as `succeeded`.
2. Job attribution and result response receive `riskObservation.status=pending` with the safe browser runtime descriptor.
3. Xiaohongshu content reconciliation evaluates visibility, collector status, content status, and `permission_msg`.
4. A visible work advances to `healthy`; a vague warning advances to `indeterminate`; a strong account restriction signal advances to `restricted`.
5. `restricted` updates account health and pauses automatic prepare, immediate run, batch scheduling, and scheduled claiming. Manual handoff remains available.
6. Setting account health to a non-restricted state is the explicit operator restoration point.

The reaction path keeps the existing Profile, identity revision, and egress provenance. It does not rotate identity or enqueue an automatic resubmission.

## Verification

Run deterministic library and worker-contract tests:

```bash
node --test scripts/lib/*.test.mjs
```

Run focused backend tests:

```bash
cd backend
go test ./internal/integration/browseridentity \
  ./internal/integration/browserplatform \
  ./internal/integration/xiaohongshu \
  ./internal/integration/toutiao \
  ./internal/integration/sohu \
  ./internal/service \
  ./internal/database \
  ./internal/http/handler
```

Verify an installed executable with a disposable Profile:

```bash
GEOPRESS_BROWSER_IDENTITY_SECRET=REPLACE_WITH_AT_LEAST_16_RANDOM_BYTES \
GEOPRESS_FINGERPRINT_CHROMIUM_PATH=/absolute/path/to/chrome \
node scripts/playwright-chrome-smoke.mjs \
  --profile-dir runtime/fingerprint-smoke \
  --workspace-id WORKSPACE_ID \
  --account-id ACCOUNT_ID \
  --browser-engine fingerprint_desktop_chromium \
  --browser-persona cn_home_linux_desktop \
  --browser-egress datacenter_direct \
  --headed
```

The smoke result must report the expected engine/build/persona/identity revision/egress descriptor, a nonblank page screenshot, and a released Profile lease after exit.

## Rollout And Rollback

Roll out one account in this order:

1. Install and checksum the pinned artifact.
2. Start a visible Linux x64 worker with persistent Profile storage.
3. Bind one account to the fingerprint engine without changing other accounts.
4. Complete login and account metadata collection.
5. Run one supervised publication.
6. Run delayed content reconciliation and inspect `riskObservation`.
7. Expand only after the account workflow is operationally stable.

Rollback is an account metadata change; the Profile remains available:

```sql
UPDATE media_accounts
SET credentials = credentials || jsonb_build_object(
  'browserEngine', 'stock_chromium',
  'browserPersona', 'cn_managed_desktop',
  'browserEgress', 'datacenter_direct'
)
WHERE workspace_id = 'WORKSPACE_ID' AND id = 'ACCOUNT_ID';
```

Keep the previous artifact directory until the selected account has completed login, publish, and delayed reconciliation on the new build.
