# Xiaohongshu Browser Observation Final State

Date: 2026-07-11

## 1. Scope

This development node covers the browser-runtime work completed around the
Xiaohongshu creator profile:

- shared Playwright user-agent resolution and runtime configuration;
- a privacy-preserving browser behavior observer;
- a controlled manual observation session covering typing, paste, copy, cut,
  undo/redo, formatting, idle, navigation, and mouse-only activity;
- deterministic action pacing and burst limiting for Xiaohongshu publishing
  and metadata collection;
- click preflight checks before Xiaohongshu publish actions;
- diagnostic output, tests, deployment configuration, and operator notes.

Runtime browser profiles, cookies, screenshots, event logs, request bodies,
probe strings, and local debug reports are not part of the Git deliverable.

## 2. Completed Nodes

| Node | Status | Result |
| --- | --- | --- |
| Browser UA | completed | All Playwright workers can resolve CLI, platform, global, then project-default UA values through one helper. |
| Behavior observer | completed | Records sanitized DOM event types, timings, target descriptors, request sizes/shapes, and controlled-probe matches without retaining text or secrets. |
| Manual observation | completed | One visible-browser session completed all planned phases and stopped when the operator closed the browser. |
| Publish pacing | completed | Click, fill, switch, declaration hover, and final submit actions use deterministic minimum intervals and rolling burst limits. |
| Collector pacing | completed | Xiaohongshu supplemental content requests and search actions use the same rate policy; account collection remains read-only. |
| Entropy diagnostics | completed | Action intervals produce a histogram, normalized entropy, median, P95, classification, and action transition matrix. |
| Click preflight | completed | Publish clicks wait for visibility, scroll into view, reject disabled or geometry-less targets, wait for DOM stability, then use normal Playwright click. |

## 3. Observation Findings

The controlled session supports these conclusions:

1. The creator site sends interaction and performance telemetry. Repeated
   requests to `t2.xiaohongshu.com/api/v2/collect` correlated with editing
   activity, and APM payload shapes exposed event type/target plus route,
   browser/device context, FPS, and long-task measurements.
2. A paste event was followed by a telemetry request after approximately
   14 ms. This supports collection of the operation and its context, but the
   controlled pasted text was not found in plaintext, URL-encoded, or base64
   form in captured requests.
3. Neither controlled typing nor paste probes appeared directly in outgoing
   HTTP or WebSocket traffic. This does not exclude encryption, hashing,
   compression, or another transformation before transmission.
4. Continuous mouse-coordinate or trajectory upload was not demonstrated.
   Mouse-only activity did not produce a request stream proportional to local
   movement frequency. An aggregated activity signal remains possible.
5. No autosave, draft-content submission, or long-text publish request was
   observed during the idle and optional-draft phases.
6. Browser-risk controls were active, including scripting, web-profile,
   signing-source, captcha-configuration, and experiment/risk-routing calls.
   The session showed no captcha, slider, HTTP 403, login redirect, or manual
   risk challenge.
7. The missing save-draft and auto-layout controls remain an account-capability
   hypothesis. No permission-denied response proved that the account itself
   was restricted; feature rollout, account state, editor version, and entry
   mode remain possible explanations.

APM means Application Performance Monitoring. In this observation it included
frontend performance, route/API timing, long-task, device/browser context, and
some operation-event metadata.

## 4. Runtime Design

### User agent

`scripts/lib/geopress-browser-runtime.mjs` owns UA precedence:

```text
worker --user-agent
-> platform-specific override
-> GEOPRESS_BROWSER_USER_AGENT
-> project desktop Chrome default
```

The helper is reused by shared login/publish workers, Xiaohongshu workers,
Toutiao metadata collection, Sohu workers, the metadata probe, and the Chrome
smoke script.

### Action policy

`scripts/lib/geopress-browser-action-policy.mjs` owns deterministic pacing:

- minimum action interval: 350 ms by default;
- rolling window: 5000 ms by default;
- maximum actions per window: 8 by default;
- short post-action settle plus bounded DOM mutation settling;
- successful/failed action counts and action-type transitions;
- normalized Shannon entropy over fixed interval buckets.

Entropy is diagnostic only. Values below `0.25` flag uniform cadence, values
above `0.85` flag high runtime variability, and fewer than six samples are
insufficient. These thresholds are initial operational heuristics and require
calibration from repeated normal runs. They do not classify a user or browser
as a bot.

The policy deliberately does not generate random delays or mouse trajectories.
Platform verification, slider, or risk challenges must stop automation and
return an operator-visible manual state rather than being bypassed.

### Privacy boundary

The observer and diagnostics do not persist:

- draft, title, clipboard, or form values;
- cookies, authorization headers, CSRF values, credentials, or signatures;
- Xiaohongshu dynamic headers such as `x-s`, `x-s-common`, or `x-t`;
- mouse coordinates or element bounding-box coordinates.

Observed URLs and structured values are sanitized, sensitive keys are redacted,
and string values are represented by type/length where only shape is needed.

## 5. Configuration

```text
GEOPRESS_BROWSER_USER_AGENT=
GEOPRESS_BROWSER_MIN_ACTION_INTERVAL_MS=350
GEOPRESS_BROWSER_ACTION_WINDOW_MS=5000
GEOPRESS_BROWSER_MAX_ACTIONS_PER_WINDOW=8
```

The same pacing values can be overridden per worker with
`--min-action-interval-ms`, `--action-window-ms`, and
`--max-actions-per-window`.

## 6. Validation

Completed validation for this node:

```text
node --check for the shared runtime, observer, action policy, and modified platform workers
node --test scripts/lib/*.test.mjs
go test ./internal/integration/xiaohongshu ./cmd/sync-xhs-metadata ./cmd/sync-xhs-content-metadata
docker compose config --quiet
git diff --check
```

The shared Node test suite covers sanitization, controlled probe detection,
field-value redaction, UA precedence, action entropy, deterministic pacing,
burst limiting, click preflight, and disabled-target rejection.

## 7. Residual Risks

- No real final publish was executed during this node, so final submit behavior,
  external content ID capture, and post-publish reconciliation still require a
  supervised test account run.
- Platform DOM, labels, telemetry schemas, and private endpoints can change.
- Entropy thresholds need a multi-run baseline before they can support alerts.
- The absence of plaintext probe matches does not prove that content is never
  sent in transformed form.
- The missing draft-save/auto-layout capability requires comparison with an
  eligible account under the same runtime and entry path.

## 8. Git Boundary

This node commits source scripts, tests, deployment configuration, `AGENTS.md`,
and this final-state record. It excludes all files under `runtime/`, local
browser profiles, unrelated `ultragoal/` work, and the unrelated campaign
workbench task draft.
