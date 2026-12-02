---
format: https://specscore.md/plan-specification
status: Draft
---
# Plan: Cockpit web app

**Status:** Draft
**Source Feature:** desk-fleet-view
**Date:** 2026-11-27
**Owner:** alex
**Supersedes:** —

## Summary

Build the hosted Cockpit web application at `cockpit.sneat.dev` in `web/` (Nx + pnpm, Angular 22 standalone components with signals and zoneless change detection, Ionic 9 standalone components, and `@sneat/*` libraries pinned from npm), deployed as a Cloudflare Worker serving Angular assets on the `cockpit.sneat.dev/*` zone route and redirecting legacy browser URLs so `cockpit.sneat.dev/v0/desk/*` reaches the API proxy Worker.

Task 1 delivers the signed-in shell, Sneat/Firebase authentication (`auth.sneat.co`), the signed-in home placeholder (`/`), and the device-code approval page (`/connect` and `/connect?code=XXXX-XXXX`) from [desk-ingest](../../features/desk-ingest/README.md). Tasks 2–7 deliver the read-only fleet views of [desk-fleet-view](../../features/desk-fleet-view/README.md): space switcher and polling shell, Overview ("Needs attention"), Machines, Repositories, Tasks and Pull requests, and the team/company Stage board and Repository matrix.

## Approach

Deliver the app incrementally in vertical slices:

1. **Shell, sign-in, and `/connect` first (Task 1)** — unlocks end-to-end machine enrollment against the existing `desk-ingest` approval API (`GET /v0/desk/connect/grant` and `POST /v0/desk/connect/decide`) while establishing the workspace, auth wiring, hosting config, deploy workflow, and Vitest + Playwright harnesses.
2. **Backend read-API dependency for Tasks 2–7** — every fleet-view page (Tasks 2–7) depends on the backend read API serving the space fleet document (`GET /v0/desk/spaces/{space}/fleet` with `ETag` / `304`, specified in `desk-fleet-view#req:space-fleet-document`) and the space list endpoint, which do not exist yet. Fleet derivations (merged repositories, tasks, "Needs attention", health) will consume `@cockpit/fleet-data`'s `FleetModel` as a published npm package (`desk-fleet-view#req:shared-derivation`) rather than re-implementing them in Cockpit.
3. **Space shell before pages** — Task 2 wires `/s/{space}/…` routing, the space switcher, visibility-aware 30-second `If-None-Match` polling, and URL-backed filter/sort state so Tasks 3–7 each plug into one shared space data store.

## Tasks

### Task 1: App shell, Sneat sign-in, and `/connect` approval page

**Id:** task-1
**Verifies:** desk-fleet-view#ac:read-only-and-parity
**Depends-On:** —
**Status:** complete

Create the `web/` Nx + pnpm workspace (`desk-app` and `desk-app-e2e`), Sneat/Firebase authentication via `auth.sneat.co` with return-URL preservation for `/connect?code=XXXX-XXXX`, header sign-out, signed-in home page (`/`), and the `/connect` approval page (`desk-ingest#req:approval-page`) with user-code formatting/validation, share-level capping, live expiry countdown, and full error/result state handling, plus `web/wrangler.jsonc` and `.github/workflows/web-deploy.yml`. Completed in commit `768bf98`.

### Task 2: Space switcher, `/s/{space}/…` routing, and fleet polling shell

**Id:** task-2
**Verifies:** desk-fleet-view#ac:honest-freshness, desk-fleet-view#ac:team-views
**Depends-On:** 1
**Status:** planning

Add the space-scoped shell at `/s/{space}/…` with the personal/team/company space switcher (`desk-fleet-view#req:space-switcher-and-addresses`), visibility-aware 30-second `If-None-Match` polling (`desk-fleet-view#req:refresh-cadence`), and `@cockpit/fleet-data` `FleetModel` integration (`desk-fleet-view#req:shared-derivation`). Blocked on the backend space fleet document read API (`desk-fleet-view#req:space-fleet-document`), which does not exist yet.

### Task 3: Overview ("Needs attention") page

**Id:** task-3
**Verifies:** desk-fleet-view#ac:one-picture-across-machines-and-forges, desk-fleet-view#ac:honest-freshness
**Depends-On:** 2
**Status:** planning

Implement `/s/{space}/overview` listing at-risk work, behind repositories, failing/conflicting pull requests, stale/offline/revoked/error machines with snapshot age, and WB version drift, ordered by severity and age (`desk-fleet-view#req:overview-needs-attention`). Blocked on the backend space fleet document read API (`desk-fleet-view#req:space-fleet-document`).

### Task 4: Machines page

**Id:** task-4
**Verifies:** desk-fleet-view#ac:honest-freshness, desk-fleet-view#ac:read-only-and-parity
**Depends-On:** 2
**Status:** planning

Implement `/s/{space}/machines` showing each visible machine's owner, `desk_state`, snapshot age, WB version drift, OS/arch, last sync, and aggregate counts, plus copyable `wb` commands and the loopback "Open Cockpit on this machine" link for the viewer's own machines only (`desk-fleet-view#req:machines-page`, `desk-fleet-view#req:read-only`). Blocked on the backend space fleet document read API (`desk-fleet-view#req:space-fleet-document`).

### Task 5: Repositories page

**Id:** task-5
**Verifies:** desk-fleet-view#ac:one-picture-across-machines-and-forges, desk-fleet-view#ac:levels-respected-in-the-ui
**Depends-On:** 2
**Status:** planning

Implement `/s/{space}/repositories` merging clones across machines and forges with forge badges, web URLs, per-machine behind/worktree/at-risk counts, and open PR check state, while honestly marking `summary`-level withheld fields rather than showing zeros (`desk-fleet-view#req:repositories-page`, `desk-fleet-view#req:hidden-is-not-empty`). Blocked on the backend space fleet document read API (`desk-fleet-view#req:space-fleet-document`).

### Task 6: Tasks and Pull requests pages

**Id:** task-6
**Verifies:** desk-fleet-view#ac:levels-respected-in-the-ui, desk-fleet-view#ac:read-only-and-parity
**Depends-On:** 2
**Status:** planning

Implement `/s/{space}/tasks` (showing task names at `full` detail and short `task_key` prefixes with machine counts at `repositories` detail) and `/s/{space}/prs` (grouping open pull requests by repository with merge and check status) (`desk-fleet-view#req:tasks-and-pull-requests-pages`). Blocked on the backend space fleet document read API (`desk-fleet-view#req:space-fleet-document`).

### Task 7: Team Stage board and Repository matrix

**Id:** task-7
**Verifies:** desk-fleet-view#ac:team-views, desk-fleet-view#ac:read-only-and-parity
**Depends-On:** 2
**Status:** planning

Implement the `team`/`company`-only Stage board (members × shared machines, showing "No machines shared" without leaking unshared counts) and Repository matrix (repositories × members for `repositories`+ shares plus a per-member summary-level count note), verified at 360 px width and keyboard-only in light and dark themes (`desk-fleet-view#req:team-stage-board`, `desk-fleet-view#req:team-repository-matrix`, `desk-fleet-view#req:responsive-and-accessible`). Blocked on the backend space fleet document read API (`desk-fleet-view#req:space-fleet-document`).

## Open Questions

- When the backend read API for `GET /v0/desk/spaces/{space}/fleet` (`desk-fleet-view#req:space-fleet-document`) is added, should the space switcher list endpoint be served under `/v0/desk/spaces` or reuse an existing Sneat spaces endpoint?

---
*This document follows the https://specscore.md/plan-specification*
