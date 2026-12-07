---
format: https://specscore.md/plan-specification
status: Draft
---
# Plan: Cockpit fleet read API

**Status:** Draft
**Source Feature:** cockpit-fleet-view
**Date:** 2026-11-28
**Owner:** ai
**Supersedes:** —

## Summary

Implement the Cockpit backend's fleet read API (`cockpit-fleet-view#req:space-fleet-document`),
space list endpoint (`GET /v0/cockpit/spaces`), and the ingest storage updates needed to serve
`repositories`-level shares of `full`-detail machines and machine freshness states without
re-reducing snapshots on the server.

## Approach

The work builds on the existing `backend/` package layout (`const4cockpit`, `dbo4cockpit`, `dal4cockpit`,
`spaces4cockpit`, `facade4cockpit`, `api4cockpit`, `journey`):

1. `github.com/sneat-dev/wb/api/cockpit` already provides `SnapshotRequest.RepositoriesEnvelope`
   and `HeartbeatRequest.{IntervalSeconds,LastError}` outside this repository.
2. Ingest stores the optional repositories copy gzip-compressed in the latest snapshot only
   (enforcing the 900 KiB cap over the sum of both compressed envelopes) and records heartbeat
   interval and last error on `MachineDbo`, bypassing the one-minute write throttle when
   `last_error` changes.
3. The `Spaces` port exposes authoritative space membership and display names from
   `ext/contactus`, and `UserSpaces` returns readable (`spectator` and above) spaces so
   `GET /v0/cockpit/spaces` can list the viewer's Cockpit spaces without ever writing a personal space.
4. `GET /v0/cockpit/spaces/{space}/fleet` enforces `cockpit-spaces#req:read-authorisation`, selects
   the exact stored envelope for each machine's effective level, computes non-identifying summary
   counts and freshness `cockpit_state`, enforces the `fleet_read` rate limit, and answers strong
   SHA-256 `ETag` / `304` responses with no server-side caching across requests.
5. The e2e journey verifies a real `wb` daemon connecting at `full` and sharing at `repositories`.

## Tasks

### Task 1: Wire contract fields in `wb`

**Id:** task-1
**Verifies:** cockpit-fleet-view#ac:levels-respected-in-the-ui, cockpit-fleet-view#ac:honest-freshness
**Depends-On:** —
**Status:** complete
**Implemented-by:** 1d663459895f8ca06d70be78790c69b170549f5f

Add `SnapshotRequest.RepositoriesEnvelope` and `HeartbeatRequest.{IntervalSeconds,LastError}`
in `github.com/sneat-dev/wb/api/cockpit` (done in `wb`, outside this repository, and consumed via
`backend/go.mod`).

### Task 2: Ingest storage for repositories copy and heartbeat facts

**Id:** task-2
**Verifies:** cockpit-fleet-view#ac:levels-respected-in-the-ui, cockpit-fleet-view#ac:honest-freshness
**Depends-On:** 1
**Status:** complete
**Implemented-by:** 0b5a554b4bba2c92257bf7239e6cb0f0265c3078

Extend `SnapshotDbo` with `RepositoriesEnvelopeGzip` (stored in the latest snapshot only, with
the 900 KiB compressed cap enforced across both compressed envelopes) and extend `MachineDbo`
with `HeartbeatIntervalSeconds` and `LastError`, writing immediately inside the one-minute
heartbeat throttle window whenever `LastError` changes.

### Task 3: Viewer spaces list endpoint (`GET /v0/cockpit/spaces`)

**Id:** task-3
**Verifies:** cockpit-fleet-view#ac:team-views
**Depends-On:** 2
**Status:** complete
**Implemented-by:** 0b5a554b4bba2c92257bf7239e6cb0f0265c3078

Extend the `Spaces` port and `spaces4cockpit` adapter to expose authoritative membership info and
display names from `ext/contactus` and return readable (`spectator` or above) team and company
spaces. Serve `GET /v0/cockpit/spaces` for signed-in viewers, listing an existing personal space
first without creating one, followed by readable team and company spaces sorted by title.

### Task 4: Space fleet read endpoint (`GET /v0/cockpit/spaces/{space}/fleet`)

**Id:** task-4
**Verifies:** cockpit-fleet-view#ac:one-picture-across-machines-and-forges, cockpit-fleet-view#ac:honest-freshness, cockpit-fleet-view#ac:levels-respected-in-the-ui, cockpit-fleet-view#ac:team-views
**Depends-On:** 3
**Status:** complete
**Implemented-by:** 0b5a554b4bba2c92257bf7239e6cb0f0265c3078

Serve `GET /v0/cockpit/spaces/{space}/fleet` behind viewer authentication and the `fleet_read`
per-user rate limit (120/min, burst 20), answering `404` for unknown or unreadable spaces,
re-checking share owners' authoritative membership on every read, serving verbatim `fleet`
envelopes only up to each machine's effective level (with `repositories_copy_missing` fallback),
computing summary counts and `cockpit_state`, and returning strong SHA-256 `ETag` / `304` headers
with `Cache-Control: private, no-cache` and `Vary: Authorization`.

### Task 5: End-to-end journey extension

**Id:** task-5
**Verifies:** cockpit-fleet-view#ac:one-picture-across-machines-and-forges, cockpit-fleet-view#ac:levels-respected-in-the-ui
**Depends-On:** 4
**Status:** complete
**Implemented-by:** 0b5a554b4bba2c92257bf7239e6cb0f0265c3078

Extend `backend/journey/journey_e2e_test.go` so a real `wb` daemon connects at `full` detail
and shares into a team space at `repositories`, verifying that after publishing the team fleet
serves the machine at `repositories` with no task or branch names from the temporary fleet while
the personal fleet serves it at `full`.

## Deferred AC Coverage

- cockpit-fleet-view#ac:read-only-and-parity — Web UI read-only controls, bench route parity, and responsive/accessible page checks are covered in the [cockpit-web](../cockpit-web/README.md) plan.

## Open Questions

None at this time.

---
*This document follows the https://specscore.md/plan-specification*
