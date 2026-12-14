# Sneat Cockpit Web App (`web/`)

Nx + pnpm Angular 22 / Ionic 9 workspace for [cockpit.sneat.dev](https://cockpit.sneat.dev).

This first slice delivers the signed-in app shell, Sneat/Firebase authentication (`auth.sneat.co`), the signed-in home page (`/`), and the device-code approval page (`/connect` and `/connect?code=XXXX-XXXX`).

## Local development

Prerequisites: Node.js 22+ and pnpm 11+.

```sh
cd web
pnpm install
pnpm serve
```

The Angular dev server runs on `http://localhost:4200`.

### API configuration

Production Cockpit API requests go directly to `https://api.sneat.cloud/v0/` via `@sneat/api-public`'s `SneatApiBaseUrl` token (the same default used by shared Sneat services such as `SneatUserService` and `users/init_user_record`).

Locally on `localhost`, `getStandardSneatProviders` resolves `SneatApiBaseUrl` to the local Sneat backend (`https://sneat-api.dev.localhost:4300/v0/`). For hermetic Playwright E2E runs (`provide-cockpit-auth.e2e.ts`), `SneatApiBaseUrl` is set to `/v0/` so Playwright can intercept `**/v0/cockpit/...` on localhost, and `apps/cockpit-app/proxy.conf.cjs` forwards `/v0/cockpit/*` to `http://localhost:4300` (or `COCKPIT_API_PROXY_TARGET`) when running `pnpm serve` against a local proxy.

### Firebase environment and emulator

`apps/cockpit-app/src/environments/environment.ts` uses `@sneat/app`'s `appEnvironmentConfig`:

- On non-localhost hosts (`cockpit.sneat.dev`, `*.workers.dev`), it uses the shared Sneat Firebase project (`sneat-eur3-1`) with `authDomain: 'auth.sneat.co'`. A sign-in button opens the shared Firebase handler in a popup and returns the signed-in user to the existing Cockpit tab. Allow the popup when prompted. This configuration follows Firebase’s guidance for cross-site handlers on browsers that partition storage. [Firebase redirect best practices](https://firebase.google.com/docs/auth/web/redirect-best-practices#option_2_switch_to_signinwithpopup).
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
pnpm nx e2e cockpit-app-e2e
```

## Hosting and deployment

`cockpit-web` deploys to Cloudflare Workers Static Assets (`web/wrangler.jsonc` with no Worker entrypoint — zero Worker invocations) on `cockpit.sneat.dev/*` and falls back to `index.html` (`"not_found_handling": "single-page-application"`) for SPA navigations, including `/connect?code=...` and `/connect?user_code=...` deep links. The Angular guard keeps a same-origin return path through Sneat sign-in.

The Cockpit API is served on `https://api.sneat.cloud/v0/cockpit/*` (with `https://cockpit.sneat.dev` allowed by CORS). The backend issues verification links at `https://cockpit.sneat.dev/connect`. The Workbench enrollment command is `wb cockpit connect` (default `https://api.sneat.cloud`).

Production deploys run on pushes to `main` touching `web/**` or the workflow itself. Coordinate rollout before merging.

### External configuration for rollout

1. Configure HTTPS and proxied DNS for `cockpit.sneat.dev` in the `sneat.dev` zone.
2. Add `cockpit.sneat.dev` to the authorized domains in Firebase project `sneat-eur3-1`. The shared OAuth handler remains on `auth.sneat.co`. Check provider settings if they restrict allowed origins. Verify sign-in returns to a canonical `/connect` deep link with its code intact.
3. Prepare the backend version that accepts `api.sneat.cloud`, its normal origin secret, and allows `https://cockpit.sneat.dev` via `extension.RegisterKnownHosts`. The web deployment uses pure Cloudflare Workers Static Assets on `cockpit.sneat.dev/*`.
4. Confirm the deploy workflow can access `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID`. Verify fresh sign-in, approval and denial, and CLI connection flow.

The shared header offers Light, Dark and System. Guest settings live in the current browser. Signed-in settings use the Cockpit preference API, which follows the Sneat account across browsers. **My machines** reads the signed-in user's personal fleet. Deploy a Sneat host that includes those Cockpit API routes before relying on account preferences or the machine list.

### Self-hosting

Cockpit is free to self-host under the [Apache License 2.0](../LICENSE). The local control centre ships in the packaged Workbench release. Run `wb cockpit` to open it. A plain `go install` omits the generated browser assets. To operate the signed-in service as well, build the Angular app with `pnpm build`, serve `dist/apps/cockpit-app/browser` with an `index.html` SPA fallback, and proxy `/v0/cockpit/*` to a Sneat host that mounts the [Cockpit backend](../backend/README.md). Configure your Firebase client and authorized domain for that deployment, and provision its account, space and Firestore services. For a different public origin, adapt the backend’s known host and verification URI in `backend/const4cockpit/const4cockpit.go`, its trusted proxy configuration, and the CLI service URL. The checked-in production settings target Sneat’s managed service. Hosting infrastructure and provider accounts are operator supplied.

## Repositories

Open [Repositories](https://cockpit.sneat.dev/repositories) to enter a public GitHub URL, an `owner/repo` identifier or a numeric GitHub repository ID. Cockpit opens the canonical page at `/repo/{host}/{org}/{repo}`. Links to a branch, pull request or commit carry that revision in the query. Existing `/github` and `/explore?url=…` links continue to resolve. GitHub.com is the supported host today.

Choose **Add to repositories** on a repository page to keep it in your list. A guest's list stays in that browser. Signed-in lists sync through the Cockpit preference API. If the service is unavailable, Cockpit keeps changes for that account locally and shows that sync is pending. Use **Continue with GitHub** to browse the public repositories of a GitHub account or organization. Direct public exploration uses anonymous GitHub API requests.

On return visits, Cockpit shows saved public results during refresh. Each owner loads independently. To preview private names while GitHub App access is checked, turn on **Remember private repository names on this device** in Repositories after private results load. Only enable this on a trusted device. Anyone with access to that browser profile could read up to 100 names, and a saved name may be out of date. Previews expire 24 hours after the last successful refresh. Cockpit clears expired names the next time it runs if the browser was closed. Turn the option off or sign out to remove them sooner.

The app uses the GitHub identity linked to the signed-in Sneat account to list public repositories for the owner and their publicly visible organizations. No Workbench installation or machine enrollment is needed. The optional **Authorize organization access** button asks GitHub for `read:org` through the existing Firebase GitHub provider to discover additional permitted memberships. Its OAuth token stays in page memory and is used only for GitHub's authenticated membership endpoint. Repository, commit and file requests use public GitHub REST endpoints without credentials. If you already use Google or another sign-in method, open `/repositories` and select **Connect GitHub** to add your GitHub identity to that Sneat account.

Select a repository and branch to compare its observed commit with the observed default-branch commit. Ahead and behind count commits in each history. A squash merge or cherry-pick can preserve a change under another commit ID. Branch protection and repository archive state come from GitHub. The audit has no branch mutation operations. Private repository contents, private branches and machine-local changes are outside the public audit. GitHub enforces its public API rate limit per source IP. The app shows provider errors and supports retrying a failed read.

Deployment uses the existing Firebase GitHub provider, authorized origin and OAuth callback. Optional organization membership discovery may require GitHub organization approval. The audit does not require a GitHub App installation, a personal access token, a client secret or a new backend route.

### Relevant specifications for a public GitHub change

Select a public repository and open **Relevant specs**. Choose a pull request number, a full commit SHA, or a branch compared with the default branch. Branch and pull request results show the target tip, merge base and head. A commit uses its first parent, with an empty baseline for the initial commit. Cockpit rechecks PR identity after reading its file pages and keeps public fork head links in the fork.

The list includes changed SpecsCore documents and features explicitly referenced in the inspected sources. Each row gives the evidence, source paths and a revision-pinned GitHub link. Features also open at that revision in SpecsCore Studio. Deleted specifications stay on the base revision. A source annotation identifies a relationship; evidence that acceptance tests passed must come from a test run.

For each review Cockpit inspects up to 300 changed files and up to 12 whole file versions of 128 KiB each. Changed-line matching uses the available GitHub patches up to 512 KiB each. The UI flags skipped bodies, missing patches and truncated trees. Private repositories are outside the scope of this public read flow.

### Repository comparison components

The GitHub repository audit bundles the same two browser modules used by SpecsCore Studio and CodeGrapher. Their upstream sources are `code-grapher/codegrapher-dev:apps/codegrapher/public/components/repository-comparison.mjs` and `specscore/specscore-studio-app:apps/app/public/components/studio-review-links.mjs`. When upgrading, copy those exact modules to `apps/cockpit-app/public/components/` and verify the import and links in the GitHub browser journey. The renderer accepts CodeGrapher's versioned CLI JSON and processes imported files in the browser. The specialist links carry repository and revisions. GitHub credentials stay in Cockpit.
