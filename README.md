# Sneat Cockpit

Sneat Cockpit is a development control centre for machines, repositories, worktrees and AI coding agents. This repository contains the hosted web application and its Go service. Cockpit is open source and free to self-host under the [Apache License 2.0](LICENSE).

[Explore Cockpit](https://sneat.dev/cockpit/) · [Open the app](https://cockpit.sneat.dev/) · [Getting started](https://sneat.dev/cockpit/docs/)

## Connect a machine

Install the [current Sneat Workbench release](https://sneat.dev/workbench/#install) on the machine. Run:

```sh
wb cockpit connect
```

Sign in to Cockpit in the browser, review what the machine will share, and approve its code (`wb cockpit connect` targets `https://api.sneat.cloud` by default). The running CLI receives the result. In Cockpit, **My machines** shows your connected machines. Use **Connect machine** to connect another one.

The Workbench CLI uses `wb cockpit connect`, `wb cockpit status`, `wb cockpit push`, and `wb cockpit disconnect` for hosted Cockpit machine connections, while `wb cockpit` opens the [local control centre](https://github.com/sneat-dev/wb/tree/main/cockpit/web) for tasks, repositories, worktrees, agents and machine metrics.

## Run your own copy

For a local self-hosted control centre, install the packaged Workbench release and run `wb cockpit`. It starts the local daemon and opens the owner session in your browser. The hosted web app supports Sneat sign-in and device approval. Building that service requires the [Angular frontend](web/README.md), the [Go extension and Firestore configuration](backend/README.md), and a Sneat host with account and space services. The [product specifications](spec/README.md) include future fleet views and their implementation status.
