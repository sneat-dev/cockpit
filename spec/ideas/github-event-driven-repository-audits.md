---
format: https://specscore.md/idea-specification
status: Draft
---
# Idea: Keep Cockpit branch reviews current with GitHub App events

**Status:** Draft
**Date:** 2026-12-02
**Owner:** ai
**Promotes To:** —
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

How might a developer returning to Cockpit see which branches moved, which PRs actually merged and which review decisions need fresh evidence?

## Context

Workbench already includes a [GitHub App webhook receiver and relay](https://github.com/sneat-dev/wb/blob/main/hub/docs/architecture.md). Its [repository-event contract](https://github.com/sneat-dev/wb/blob/main/spec/features/github-app-repository-events/README.md) connects authorized machines to default-branch updates and repository renames. Cockpit needs a different consumer for a developer who opens a browser without connecting a machine. [Tracking issue](https://github.com/sneat-co/desk/issues/11).

## Recommended Direction

Offer an optional “Watch this repository” action through the existing App. GitHub sign-in identifies the person. The installation selects repositories and authorizes event receipt. An initial read establishes the baseline. A webhook marks that baseline stale and schedules a fresh GitHub read. Show the previous and current commit IDs and when the evidence was last checked.

For a push, refresh the branch head and mark a review or CodeGrapher comparison pinned to the old head as superseded. For a PR close, show whether GitHub reports a merge, including squash merges, or a closure without a merge. Let the developer inspect the associated spec and compare the two revisions before deciding what to keep. A merged PR only establishes the outcome of that PR. Later local commits or uncommitted changes still need Workbench evidence.

## Alternatives Considered

On-demand GitHub reads suit a first visit to any public repository. Polling every branch to keep a watch list current consumes requests during idle periods and can miss transitions. A second GitHub App would add another installation and divide responsibility for receiving the same events.

## MVP Scope

Watch one selected repository. Subscribe to branch pushes, PR state changes and installation, repository-selection and visibility lifecycle events. Use read-only repository metadata, contents and pull requests. Verify signatures on the raw request, durably enqueue before acknowledgement and deduplicate by delivery ID. Coalesce related changes and reconcile against current GitHub state after gaps, restarts or out-of-order delivery. Use bounded retries and show stale or unavailable status when refresh fails. [GitHub webhook guidance](https://docs.github.com/en/webhooks/using-webhooks/best-practices-for-using-webhooks).

The hosted service must recheck the user's repository access, installation selection and workspace binding before exposing private data or related links. The proposed paid hosted tier would add a separate entitlement for private repositories. Public browsing stays free without an installation. Self-hosted Cockpit remains free under Apache 2.0. On revocation, suspension or visibility change, suppress cached content until access is revalidated and expire data according to the retention policy. Only send authorized, minimal revision identifiers downstream. Keep App tokens and raw webhook bodies out of the browser and specialist links.

### Optional public pull-request change report

A maintainer can separately enable a named **CodeGrapher change report**. Publish a GitHub Check on the reviewed commit with a useful summary and a public link to the exact base and head. Keep interactive public browsing free without enrollment. Request checks write permission only for this feature. Offer one updated PR comment for actionable findings if maintainers explicitly enable comments, and an author-triggered follow-up issue. Avoid automatic promotional issues, repeated comments and new CI requirements.

Start the downstream section with “Consumers to check” for a Go library whose exported interface changed. Reuse SpecScore Studio's indexed direct manifest dependencies. Display the package, declared version and a permalink to each known consumer's manifest. Where a resolved symbol or implementation reference exists at the consumer commit, link to that file and line. Label this as usage evidence. Manifest-only evidence cannot show whether adopting the candidate will break a build. Report the scope of the index and its revision. Publish only public consumer evidence in a public check, including the counts.

Offer a manual verification for a selected consumer. Run its baseline and candidate under equivalent toolchains and dependency settings in an isolated checkout. Report a verified incompatibility only when the baseline passes and the candidate fails with a diagnostic attributable to the interface change. An already failing baseline or unavailable dependencies gives an inconclusive result. This expensive step is optional. [GitHub Checks API](https://docs.github.com/en/rest/checks/runs#create-a-check-run).

## Not Doing (and Why)

- Automatic land, retire, close, comment or agent dispatch — events invalidate evidence and every mutation still requires a deliberate action.
- Inferring a local worktree's state from GitHub — only an enrolled machine can supply local evidence.
- Starting graph builds on every push — reuse available snapshots and offer expensive work explicitly.

## Key Assumptions to Validate

| Tier | Assumption | How to validate |
|------|------------|-----------------|
| Must-be-true | Installation reuse preserves each viewer's authorization. | Test two workspaces on the same installation, a removed member, a deselected repository and a visibility change. |
| Should-be-true | A burst of deliveries converges to the right review state. | Replay duplicate, reordered and missed events around a force-push and a squash merge. Reload the page. |
| Might-be-true | A stale review indicator helps a developer finish a task. | Observe whether they inspect the latest commit before retiring the worktree. |

## SpecScore Integration

- **New Features this would create:** event-driven refresh for Cockpit repository audits.
- **Existing Features affected:** Cockpit fleet views and the Workbench GitHub App repository-event integration.
- **Dependencies:** provider authorization, the GitHub repository audit, and a comparison pinned to immutable revisions.

## Open Questions

- Which workspace role may enroll a repository, and what retention period applies after it is removed?
- What reconciliation interval is appropriate when GitHub is rate-limited or delivery fails?

---
*This document follows the https://specscore.md/idea-specification*
