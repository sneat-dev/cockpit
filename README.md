# Sneat Dev Console

Private source for [Sneat Dev Console](https://console.sneat.dev), the hosted overview of a developer's
or a team's fleet of repositories across forges and machines. The product page is
[sneat.dev/console](https://sneat.dev/console/).

Console is the private half of
[WB decision 0005](https://github.com/sneat-dev/wb/blob/main/spec/decisions/0005-sneat-dev-console.md):

- The open-source `wb` daemon connects and publishes to Console under the public
  [`console-connect`](https://github.com/sneat-dev/wb/blob/main/spec/features/console-connect/README.md)
  contract (`api/console`).
- This repository holds the Console web app and the specifications for the server module mounted
  by `sneat-co/sneat-go`: spaces, sharing, and the fleet views.

## Specifications

See [`spec/`](spec/README.md).
