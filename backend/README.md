# Sneat Cockpit Backend (`github.com/sneat-co/desk/backend`)

This Go module implements the `desk` extension for Sneat Cockpit (`spec/features/desk-ingest` and the Ingest-owned records of `spec/features/desk-spaces`). `sneat-co/sneat-go` mounts `deskext.Extension()` and only wires host configuration.

## Cockpit appearance

The browser reads `GET /v0/desk/preferences/theme` with a Firebase ID token in
the Authorization bearer header. A new account receives `{}`. To save a theme,
send `PUT` to the same URL with a body such as `{"theme":"dark"}`. The available
choices are `system`, `light`, and `dark`. Success returns the saved choice.
Both methods return `Cache-Control: private, no-store`.

The backend selects `users/{verifiedFirebaseUID}/ext/desk/preferences/appearance`
using the authenticated viewer. The Firestore document contains only the theme.
Signed-out choices remain in browser storage. The browser caches signed-in
choices separately per account. A failed account save can be retried from the
switcher or on the next sign-in to that account.

Cross-device settings require the host to run a backend version containing this
route. The switcher reports when account synchronization is unavailable.

## Saved repositories

The authenticated route `/v0/desk/preferences/repositories` accepts the same
Firebase bearer token as the appearance route. `GET` returns the account's
`{version, repositories}` snapshot. `PUT` saves one coordinate, for example
`{"host":"github.com","org":"sneat-co","repo":"desk"}`. Remove it with
`DELETE /v0/desk/preferences/repositories?host=github.com&org=sneat-co&repo=desk`.
All three methods return the current snapshot with private, no-store caching.

The backend normalizes GitHub coordinates to lowercase and updates the verified
user's `users/{uid}/ext/desk/preferences/repositories` document transactionally.
A membership change increments the version. Duplicate saves and repeated
removals are idempotent. Each account can save up to 100 repositories. This
preference stores coordinates only and grants no repository access.

Signed-out saves stay in this browser. Signed-in edits are cached separately
for each Firebase UID. Pending edits retry on reconnect, manual reload or
the next sign-in to that account. Cross-device updates require a host release
containing this route.

## Hosting & Origin Secret

- **Known hosts:** `cockpit.sneat.dev` and `desk.sneat.dev` (existing clients). Newly issued verification links always use the canonical Cockpit origin.
- **Cloud Run proxy forwarding:** requests to `*.run.app` with a single `X-Forwarded-Host` naming either known host are accepted when authenticated by the origin secret.
- **Origin secret header:** `X-Desk-Origin-Secret`, compared in constant time against `DESK_ORIGIN_SECRET`. Requests with a missing or invalid secret receive `404`.
- **Local development hosts:** `localhost`, `127.0.0.1`, `::1`, and `local-api.sneat.ws` bypass the origin-secret check **only** when `DESK_ALLOW_LOCAL_HOSTS=true` (dev only). Otherwise they are refused with `404` like any other host.
- **Client IP trust:** `CF-Connecting-IP` is used for per-IP rate limits only when `X-Desk-Origin-Secret` was verified; otherwise `RemoteAddr` is used. `X-Forwarded-For` is never trusted.
- **Mounted routes:** `GET`, `POST`, `PUT`, `DELETE`, `OPTIONS` on `/v0/desk/*path`.

## Environment Variables & Secrets

| Variable | Secret? | Description |
|---|---|---|
| `DESK_ORIGIN_SECRET` | Yes (Secret Manager) | Shared secret presented by Cloudflare in `X-Desk-Origin-Secret`. Must be non-empty on non-local hosts. |
| `DESK_MACHINE_CREDENTIAL_PEPPER` | Yes (Secret Manager) | Standard base64-encoded random pepper of at least 32 bytes, used for HMAC-SHA256 digests of machine credentials (`sdd_...`), device codes, user codes, and log machine digests. |
| `DESK_MIN_SCHEMA_VERSION` | No | Optional minimum accepted `schema_version` (integer `>= 1`, defaults to `desk.SchemaVersion`). Requests outside `[DESK_MIN_SCHEMA_VERSION, desk.SchemaVersion]` receive `426 Upgrade Required`. |
| `DESK_ALLOW_LOCAL_HOSTS` | No (dev only) | Set to `true` only in local development to allow `localhost` / loopback hosts without `X-Desk-Origin-Secret`. Must be unset or `false` in production. |

## Firestore TTL Policies

Configure the following two Firestore TTL policies in the `sneat` database (in addition to the programmatic `CleanupExpiredGrants` and `PruneSnapshotHistory` functions):

| Collection group | TTL field | Purpose |
|---|---|---|
| `desk_grants` | `delete_after` | Deletes expired, denied, or consumed device-authorization grants (`ext/desk/desk_grants/{digest}`) 24 hours after expiry/consumption. |
| `desk_snapshot_history` | `expire_at` | Deletes historical machine snapshots (`spaces/{personal}/ext/desk/machines/{machine}/desk_snapshot_history/{id}`) after the longest active `snapshot_history_days` window (default 30, max 90 days). |

## Package Layout

| Package | Responsibility |
|---|---|
| `const4desk` | Extension ID, collection names, env vars, headers, and protocol/limit constants |
| `dbo4desk` | Firestore/dalgo record types and `Validate()` methods |
| `dal4desk` | dalgo keys (`spaces/{space}/ext/desk/...`, `ext/desk/desk_grants`, `ext/desk/desk_credentials`) and typed access |
| `spaces4desk` | Production `facade4desk.Spaces` adapter over Sneat `userus`/`spaceus` records and Cockpit space module settings |
| `facade4desk` | Ports (`Clock`, `Viewer`, `Spaces`, `AccountStatus`, `Limiter`) and transactional enrollment, approval, credential, snapshot, heartbeat, and pruning services |
| `api4desk` | HTTP handlers, streaming schema-version gate, size bounds, gzip handling, rate limiting, and sanitized logging |
| `deskext` | `Extension()`, host/origin-secret checks, retryable lazy Firestore init, pepper parser, and Firebase viewer & account status adapters |

## Sneat Space Role Mapping (`spaces4desk`)

Share eligibility is read authoritatively from `spaces/{space}`, `spaces/{space}/ext/contactus` (`UserIDs` and the user's contact brief), and `spaces/{space}/ext/contactus/contacts/{cid}` (`status == active`), and re-verified inside the approval transaction via `MemberRoleTx`. `users/{uid}.spaces` is used only to list candidate space IDs, never as an authority source.

Sneat's `const4contactus` roles are mapped to Cockpit's five-step role ladder (`owner > admin > contributor > spectator > excluded`):

- `excluded`, `ex-member` → `excluded` (deny override regardless of other roles)
- `owner` → `owner` (eligible to share)
- `admin` → `admin` (eligible to share)
- `contributor` → `contributor` (eligible to share)
- `spectator`, `member` → `spectator` (may view, cannot share)
- `creator`, `customer`, `adult`, `child`, unknown, or empty → `excluded` (`creator` maps to nothing because Sneat never removes it when a founder is demoted)

## Open Integration Notes

- **Personal space creation host requirement:** `spaces4desk.Adapter.EnsurePersonalSpace` delegates to `facade4spaceus.CreateSpace`, which requires the host (`sneat-go`) to have registered `contactus`'s `ContactusSpaceContributor` at startup (done by `contactus.Extension()`). If unregistered, personal space creation fails closed.
- **Personal space creation and authority admission:** Users enrolled in Sneat's authority system (`ext/auth/authorityPrincipals/{uid}`) require a verified native authority admission on the context to create a new space. Because Cockpit handlers only hold a plain user ID, `EnsurePersonalSpace` fails closed with `spaces4desk: personal space requires authority admission; create it in Sneat first` when such a user has no personal space yet.
- **Rate limiter:** `facade4desk.TokenBucketLimiter` enforces per-credential, per-user, and per-IP quotas in process (self-evicting idle entries and capped at 100k entries). Replacing it with a cross-instance limiter (Firestore sharded counters, Memorystore, or Cloud Armor) is tracked as an open question in `spec/plans/desk-server/README.md`.

## End-to-End Journey Test (`//go:build e2e`)

`journey/journey_e2e_test.go` exercises the full Cockpit journey against a real `wb` CLI and daemon (`wb desk connect` → approval via `GET /v0/desk/connect/grant` and `POST /v0/desk/connect/decide` → daemon startup & automatic `repositories`-detail publish → `wb desk status` → `wb desk push` with throughput → `wb desk disconnect` and `401` on the revoked credential).

It is guarded by `//go:build e2e` so the default `go test ./...` stays fast and hermetic.

```sh
cd backend
go test -tags e2e -count=1 -run Journey -v ./...
```

Notes:
- **Storage:** Instead of running the Firestore emulator, the test runs an in-memory `dalgo2memory` (`FirestoreProfile`) database wrapped with `firestorepolicy.ProtectRootCollections` behind the real `facade4desk`/`api4desk`/`deskext` HTTP stack on a loopback `httptest` server (with local hosts allowed, matching `DESK_ALLOW_LOCAL_HOSTS=true`).
- **`wb` binary:** Built automatically into a temporary directory from the exact `github.com/sneat-dev/wb` module version pinned in `go.mod` (located via `go list -m -f '{{.Dir}}' github.com/sneat-dev/wb`).
- **Isolation:** The daemon and CLI run with isolated `HOME`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME`, `WB_PROJECTS_ROOT`, loopback listen port, and a tiny temporary git fleet; no network beyond localhost is used, and all child processes are stopped and cleaned up in `t.Cleanup`.
