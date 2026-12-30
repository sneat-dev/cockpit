# Sneat Cockpit Backend (`github.com/sneat-dev/cockpit/backend`)

This Go module implements the `cockpit` extension for Sneat Cockpit (`spec/features/cockpit-ingest` and the Ingest-owned records of `spec/features/cockpit-spaces`). `sneat-co/sneat-go` mounts `cockpitext.Extension()` and only wires host configuration.

## Cockpit appearance

The browser reads `GET /v0/cockpit/preferences/theme` with a Firebase ID token in
the Authorization bearer header. A new account receives `{}`. To save a theme,
send `PUT` to the same URL with a body such as `{"theme":"dark"}`. The available
choices are `system`, `light`, and `dark`. Success returns the saved choice.
Both methods return `Cache-Control: private, no-store`.

The backend selects `users/{verifiedFirebaseUID}/ext/cockpit/preferences/appearance`
using the authenticated viewer. The Firestore document contains only the theme.
Signed-out choices remain in browser storage. The browser caches signed-in
choices separately per account. A failed account save can be retried from the
switcher or on the next sign-in to that account.

Cross-device settings require the host to run a backend version containing this
route. The switcher reports when account synchronization is unavailable.

## Saved repositories

The authenticated route `/v0/cockpit/preferences/repositories` accepts the same
Firebase bearer token as the appearance route. `GET` returns the account's
`{version, repositories}` snapshot. `PUT` saves one coordinate, for example
`{"host":"github.com","org":"sneat-dev","repo":"cockpit"}`. Remove it with
`DELETE /v0/cockpit/preferences/repositories?host=github.com&org=sneat-dev&repo=cockpit`.
All three methods return the current snapshot with private, no-store caching.

The backend normalizes GitHub coordinates to lowercase and updates the verified
user's `users/{uid}/ext/cockpit/preferences/repositories` document transactionally.
A membership change increments the version. Duplicate saves and repeated
removals are idempotent. Each account can save up to 100 repositories. This
preference stores coordinates only and grants no repository access.

Signed-out saves stay in this browser. Signed-in edits are cached separately
for each Firebase UID. Pending edits retry on reconnect, manual reload or
the next sign-in to that account. Cross-device updates require a host release
containing this route.

## MessageBoard decisions pilot

The authenticated Cockpit route uses one selected space at a time. It reads
`GET /v0/cockpit/messageboard/{space}/pending`, `/history`, `/inbox` and
`/threads/{question}`. List cursors are bound to the caller's effective grant
and exact view. Session history accepts `?session={id}`. An agent can ask
through `POST /ask` and wait for an existing question through
`GET /threads/{question}/wait?timeout={seconds}`, with a maximum of 25 seconds.
Agent requests carry exactly one `X-WB-Session-ID` matching the session bound
to the verified credential. Browser requests omit that header. The credential
and transactional authority determine access. Thread mutations accept an
idempotency key and return a durable receipt.
The existing Cockpit extension serves this namespace with an unavailable
response until the host explicitly supplies an isolated MessageBoard service.

The host prerequisite is an independently qualified DALgo driver, a same-
transaction authority for space continuity, agent delegation and browser
sessions, and a commit and revocation listener that covers every writer.
The existing Cockpit space-role check alone cannot establish continuity.
The pilot service is limited to direct questions, clarification, decisions,
history and entry notifications. Human CLI confirmations, enrollment, group
delivery and provider activation require their own integration work.

The synthetic contract suite exercises the same extension, route and service
in process. Set `COCKPIT_MESSAGEBOARD_LOOPBACK=1` for the HTTP journey over an
OS-assigned loopback port. Its DALgo memory adapter is a test fixture.
The repository's prepared Firestore adapter still requires isolated driver
and authority qualification for MessageBoard.

## GitHub App installations

`POST /v0/cockpit/github/installations/link` takes `{installation_id, code}`. An
installation ID is not a secret, so the code has to prove the user's access: it
comes from GitHub's sign-in page, and the backend uses it once to ask GitHub, as
that user, whether they can see the installation. The user's token is not stored.

- The owner of the account sees all its repositories in the installation.
  Anyone else sees the public ones and those they could read on GitHub when they
  linked it. Linking again refreshes that list, for example after somebody gains
  or loses access to a repository.
- Links made before this check have no recorded access. They return nothing, and
  `GET /v0/cockpit/github/installations` lists them in
  `unverified_installation_ids` so that the web app can ask to link them again.
- **Linking is off.** The host does not set `EnableInstallationLinks`, so nobody
  can link an installation and saved links return nothing, whatever the
  environment says. A link records what the user could read once. Before turning
  it on, access has to follow GitHub: people who leave, repositories that are
  removed, renamed or change visibility, and installations that are deleted.
- After that, linking also needs both OAuth settings below.
  The GitHub App must list `https://cockpit.sneat.dev/github-app/setup` as a
  callback URL, as well as its setup URL.

## Hosting & Origin Secret

- **API host:** `api.sneat.cloud` (accepted directly or via Cloud Run forwarding).
- **Web host (CORS & verification URI):** `cockpit.sneat.dev` (`const4cockpit.KnownHost` registered with `extension.RegisterKnownHosts` so `sneat-go-host` CORS allows `https://cockpit.sneat.dev`, and `const4cockpit.VerificationURI` points to `https://cockpit.sneat.dev/connect`).
- **Cloud Run proxy forwarding:** requests to `*.run.app` with a single `X-Forwarded-Host` naming `api.sneat.cloud` are accepted when authenticated by the origin secret.
- **Origin secret header:** `X-Cockpit-Origin-Secret`, compared in constant time against `COCKPIT_ORIGIN_SECRET`. Requests with a missing or invalid secret receive `404`.
- **Local development hosts:** `localhost`, `127.0.0.1`, `::1`, and `local-api.sneat.ws` bypass the origin-secret check **only** when `COCKPIT_ALLOW_LOCAL_HOSTS=true` (dev only). Otherwise they are refused with `404` like any other host.
- **Client IP trust:** `CF-Connecting-IP` is used for per-IP rate limits only when `X-Cockpit-Origin-Secret` was verified; otherwise `RemoteAddr` is used. `X-Forwarded-For` is never trusted.
- **Mounted routes:** `GET`, `POST`, `PUT`, `DELETE` on `/v0/cockpit/*path` (`OPTIONS` is intentionally omitted so `httprouter` delegates browser CORS preflights to `GlobalOPTIONS` in `sneat-go-host`).

## Environment Variables & Secrets

| Variable | Secret? | Description |
|---|---|---|
| `COCKPIT_ORIGIN_SECRET` | Yes (Secret Manager) | Shared secret presented by Cloudflare in `X-Cockpit-Origin-Secret`. Must be non-empty on non-local hosts. |
| `COCKPIT_MACHINE_CREDENTIAL_PEPPER` | Yes (Secret Manager) | Standard base64-encoded random pepper of at least 32 bytes, used for HMAC-SHA256 digests of machine credentials (`scc_...`), device codes, user codes, and log machine digests. |
| `COCKPIT_MIN_SCHEMA_VERSION` | No | Optional minimum accepted `schema_version` (integer `>= 1`, defaults to `cockpit.SchemaVersion`). Requests outside `[COCKPIT_MIN_SCHEMA_VERSION, cockpit.SchemaVersion]` receive `426 Upgrade Required`. |
| `COCKPIT_ALLOW_LOCAL_HOSTS` | No (dev only) | Set to `true` only in local development to allow `localhost` / loopback hosts without `X-Cockpit-Origin-Secret`. Must be unset or `false` in production. |
| `SNEAT_DEV_GITHUB_OAUTH_CLIENT_ID` | No | Client ID of the Sneat.dev GitHub App. |
| `SNEAT_DEV_GITHUB_OAUTH_CLIENT_SECRET` | Yes (Secret Manager) | Client secret of the same App. |

## Firestore TTL Policies

Configure the following two Firestore TTL policies in the `sneat` database (in addition to the programmatic `CleanupExpiredGrants` and `PruneSnapshotHistory` functions):

| Collection group | TTL field | Purpose |
|---|---|---|
| `cockpit_grants` | `delete_after` | Deletes expired, denied, or consumed device-authorization grants (`ext/cockpit/cockpit_grants/{digest}`) 24 hours after expiry/consumption. |
| `cockpit_snapshot_history` | `expire_at` | Deletes historical machine snapshots (`spaces/{personal}/ext/cockpit/machines/{machine}/cockpit_snapshot_history/{id}`) after the longest active `snapshot_history_days` window (default 30, max 90 days). |

## Package Layout

| Package | Responsibility |
|---|---|
| `const4cockpit` | Extension ID, collection names, env vars, headers, and protocol/limit constants |
| `dbo4cockpit` | Firestore/dalgo record types and `Validate()` methods |
| `dal4cockpit` | dalgo keys (`spaces/{space}/ext/cockpit/...`, `ext/cockpit/cockpit_grants`, `ext/cockpit/cockpit_credentials`) and typed access |
| `spaces4cockpit` | Production `facade4cockpit.Spaces` adapter over Sneat `userus`/`spaceus` records and Cockpit space module settings |
| `facade4cockpit` | Ports (`Clock`, `Viewer`, `Spaces`, `AccountStatus`, `Limiter`) and transactional enrollment, approval, credential, snapshot, heartbeat, and pruning services |
| `api4cockpit` | HTTP handlers, streaming schema-version gate, size bounds, gzip handling, rate limiting, and sanitized logging |
| `cockpitext` | `Extension()`, host/origin-secret checks, retryable lazy Firestore init, pepper parser, and Firebase viewer & account status adapters |

## Sneat Space Role Mapping (`spaces4cockpit`)

Share eligibility is read authoritatively from `spaces/{space}`, `spaces/{space}/ext/contactus` (`UserIDs` and the user's contact brief), and `spaces/{space}/ext/contactus/contacts/{cid}` (`status == active`), and re-verified inside the approval transaction via `MemberRoleTx`. `users/{uid}.spaces` is used only to list candidate space IDs, never as an authority source.

Sneat's `const4contactus` roles are mapped to Cockpit's five-step role ladder (`owner > admin > contributor > spectator > excluded`):

- `excluded`, `ex-member` → `excluded` (deny override regardless of other roles)
- `owner` → `owner` (eligible to share)
- `admin` → `admin` (eligible to share)
- `contributor` → `contributor` (eligible to share)
- `spectator`, `member` → `spectator` (may view, cannot share)
- `creator`, `customer`, `adult`, `child`, unknown, or empty → `excluded` (`creator` maps to nothing because Sneat never removes it when a founder is demoted)

## Open Integration Notes

- **Personal space creation host requirement:** `spaces4cockpit.Adapter.EnsurePersonalSpace` delegates to `facade4spaceus.CreateSpace`, which requires the host (`sneat-go`) to have registered `contactus`'s `ContactusSpaceContributor` at startup (done by `contactus.Extension()`). If unregistered, personal space creation fails closed.
- **Personal space creation and authority admission:** Users enrolled in Sneat's authority system (`ext/auth/authorityPrincipals/{uid}`) require a verified native authority admission on the context to create a new space. Because Cockpit handlers only hold a plain user ID, `EnsurePersonalSpace` fails closed with `spaces4cockpit: personal space requires authority admission; create it in Sneat first` when such a user has no personal space yet. `POST /v0/cockpit/connect/decide` answers this as `409 personal_space_required`, and a signed-in user without an active Sneat user record as `409 account_unavailable`.
- **Rate limiter:** `facade4cockpit.TokenBucketLimiter` enforces per-credential, per-user, and per-IP quotas in process (self-evicting idle entries and capped at 100k entries). Replacing it with a cross-instance limiter (Firestore sharded counters, Memorystore, or Cloud Armor) is tracked as an open question in `spec/plans/cockpit-server/README.md`.

## End-to-End Journey Test (`//go:build e2e`)

`journey/journey_e2e_test.go` exercises the full Cockpit journey against a real `wb` CLI and daemon (`wb cockpit connect` → approval via `GET /v0/cockpit/connect/grant` and `POST /v0/cockpit/connect/decide` → daemon startup & automatic `repositories`-detail publish → `wb cockpit status` → `wb cockpit push` with throughput → `wb cockpit disconnect` and `401` on the revoked credential).

It is guarded by `//go:build e2e` so the default `go test ./...` stays fast and hermetic.

```sh
cd backend
go test -tags e2e -count=1 -run Journey -v ./...
```

Notes:
- **Storage:** Instead of running the Firestore emulator, the test runs an in-memory `dalgo2memory` (`FirestoreProfile`) database wrapped with `firestorepolicy.ProtectRootCollections` behind the real `facade4cockpit`/`api4cockpit`/`cockpitext` HTTP stack on a loopback `httptest` server (with local hosts allowed, matching `COCKPIT_ALLOW_LOCAL_HOSTS=true`).
- **`wb` binary:** Built automatically into a temporary directory from the exact `github.com/sneat-dev/wb` module version pinned in `go.mod` (located via `go list -m -f '{{.Dir}}' github.com/sneat-dev/wb`).
- **Isolation:** The daemon and CLI run with isolated `HOME`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME`, `WB_PROJECTS_ROOT`, loopback listen port, and a tiny temporary git fleet; no network beyond localhost is used, and all child processes are stopped and cleaned up in `t.Cleanup`.

## Public CI

Cockpit CI vets, tests and builds every default Go package. The shared coverage
check reads the same test profile and enforces 2,899 of 3,124 statements as an
exact ratio. Raise the workflow minimum when coverage improves.

The public runner uses a temporary copy of the module files and replaces only
the private Sneat host dependency with `../.github/fixtures/go-host`. The
fixture supplies a demo project ID and rejects authentication. Tests inject
their own token verifiers. This verifies Cockpit code, including its host
adapters, without exposing credentials to pull requests. To check compatibility
with the real host, run `go test ./...` with private module access. The regular
module files and deployment builds never select the fixture.
