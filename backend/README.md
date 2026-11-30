# Sneat Dev Console Backend (`github.com/sneat-co/console/backend`)

This Go module implements the `console` extension for Sneat Dev Console (`spec/features/console-ingest` and the Ingest-owned records of `spec/features/console-spaces`). `sneat-co/sneat-go` mounts `consoleext.Extension()` and only wires host configuration.

## Hosting & Origin Secret

- **Known host:** `console.sneat.dev`.
- **Cloud Run proxy forwarding:** requests to `*.run.app` with a single `X-Forwarded-Host: console.sneat.dev` header are accepted when authenticated by the origin secret.
- **Origin secret header:** `X-Console-Origin-Secret`, compared in constant time against `CONSOLE_ORIGIN_SECRET`. Requests with a missing or invalid secret receive `404`.
- **Local development hosts:** `localhost`, `127.0.0.1`, `::1`, and `local-api.sneat.ws` bypass the origin-secret check **only** when `CONSOLE_ALLOW_LOCAL_HOSTS=true` (dev only). Otherwise they are refused with `404` like any other host.
- **Client IP trust:** `CF-Connecting-IP` is used for per-IP rate limits only when `X-Console-Origin-Secret` was verified; otherwise `RemoteAddr` is used. `X-Forwarded-For` is never trusted.
- **Mounted routes:** `GET`, `POST`, `PUT`, `DELETE`, `OPTIONS` on `/v0/console/*path`.

## Environment Variables & Secrets

| Variable | Secret? | Description |
|---|---|---|
| `CONSOLE_ORIGIN_SECRET` | Yes (Secret Manager) | Shared secret presented by Cloudflare in `X-Console-Origin-Secret`. Must be non-empty on non-local hosts. |
| `CONSOLE_MACHINE_CREDENTIAL_PEPPER` | Yes (Secret Manager) | Standard base64-encoded random pepper of at least 32 bytes, used for HMAC-SHA256 digests of machine credentials (`sdd_...`), device codes, user codes, and log machine digests. |
| `CONSOLE_MIN_SCHEMA_VERSION` | No | Optional minimum accepted `schema_version` (integer `>= 1`, defaults to `console.SchemaVersion`). Requests outside `[CONSOLE_MIN_SCHEMA_VERSION, console.SchemaVersion]` receive `426 Upgrade Required`. |
| `CONSOLE_ALLOW_LOCAL_HOSTS` | No (dev only) | Set to `true` only in local development to allow `localhost` / loopback hosts without `X-Console-Origin-Secret`. Must be unset or `false` in production. |

## Firestore TTL Policies

Configure the following two Firestore TTL policies in the `sneat` database (in addition to the programmatic `CleanupExpiredGrants` and `PruneSnapshotHistory` functions):

| Collection group | TTL field | Purpose |
|---|---|---|
| `console_grants` | `delete_after` | Deletes expired, denied, or consumed device-authorization grants (`ext/console/console_grants/{digest}`) 24 hours after expiry/consumption. |
| `console_snapshot_history` | `expire_at` | Deletes historical machine snapshots (`spaces/{personal}/ext/console/machines/{machine}/console_snapshot_history/{id}`) after the longest active `snapshot_history_days` window (default 30, max 90 days). |

## Package Layout

| Package | Responsibility |
|---|---|
| `const4console` | Extension ID, collection names, env vars, headers, and protocol/limit constants |
| `dbo4console` | Firestore/dalgo record types and `Validate()` methods |
| `dal4console` | dalgo keys (`spaces/{space}/ext/console/...`, `ext/console/console_grants`, `ext/console/console_credentials`) and typed access |
| `spaces4console` | Production `facade4console.Spaces` adapter over Sneat `userus`/`spaceus` records and Console space module settings |
| `facade4console` | Ports (`Clock`, `Viewer`, `Spaces`, `AccountStatus`, `Limiter`) and transactional enrollment, approval, credential, snapshot, heartbeat, and pruning services |
| `api4console` | HTTP handlers, streaming schema-version gate, size bounds, gzip handling, rate limiting, and sanitized logging |
| `consoleext` | `Extension()`, host/origin-secret checks, retryable lazy Firestore init, pepper parser, and Firebase viewer & account status adapters |

## Sneat Space Role Mapping (`spaces4console`)

Share eligibility is read authoritatively from `spaces/{space}`, `spaces/{space}/ext/contactus` (`UserIDs` and the user's contact brief), and `spaces/{space}/ext/contactus/contacts/{cid}` (`status == active`), and re-verified inside the approval transaction via `MemberRoleTx`. `users/{uid}.spaces` is used only to list candidate space IDs, never as an authority source.

Sneat's `const4contactus` roles are mapped to Console's five-step role ladder (`owner > admin > contributor > spectator > excluded`):

- `excluded`, `ex-member` → `excluded` (deny override regardless of other roles)
- `owner` → `owner` (eligible to share)
- `admin` → `admin` (eligible to share)
- `contributor` → `contributor` (eligible to share)
- `spectator`, `member` → `spectator` (may view, cannot share)
- `creator`, `customer`, `adult`, `child`, unknown, or empty → `excluded` (`creator` maps to nothing because Sneat never removes it when a founder is demoted)

## Open Integration Notes

- **Personal space creation host requirement:** `spaces4console.Adapter.EnsurePersonalSpace` delegates to `facade4spaceus.CreateSpace`, which requires the host (`sneat-go`) to have registered `contactus`'s `ContactusSpaceContributor` at startup (done by `contactus.Extension()`). If unregistered, personal space creation fails closed.
- **Personal space creation and authority admission:** Users enrolled in Sneat's authority system (`ext/auth/authorityPrincipals/{uid}`) require a verified native authority admission on the context to create a new space. Because Console handlers only hold a plain user ID, `EnsurePersonalSpace` fails closed with `spaces4console: personal space requires authority admission; create it in Sneat first` when such a user has no personal space yet.
- **Rate limiter:** `facade4console.TokenBucketLimiter` enforces per-credential, per-user, and per-IP quotas in process (self-evicting idle entries and capped at 100k entries). Replacing it with a cross-instance limiter (Firestore sharded counters, Memorystore, or Cloud Armor) is tracked as an open question in `spec/plans/console-server/README.md`.

## End-to-End Journey Test (`//go:build e2e`)

`journey/journey_e2e_test.go` exercises the full Console journey against a real `wb` CLI and daemon (`wb console connect` → approval via `GET /v0/console/connect/grant` and `POST /v0/console/connect/decide` → daemon startup & automatic `repositories`-detail publish → `wb console status` → `wb console push` with throughput → `wb console disconnect` and `401` on the revoked credential).

It is guarded by `//go:build e2e` so the default `go test ./...` stays fast and hermetic.

```sh
cd backend
go test -tags e2e -count=1 -run Journey -v ./...
```

Notes:
- **Storage:** Instead of running the Firestore emulator, the test runs an in-memory `dalgo2memory` (`FirestoreProfile`) database wrapped with `firestorepolicy.ProtectRootCollections` behind the real `facade4console`/`api4console`/`consoleext` HTTP stack on a loopback `httptest` server (with local hosts allowed, matching `CONSOLE_ALLOW_LOCAL_HOSTS=true`).
- **`wb` binary:** Built automatically into a temporary directory from the exact `github.com/sneat-dev/wb` module version pinned in `go.mod` (located via `go list -m -f '{{.Dir}}' github.com/sneat-dev/wb`).
- **Isolation:** The daemon and CLI run with isolated `HOME`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME`, `WB_PROJECTS_ROOT`, loopback listen port, and a tiny temporary git fleet; no network beyond localhost is used, and all child processes are stopped and cleaned up in `t.Cleanup`.
