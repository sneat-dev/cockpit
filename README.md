# Sneat Cockpit

Sneat Cockpit is a development control centre for machines, repositories, worktrees and AI coding agents. This repository contains the signed-in web application and its Go service. Cockpit is open source and free to self-host under the [Apache License 2.0](LICENSE).

[Explore Cockpit](https://sneat.dev/cockpit/) · [Open the app](https://cockpit.sneat.dev/) · [Getting started](https://sneat.dev/cockpit/docs/)

## Connect a machine

Install [Sneat Workbench](https://sneat.dev/workbench/#install) on the machine. If `wb cockpit --help` lists `connect`, run `wb cockpit connect`. For releases that expose `wb desk connect`, use `wb desk connect --desk https://cockpit.sneat.dev`. Sign in to Sneat and review the machine, sharing level and eligible spaces before approving its code. The running CLI receives the result. For the local workspace, run `wb cockpit` to inspect tasks, repositories, worktrees, agents and machine metrics. The local web app is [embedded in Workbench](https://github.com/sneat-dev/wb/tree/main/cockpit/web) and runs independently of the hosted sign-in flow.

## Run your own copy

For a local self-hosted control centre, install the packaged Workbench release and run `wb cockpit`. It starts the local daemon and opens the owner session in your browser. The hosted web app supports Sneat sign-in and device approval. Building that service requires the [Angular frontend](web/README.md), the [Go extension and Firestore configuration](backend/README.md), and a Sneat host with account and space services. The [product specifications](spec/README.md) include future fleet views and their implementation status.

## Compatibility

The repository name `desk`, `@sneat/desk-web`, Nx targets, Worker name `desk-web`, Go package paths, API prefix `/v0/desk`, settings, credential prefixes, extension and storage IDs remain stable. Existing clients can continue using `wb desk` and the API on `desk.sneat.dev`. Browser routes move directly to the same path and query on `cockpit.sneat.dev`, including machine approval codes. A new hostname requires a fresh Sneat sign-in in that origin. See the [deployment checklist](web/README.md#hosting-and-deployment).
