---
format: https://specscore.md/plan-specification
status: Draft
---
# Plan: Cockpit server module

**Status:** Draft
**Source Feature:** desk-ingest
**Date:** 2026-11-27
**Owner:** alex
**Supersedes:** —

## Summary

Build the Cockpit server as the `desk` extension, in this repository's `backend/` Go module
(`github.com/sneat-co/desk/backend`). `sneat-co/sneat-go` mounts it and only wires it, as its
AGENTS.md requires of every module:

- [desk-ingest](../../features/desk-ingest/README.md) in full: enrollment, the approval page's
  API, credentials, snapshots, heartbeats, and limits.
- The part of [desk-spaces](../../features/desk-spaces/README.md) that Ingest writes: the
  personal space and module record, machine records, shares created at approval, snapshot
  storage, and the audit log.

The rest of desk-spaces (share changes, confirmation, leaving a space, invitations, directory
connectors) and the [desk-fleet-view](../../features/desk-fleet-view/README.md) pages are later
plans. This plan's journey ends when a real `wb` daemon publishes to a Cockpit running on the
Firestore emulator.

## Approach

The work follows the existing Sneat module split (`sneat-mod-template/go/module`, as in
`sneat-co/listus/backend`), inside `backend/`:

| Package | Holds |
|---|---|
| `const4desk` | extension id, collection names, environment variable names |
| `dbo4desk` | Firestore records: grant, machine, credential, share, snapshot, audit event |
| `dal4desk` | dalgo keys under `spaces/{space}/ext/desk/…`, plus the top-level `desk_grants` and `desk_credentials` collections |
| `facade4desk` | enrollment, approval, ingest, and revocation, as transactions |
| `api4desk` | HTTP handlers and route registration |
| `deskext` | `Extension()`: routes, the known host, and the origin-secret check |

Reuse existing code rather than parallel implementations:

| Need | Existing code |
|---|---|
| Wire types and validation | `github.com/sneat-dev/wb/api/desk` |
| Peppered machine-token digests | `workbench/machine_auth_pepper.go`, and `hub.DigestMachineToken` as the pattern |
| Origin secret and known host | `workbench/module.go` (`X-Workbench-Origin-Secret`, `RegisterKnownHosts`) |
| Signed-in user on approval routes | `apicore.VerifyAuthenticatedRequestAndDecodeBody` |
| Space roles and module records | `dal4spaceus.RunModuleSpaceWorkerWithUserCtx`, `dbo4spaceus.NewSpaceModuleKey`, `const4contactus` roles |
| Personal space | the space lifecycle in `sneat-core-modules/spaceus` |
| Firestore | dalgo over `dalgo2firestore` (database `sneat`) |

Three facts shape the order:

- `api/desk` reaches `wb` main only when wb PRs #1013, #1015 and #1020 merge. Until then, task 2
  depends on a pseudo-version of the `desk-check-level` branch, and moves to a tagged release
  before this plan's PR leaves Draft.
- Machine traffic carries a Cockpit credential, not a Firebase token, so it cannot go through
  `apicore`'s user verification. Ingest gets its own bearer resolver (task 4), as workbench
  has.
- The level check in desk-ingest#req:snapshot-acceptance step 4 shares one definition with the
  daemon's reduction. Task 1 adds that checker to `api/desk` in `wb` first
  ([wb#1020](https://github.com/sneat-dev/wb/pull/1020)), so the server never carries a copy of
  the list.

Tests run against the Firestore emulator and an `httptest` server. New code keeps the coverage
bar `sneat-go` already enforces.

## Tasks

### Task 1: `desk.CheckLevel` in `wb`'s `api/desk`

**Id:** task-1
**Verifies:** desk-ingest#ac:level-enforced-on-ingest
**Depends-On:** —
**Status:** planning

In `sneat-dev/wb`, add `desk.CheckLevel(envelope json.RawMessage, level desk.Level) error`. It
reports any field above the level, using one allow-list that `internal/deskpublish`'s reduction
is tested against, so the two cannot drift apart.

### Task 2: Extension skeleton and hosting

**Id:** task-2
**Verifies:** desk-ingest#ac:bounded-and-limited
**Depends-On:** —
**Status:** planning

Create the `backend/` module with `deskext.Extension()`, wire it into sneat-go's
`buildExtraModules` (wiring only), mount the five `api/desk` routes on the `cockpit.sneat.dev` known host behind the origin secret, and add the
`api/desk` dependency. Add the status mapping (desk-ingest#req:status-codes), the schema gate,
and the size bounds as shared middleware, each answered from `api/desk` types.

### Task 3: Grants and the approval API

**Id:** task-3
**Verifies:** desk-ingest#ac:connect-end-to-end, desk-ingest#ac:denied-and-expired
**Depends-On:** 2
**Status:** planning

Add `connect/start` and `connect/token` (digested device codes, user codes, `slow_down`,
consumption, and 24-hour cleanup). Add the signed-in approval endpoints the page calls:

- `GET /v0/desk/connect/grant?user_code=…` returns what is connecting and the eligible spaces,
  with the preselected levels;
- `POST /v0/desk/connect/decide` approves or denies.

Unknown, expired, and used codes get one answer.

### Task 4: Credentials, revocation, and the bearer resolver

**Id:** task-4
**Verifies:** desk-ingest#ac:reconnect-and-disconnect, desk-ingest#ac:nothing-secret-logged
**Depends-On:** 3
**Status:** planning

Issue `sdd_` credentials at approval, stored as HMAC digests under
`DESK_MACHINE_CREDENTIAL_PEPPER`, with scopes and last-use time. Add the resolver that maps a
bearer to its machine and checks the route's scope. Add reconnect rotation,
`GET`/`DELETE /machines/self`, and revocation on account deletion. Add a log-capture test for
desk-ingest#req:no-content-in-logs.

### Task 5: Approval transaction and the desk-spaces records

**Id:** task-5
**Verifies:** desk-ingest#ac:connect-end-to-end
**Depends-On:** 3, 4
**Status:** planning

Implement desk-ingest#req:approval-is-one-time in one transaction: ensure the personal space and
`ext/desk`, create or update the machine, create the shares (`pending` where the space requires
confirmation), issue the credential, and append the audit events. Refuse spaces that are not
`team` or `company`, and roles below `contributor`. This also meets desk-spaces
AC personal-by-default and AC audited for the records Ingest writes.

### Task 6: Snapshots and heartbeats

**Id:** task-6
**Verifies:** desk-ingest#ac:level-enforced-on-ingest
**Depends-On:** 1, 5
**Status:** planning

Add `PUT /snapshot`, which decompresses within bounds, validates, checks the level with
`desk.CheckLevel` and the `task_key_id`, skips a repeated hash, and stores the latest snapshot
and its history. Add `POST /heartbeat`, which writes at most once a minute. Add history pruning
by `snapshot_history_days`.

### Task 7: Rate limits

**Id:** task-7
**Verifies:** desk-ingest#ac:bounded-and-limited
**Depends-On:** 4
**Status:** planning

Add per-credential and per-address limits with `Retry-After`. The counters live in Firestore,
with sharded per-window documents, because the service runs on several instances.

### Task 8: Journey test with a real daemon

**Id:** task-8
**Verifies:** desk-ingest#ac:connect-end-to-end, desk-ingest#ac:reconnect-and-disconnect
**Depends-On:** 6, 7
**Status:** complete
**Implemented-by:** 297df807a9e68ff78d27450390ae0a0f250d23ee

On the Firestore emulator, start Cockpit and drive `wb cockpit connect` against it, approving through
the approval API with a test user. Then check, in turn:

- the daemon publishes;
- `wb cockpit status` reports `published`;
- `wb cockpit push` sends throughput;
- `wb cockpit disconnect` makes the credential answer `401`.

## Open Questions

- Where the module lives is settled by sneat-go's AGENTS.md (wire and configure only): it is
  `backend/` in this repository, which moved to `sneat-co` so sneat-go's CI can already read it.
- Rate-limit counters in Firestore cost writes. Is there an existing Sneat limiter (Memorystore,
  or a Cloud Armor policy on the host) that task 7 should use instead?

---
*This document follows the https://specscore.md/plan-specification*
