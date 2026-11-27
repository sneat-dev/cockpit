# Sneat Dev Desk

Private source for [Sneat Dev Desk](https://desk.sneat.dev), the hosted overview of a developer's
or a team's fleet of repositories across forges and machines. The product page is
[sneat.dev/desk](https://sneat.dev/desk/).

Desk is the private half of
[WB decision 0005](https://github.com/sneat-dev/wb/blob/main/spec/decisions/0005-sneat-dev-desk.md):

- The open-source `wb` daemon connects and publishes to Desk under the public
  [`desk-connect`](https://github.com/sneat-dev/wb/blob/main/spec/features/desk-connect/README.md)
  contract (`api/desk`).
- This repository holds the Desk web app and the specifications for the server module mounted
  by `sneat-co/sneat-go`: spaces, sharing, and the fleet views.

## Specifications

See [`spec/`](spec/README.md).
