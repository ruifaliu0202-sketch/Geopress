# Geopress Buffer-Inspired UI Specification

## Intent

Geopress should borrow Buffer's mature product structure without copying Buffer's brand, code, templates, icons, exact color palette, or pixel-level styling. The goal is a calmer, more operational workspace where content creation, publishing, account state, and data backflow are clearly separated.

The first UI refactor should improve the user's main loop:

```text
connect account -> collect ideas/templates/materials -> compose platform content -> queue/publish -> inspect status/data -> improve next content
```

## Product Information Architecture

Use these top-level workspace modules:

```text
Home       Operational start page and next actions.
Create     Ideas, templates, AI-assisted creation, and drafts.
Publish    Queue, drafts, approvals/manual handoff, sent jobs, and calendar.
Library    Knowledge bases, knowledge assets, product facts, and visual materials.
Matrix     Media account state, publish backflow, account snapshots, and content metrics.
Settings   Workspace, media account binding, user/account preferences, and admin entry.
```

Existing views map into the new architecture:

```text
overview              -> Home
generate, contents    -> Create
knowledge             -> Library
accounts, settings    -> Settings
mediaMatrix           -> Matrix
schedules, jobs       -> Publish
campaigns             -> Create as an advanced campaign/Agent entry
skillPackages         -> Create or Library depending on placement
creators, compliance  -> Matrix or Settings-adjacent growth modules later
```

## Shell Layout

Desktop layout should use three stable zones:

```text
primary nav rail   72px collapsed / 88px icon-first target
channel side rail  220-260px when useful for accounts/channels/status
main workspace     minmax(0, 1fr)
context rail       320-420px for previews, next actions, or diagnostics
```

For the first implementation, the current `WorkspaceShell` can keep one left rail and one optional right context rail. It should visually move toward:

- compact icon-first navigation;
- clear active state using a left accent or soft filled item, not a heavy brand block;
- a persistent top action area with workspace selector, refresh, and the primary `New` action;
- page content constrained by a practical max width;
- panels that feel operational rather than decorative.

Mobile layout should keep the existing drawer pattern, but the drawer should mirror the same module order as desktop.

## Visual Tokens

Use a neutral SaaS palette with Geopress ownership:

```text
page background      #F7F8FA
surface              #FFFFFF
surface muted        #F3F4F6
border               #E5E7EB
strong border        #D1D5DB
text primary         #111827
text secondary       #6B7280
text muted           #9CA3AF
primary action       #2563EB
primary hover        #1D4ED8
success              #16A34A
warning              #D97706
error                #DC2626
info                 #0EA5E9
```

Typography should use the existing Inter/system stack:

```text
page title       24px / 32px / 700
section title    16px / 22px / 700
body             14px / 20px / 400-500
secondary        13px / 18px / 400
caption/meta     12px / 16px / 500
button           13px / 18px / 700
```

General styling rules:

- cards and panels use 8px radius or less;
- shadows are subtle and rare;
- avoid gradients, decorative blobs, and one-hue themes;
- controls should be compact and stable, with no text overflow;
- use icon buttons where the action is familiar, with tooltips where needed;
- do not nest cards inside cards.

## Page Patterns

### Home

Home is an operational start page, not a marketing dashboard.

Required regions:

```text
header: greeting, current date, primary New action
metric strip: connected accounts, drafts, queued jobs, manual handoffs, failed jobs
first steps: connect account, add product facts/materials, create content, schedule/publish
up next: upcoming queue/jobs
templates: recommended create templates
diagnostics: missing account auth, missing knowledge/materials, failed publish jobs
```

### Create

Create should separate pre-writing intent from actual drafts.

Recommended tabs:

```text
Ideas       kanban: unassigned, to write, writing, ready
Templates   platform and marketing scenario templates
Drafts      generated/manual content items
Agent       campaign or platform content assistant entry
```

Template cards should expose:

```text
platform / format
scenario
recommended inputs
expected output
primary action
```

For the first phase, hardcoded UI template definitions are acceptable if they are clearly local UI fixtures and do not replace backend entities.

### Publish

Publish should become the operational home for schedules and jobs.

Required views:

```text
List      Queue, drafts/ready, manual handoff, failed, sent
Calendar  week view with day/time lanes and empty-slot creation affordance
```

Filters:

```text
platform/account
content type
status
date range where available
```

Existing schedules/jobs can be adapted into this UI without changing backend contracts in the first pass.

### Composer

Composer is the primary content work surface. It should feel like an overlay or large dialog with two columns:

```text
left column: account/platform/type selection, editor, media/materials, tags, AI tools
right column: platform preview, checklist, warnings, publish state
footer: save draft, generate package, queue, publish, manual handoff
```

For first phase compatibility, Composer may wrap the existing generate and publish-prepare APIs. It should still expose the user's true output:

```text
title
body
tags/hashtags where available
platform format
selected account
prepared publish package
warnings/checklist
```

## Agent Interaction

Agent should not be the only UI. Use it as a creation and correction layer:

```text
generate XHS longform
generate XHS image-text plan
rewrite title
rewrite section
check platform fit
explain warning
prepare publish package
```

The workspace should still rely on explicit buttons, tabs, forms, dialogs, and previews for high-confidence operations.

## First Implementation Boundaries

Do not rebuild the backend. Do not introduce a new UI kit. Do not copy Buffer assets, exact copy, or exact styling.

The first phase should:

- add a neutral Buffer-inspired theme preset while preserving existing preferences;
- reorganize navigation labels and module grouping;
- add Home/Create/Publish product pages that use existing data;
- add a Composer-style dialog or overlay that can call existing generation and publish preparation paths;
- keep existing detailed tables/pages reachable until replacement workflows are mature;
- preserve current API contracts and authentication behavior.
