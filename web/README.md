# Sneat Dev Desk Web App (`web/`)

Nx + pnpm Angular 22 / Ionic 9 workspace for [desk.sneat.dev](https://desk.sneat.dev).

This first slice delivers the signed-in app shell, Sneat/Firebase authentication (`auth.sneat.co`), the signed-in home page (`/`), and the device-code approval page (`/connect` and `/connect?code=XXXX-XXXX`).

## Local development

Prerequisites: Node.js 22+ and pnpm 11+.

```sh
cd web
pnpm install
pnpm serve
```

The Angular dev server runs on `http://localhost:4200`.

### API proxy configuration

Production Desk API requests go to same-origin `/v0/` (via the dedicated `DESK_API_BASE_URL` token in `apps/desk-app/src/app/connect/desk-connect-api.service.ts`). The global `@sneat/api` `SneatApiBaseUrl` token is NOT overridden so shared Sneat services (such as `SneatUserService` and `users/init_user_record`) continue calling `https://api.sneat.cloud/v0/`.

Locally on `localhost`, the app uses `/v0/` and `apps/desk-app/proxy.conf.cjs` forwards `/v0/desk/*` to `http://localhost:4300` by default. To target a different local backend port or host:

```sh
DESK_API_PROXY_TARGET=http://localhost:8080 pnpm serve
```

### Firebase environment and emulator

`apps/desk-app/src/environments/environment.ts` uses `@sneat/app`'s `appEnvironmentConfig`:

- On non-localhost hosts (`desk.sneat.dev`, `*.workers.dev`), it uses the shared Sneat Firebase project (`sneat-eur3-1`) with `authDomain: 'auth.sneat.co'` and full-page redirect sign-in.
- On `localhost` / `127.0.0.1`, `appEnvironmentConfig` switches at runtime to the local Firebase Auth (`127.0.0.1:9099`) and Firestore (`127.0.0.1:8080`) emulators.

## Verification

Run lint, unit tests (Vitest), and production build:

```sh
cd web
pnpm nx run-many -t lint test build
```

Run the Playwright end-to-end tests against the built app (uses the `e2e` build configuration with a stubbed signed-in user and `page.route` API stubs):

```sh
cd web
pnpm nx e2e desk-app-e2e
```

## Hosting and deployment

`web/wrangler.jsonc` deploys `dist/apps/desk-app/browser` as an **assets-only** Cloudflare Worker (`not_found_handling: "single-page-application"`, no Worker script and no `run_worker_first`).

It attaches to `desk.sneat.dev` using a zone **route** (`{ "pattern": "desk.sneat.dev/*", "zone_name": "sneat.dev" }`), **not** `custom_domain`. The Desk backend API is served by a more specific route (`desk.sneat.dev/v0/desk/*`) on a separate proxy Worker, and a Cloudflare Custom Domain would swallow that API route.

Production deploys run automatically via `.github/workflows/web-deploy.yml` on pushes to `main` touching `web/**` or the workflow itself, delegating to `sneat-co/cicd/.github/workflows/cf-deploy.yml` pinned by commit SHA.

### One-time ops steps (human required)

1. **Firebase Auth authorized domain:** Add `desk.sneat.dev` to Firebase Console → Authentication → Settings → **Authorized domains** in project `sneat-eur3-1` (required for redirect sign-in via `auth.sneat.co` to return to `https://desk.sneat.dev`).
2. **Cloudflare DNS record:** Ensure a proxied (orange-cloud) DNS record exists for `desk.sneat.dev` in the `sneat.dev` zone (for example `AAAA desk 100::`, proxied) so the `desk.sneat.dev/*` Worker route receives traffic.
3. **Cloudflare API route precedence:** Verify the backend proxy Worker holds the more specific route `desk.sneat.dev/v0/desk/*` on the `sneat.dev` zone so `/v0/desk/*` reaches the Go backend while all other paths reach `desk-web` static assets.
4. **GitHub Actions org credentials:** Confirm `sneat-co/desk` has access to org secret `CLOUDFLARE_API_TOKEN` and org variable `CLOUDFLARE_ACCOUNT_ID` before merging to `main`.
