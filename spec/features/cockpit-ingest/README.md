---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Cockpit Ingest

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-ingest?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-ingest?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-ingest?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-ingest?op=request-change) |
**Status:** Draft
**Source Ideas:** —
**Decision:** [WB 0005](https://github.com/sneat-dev/wb/blob/main/spec/decisions/0005-sneat-dev-desk.md)

## Summary

Cockpit Ingest is the server half of the public
[cockpit-connect](https://github.com/sneat-dev/wb/blob/main/spec/features/cockpit-connect/README.md)
contract. It serves the routes in `github.com/sneat-dev/wb/api/cockpit`:

| Route | Method | Who calls |
|---|---|---|
| `/v0/cockpit/connect/start` | `POST` | `wb cockpit connect` (no credential) |
| `/v0/cockpit/connect/token` | `POST` | `wb cockpit connect`, polling (no credential) |
| `/v0/cockpit/machines/self` | `GET`, `DELETE` | `wb cockpit status`, `wb cockpit disconnect` |
| `/v0/cockpit/machines/self/snapshot` | `PUT` | the daemon publisher, `wb cockpit push` |
| `/v0/cockpit/machines/self/heartbeat` | `POST` | the daemon publisher |

It also serves the signed-in **approval page** at `cockpit.sneat.dev/connect`. There, a person sees
what is connecting, chooses its space, and approves or denies it.

Ingest owns enrollment, machine credentials, and the validation and storage of snapshots and
heartbeats. Where a machine and its snapshots live, and who may read them, is
[cockpit-spaces](../cockpit-spaces/README.md). What the pages show is
[cockpit-fleet-view](../cockpit-fleet-view/README.md).

## Problem

A WB daemon publishes from machines Cockpit cannot see, over networks Cockpit does not control. Ingest
must:

- let a person connect a machine without copying a secret by hand;
- refuse anything a machine was not approved to send;
- keep a leaked credential useful for as little, for as short a time, as possible;
- never let one machine's traffic slow or break another's.

It must do so with the contract types the open-source daemon already uses, so the two cannot
drift apart.

## Behavior

### Contract

#### REQ: contract-from-api-cockpit

Ingest MUST decode every request and encode every response with the types and `Validate`
methods of `github.com/sneat-dev/wb/api/cockpit`, and with `cockpit.Decode` and its bounds. A request
that fails `Validate` is answered `422` with no body text beyond a stable error code. Ingest
defines no request or response shape of its own for these routes.

#### REQ: schema-version-gate

Ingest MUST accept the `schema_version` values it supports, from a configured minimum up to
`cockpit.SchemaVersion`. A request with a version outside that range is answered `426` with a
`cockpit.SchemaUnsupported` body naming the minimum
(cockpit-connect#req:wire-contract-versioned).

#### REQ: status-codes

Ingest MUST answer failures only with these statuses, which the daemon maps to its typed errors
(cockpit-connect#req:revocation-is-respected):

| Status | When |
|---|---|
| `400` | the body is not JSON, or not gzip where gzip is required |
| `401` | the credential is missing, unknown, revoked, or lacks the route's scope |
| `404` | `DELETE /machines/self` for a machine that no longer exists |
| `413` | the body exceeds a `cockpit.Max*` bound |
| `422` | the body is valid JSON but fails `Validate`, or exceeds the machine's level |
| `426` | REQ:schema-version-gate |
| `429` | REQ:rate-limits, with `Retry-After` in seconds |

Ingest never answers `403` on these routes: the daemon would read it as unreachable and retry,
which is right for a proxy refusal but wrong for an authorisation failure.

### Enrollment

#### REQ: device-authorization

`POST /connect/start` MUST create a pending grant and answer a `cockpit.ConnectStartResponse`, in
the manner of RFC 8628:

- the `device_code` is at least 32 random bytes, encoded URL-safe; only its peppered digest is
  stored;
- the `user_code` is eight characters from an alphabet without look-alikes (no `0`, `O`, `1`,
  `I`, `L`), shown as `XXXX-XXXX`;
- `verification_uri` is `https://cockpit.sneat.dev/connect`, and `verification_uri_complete`
  carries the user code;
- `expires_in` is at most `cockpit.MaxGrantSeconds`, and `interval` is 5 seconds.

The grant stores the request's machine id and name, WB version, operating system, architecture,
detail level, and space hint, as the daemon sent them (cockpit-connect#req:device-code-enrollment).

#### REQ: approval-page

The approval page MUST require a signed-in Sneat user, look the grant up by user code, and show
(cockpit-connect#req:approval-shows-what-is-connecting):

- the machine name and id, WB version, operating system, and architecture;
- the detail level, with one sentence on what it sends and what it withholds;
- the time the grant was started and the time it expires;
- the person's personal space, always selected, and the `team` and `company` spaces where they
  hold `contributor` or above, none selected unless the grant's space hint names one
  (cockpit-connect#req:space-chosen-at-approval);
- for each selected shared space, the share level, preselected to the lower of the space's
  `requested_level` and the machine's detail level.

Approve and Deny are the only actions. A user code that is unknown, expired, or already used
shows one message for all three, so the page cannot be used to probe codes.

#### REQ: approval-is-one-time

Approving MUST, in one transaction:

- ensure the person's personal space and its Cockpit module record
  (cockpit-spaces#req:personal-space-ensured);
- create or update the machine record in the personal space
  (cockpit-spaces#req:machine-owned-in-personal-space);
- create a share for each selected shared space, `pending` where that space requires
  confirmation, else `active` (cockpit-spaces#req:share-record);
- mark the grant approved, bound to the person and the machine;
- append the audit events (cockpit-spaces#req:audit-log).

Approving writes no credential record and does not revoke an existing credential. A grant can
be approved or denied once. Denying marks it denied and stores nothing else.

#### REQ: token-polling

`POST /connect/token` MUST answer, for the device code's grant:

- `authorization_pending` while it awaits a decision;
- `slow_down` when polled faster than `interval`, and add 5 seconds to the interval the grant
  enforces from then on;
- `access_denied` once denied;
- `expired_token` once expired, or when the device code is unknown;
- once approved, a `cockpit.ConnectTokenResponse` with the credential, the machine, the personal
  space id, the shares, and exactly `cockpit.Scopes()`.

On the first poll after approval, in one transaction, Cockpit MUST mint the credential, write its
digest record, revoke the machine's previous credential on a reconnect, update the machine
record's credential digest, and consume the grant. Only the latest approval of a machine can
be picked up; if a later approval supersedes a grant, polling the earlier grant consumes it
and answers `expired_token` without touching the machine or its credential. The credential is
returned once, and any further poll answers `expired_token`.

An approved grant stays consumable for `cockpit.MaxGrantSeconds` after the decision, even past
its `expires_in`, so an approval in the last seconds of a grant still reaches the machine. An
approved grant that is never picked up leaves no credential behind. Grants carry a
`delete_after` time 24 hours after they expire or are consumed, and a Firestore TTL policy
deletes them.

#### REQ: reconnect-rotates

Approving a grant for a machine id that the same person has already connected MUST keep the
machine record and its shares and update the record's facts and detail level
(cockpit-connect#req:reconnect-rotates). When the detail level is lowered, every share above it is
lowered with it and audited. Rotating the credential happens at token pickup, in one
transaction: the previous credential is revoked and replaced with the newly minted one. An
approval that is never picked up leaves the old credential valid. A machine id that another
person has connected is a different machine: machine ids are scoped to their owner.

### Credentials

#### REQ: machine-credential

A machine credential MUST:

- be at least 32 random bytes with a fixed prefix (`scc_`), so leaks are recognisable to secret
  scanners;
- be stored only as an HMAC-SHA256 digest under a server pepper held in Secret Manager, never in
  Firestore and never in logs;
- be stored apart from the machine record, with the owner, the machine, the scopes, the time it
  was issued, and the time it was last used (recorded at most once an hour);
- carry exactly `cockpit.Scopes()` (cockpit-connect#req:credential-scopes).

A credential authorises only requests about its own machine. Each route checks its scope:
`cockpit_snapshot:publish` for the snapshot, `cockpit_heartbeat:write` for the heartbeat, and
`cockpit_machine:read_self` for `GET` and `DELETE /machines/self`.

#### REQ: revocation

A credential MUST stop working, answering `401` from the next request on, when:

- the machine is disconnected (`DELETE /machines/self`) or deleted in Cockpit;
- the machine is reconnected (REQ:reconnect-rotates);
- the owner's Sneat account is deleted or disabled. Ingest checks the account when it
  authenticates a machine, and may cache the answer for up to 10 minutes.

Every machine request is authorised again inside its write transaction: the credential must
still be the machine's current one. A request that races a reconnect therefore answers `401`
and changes nothing.

`DELETE /machines/self` revokes the credential and deletes the machine record, its snapshots,
and its shares (cockpit-spaces#req:snapshot-stored-once, cockpit-connect#req:disconnect-revokes).
It answers `204`, and `404` once the machine is already gone.

### Snapshots and heartbeats

#### REQ: snapshot-acceptance

`PUT /machines/self/snapshot` MUST:

1. refuse a compressed body over `cockpit.MaxCompressedSnapshotBytes`, and stop decompressing at
   `cockpit.MaxDecodedSnapshotBytes`, with `413`;
2. decode and validate the `cockpit.SnapshotRequest`;
3. refuse a `detail` above the machine's recorded detail level, with `422`;
4. at `repositories` detail, refuse an envelope that carries a field the level withholds,
   with `422`. The check is `cockpit.CheckLevel` in `api/cockpit`, the same definition the daemon's
   reduction is tested against, so Cockpit carries no copy of the list
   (cockpit-spaces#req:snapshot-stored-once);
5. refuse a `task_key_id` that differs from the machine's recorded one, with `422`, unless the
   machine has none yet, in which case it is recorded;
6. answer `200` with the existing receipt, writing nothing, when `hash` equals the latest
   accepted hash;
7. otherwise store the snapshot as the latest, append it to history, update the machine record's
   hash and time, and answer a `cockpit.SnapshotReceipt`.

Ingest stores the envelope gzip-compressed. When a `full` request carries `repositories_envelope`,
Ingest stores it gzip-compressed in the latest snapshot only (never in history), and the 900 KiB
compressed cap applies to the sum of both compressed envelopes so the Firestore document stays
below 1 MiB. An envelope over the cap on its own is refused with `413`; when only the sum is over,
Ingest stores the envelope without the copy and accepts the snapshot. History entries carry an `expire_at` of
`snapshot_history_days` after they are written, and a Firestore TTL policy deletes them. Ingest
stores the envelope as the machine sent it. It never adds, joins, or infers anything the machine
withheld.

#### REQ: heartbeat-acceptance

`POST /machines/self/heartbeat` MUST validate the `cockpit.HeartbeatRequest` and update only the
machine record's last heartbeat time, WB version, heartbeat interval, and last error, then answer
`204`. A heartbeat never writes snapshot history. Ingest writes at most once a minute per machine
and answers `204` without writing in between, except that a changed `last_error` is written
immediately inside the throttle window.

#### REQ: machine-self

`GET /machines/self` MUST answer a `cockpit.MachineSelf` from the machine record and its shares,
with each share's current state.

### Operations

#### REQ: rate-limits

Ingest MUST limit, per credential:

- snapshots to 12 an hour, with bursts of 3;
- heartbeats to 4 a minute;

and, per client address:

- `POST /connect/start` to 10 an hour;
- `POST /connect/token` to the grant's interval (REQ:token-polling).

It limits the approval page's `GET /connect/grant` and `POST /connect/decide` to 30 an hour per
signed-in user and 60 an hour per client address, so user codes cannot be guessed (RFC 8628
§5.1). It limits `GET /v0/cockpit/spaces` and `GET /v0/cockpit/spaces/{space}/fleet` together (one
`fleet_read` bucket) to 120 a minute per signed-in user, with bursts of 20. The client address is `CF-Connecting-IP` on a request that passed the
origin-secret check, and the connection's address otherwise. `X-Forwarded-For` is never trusted.

Over a limit it answers `429` with `Retry-After`. The daemon's own cadence (a snapshot only on
change and at most once per minimum interval, a heartbeat every few minutes) never reaches these
limits (cockpit-connect#req:publishing-never-blocks-local-work).

#### REQ: no-content-in-logs

Ingest MUST NOT log request bodies, credentials, device codes, user codes, or envelope content.
A log line about a request names the route, the status, the machine id's digest, and the
latency.

#### REQ: hosting

Ingest MUST run as the `cockpit` extension, built in this repository's `backend/` Go module
(`github.com/sneat-dev/cockpit/backend`) and mounted by `sneat-co/sneat-go`. sneat-go only wires it:
its AGENTS.md forbids domain logic and persistence in the host. The extension accepts requests on the
`api.sneat.cloud` API host and checks an origin secret header the same way the workbench
extension checks its own (while registering `cockpit.sneat.dev` as its known host for CORS). Local development hosts skip the origin secret only when
`COCKPIT_ALLOW_LOCAL_HOSTS=true` is set. It depends on `github.com/sneat-dev/wb/api/cockpit` and on nothing else
from `wb`.

## Acceptance Criteria

### AC: connect-end-to-end

**Requirements:** cockpit-ingest#req:device-authorization, cockpit-ingest#req:approval-page, cockpit-ingest#req:approval-is-one-time, cockpit-ingest#req:token-polling, cockpit-ingest#req:machine-credential

A daemon starts a grant, and the person approves it on the page with one team space selected.
The next poll returns a credential with exactly the three scopes, the personal space, and one
share at the preselected level. A second poll answers `expired_token`. Firestore holds the
credential's digest and nothing from which the credential can be recovered.

### AC: denied-and-expired

**Requirements:** cockpit-ingest#req:token-polling, cockpit-ingest#req:approval-page

A denied grant polls `access_denied` and stores no machine. An unapproved grant polls
`expired_token` after `expires_in`. Unknown, expired, and used user codes show the same page
message.

### AC: reconnect-and-disconnect

**Requirements:** cockpit-ingest#req:reconnect-rotates, cockpit-ingest#req:revocation

Reconnecting a machine makes its old credential answer `401` and keeps its shares.
Disconnecting it makes the new credential answer `401`, deletes its snapshots and shares, and a
second `DELETE` answers `404`.

### AC: level-enforced-on-ingest

**Requirements:** cockpit-ingest#req:snapshot-acceptance, cockpit-ingest#req:contract-from-api-cockpit

A machine connected at `repositories` is refused, with `422`, a snapshot declared `full` and a
`repositories` snapshot that carries a task name. A repeated hash writes nothing.

### AC: bounded-and-limited

**Requirements:** cockpit-ingest#req:snapshot-acceptance, cockpit-ingest#req:rate-limits, cockpit-ingest#req:status-codes, cockpit-ingest#req:schema-version-gate

A body over either size bound answers `413` without being stored. A schema version above the
server's answers `426` with the minimum. A thirteenth snapshot within an hour answers `429`
with `Retry-After`. No route answers `403`.

### AC: nothing-secret-logged

**Requirements:** cockpit-ingest#req:no-content-in-logs, cockpit-ingest#req:machine-credential

A full connect, publish, heartbeat, and disconnect journey run with logs captured contains no
credential, device code, user code, or envelope field.

## Open Questions

None at this time.

---
*This document follows the https://specscore.md/feature-specification*
