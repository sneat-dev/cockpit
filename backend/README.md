# Sneat Dev Desk Backend (`github.com/sneat-dev/desk/backend`)

This Go module implements the `desk` extension for Sneat Dev Desk (`spec/features/desk-ingest` and the Ingest-owned records of `spec/features/desk-spaces`). `sneat-co/sneat-go` mounts `deskext.Extension()` and only wires host configuration.

## Hosting & Origin Secret

- **Known host:** `desk.sneat.dev` (plus `localhost`, `127.0.0.1`, `::1`, and `local-api.sneat.ws` for local development and tests).
- **Cloud Run proxy forwarding:** requests to `*.run.app` with a single `X-Forwarded-Host: desk.sneat.dev` header are accepted when authenticated by the origin secret.
- **Origin secret header:** `X-Desk-Origin-Secret`, compared in constant time against `DESK_ORIGIN_SECRET`. Requests to non-local hosts with a missing or invalid secret receive `404`.
- **Mounted routes:** `GET`, `POST`, `PUT`, `DELETE`, `OPTIONS` on `/v0/desk/*path`.

## Environment Variables & Secrets

| Variable | Secret? | Description |
|---|---|---|
| `DESK_ORIGIN_SECRET` | Yes (Secret Manager) | Shared secret presented by Cloudflare in `X-Desk-Origin-Secret`. Must be non-empty on non-local hosts. |
| `DESK_MACHINE_CREDENTIAL_PEPPER` | Yes (Secret Manager) | Standard base64-encoded random pepper of at least 32 bytes, used for HMAC-SHA256 digests of machine credentials (`sdd_...`), device codes, user codes, and log machine digests. |
| `DESK_MIN_SCHEMA_VERSION` | No | Optional minimum accepted `schema_version` (integer `>= 1`, defaults to `desk.SchemaVersion`). Requests outside `[DESK_MIN_SCHEMA_VERSION, desk.SchemaVersion]` receive `426 Upgrade Required`. |

## Package Layout

| Package | Responsibility |
|---|---|
| `const4desk` | Extension ID, collection names, env vars, headers, and protocol/limit constants |
| `dbo4desk` | Firestore/dalgo record types and `Validate()` methods |
| `dal4desk` | dalgo keys (`spaces/{space}/ext/desk/...`, `desk_grants`, `desk_credentials`) and typed access |
| `facade4desk` | Ports (`Clock`, `Viewer`, `Spaces`, `AccountStatus`, `Limiter`) and transactional enrollment, approval, credential, snapshot, heartbeat, and pruning services |
| `api4desk` | HTTP handlers, schema-version gate, size bounds, gzip handling, rate limiting, and sanitized logging |
| `deskext` | `Extension()`, host/origin-secret checks, pepper parser, Firebase viewer adapter, and Spaces adapter stub |

## Open Integration Notes

- **Spaces adapter:** `deskext.UnwiredSpaces` fails closed with `desk: spaces adapter not wired` until `sneat-go` injects a `spaceus`/`userus`-backed `facade4desk.Spaces` implementation.
- **Rate limiter:** `facade4desk.TokenBucketLimiter` enforces per-credential and per-IP quotas in process. Replacing it with a cross-instance limiter (Firestore sharded counters, Memorystore, or Cloud Armor) is tracked as an open question in `spec/plans/desk-server/README.md`.
