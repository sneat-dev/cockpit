---
format: https://specscore.md/idea-specification
status: Draft
---

# Idea: Bump Ahead

**Status:** Draft
**Date:** 2026-12-02
**Owner:** Sneat Cockpit
**Promotes To:** —
**Supersedes:** —
**Related Ideas:** extends:blast-radius

## Problem Statement

A library author submits a change. While the provider PR is in CI, maintainers could already learn which consumers accept it unchanged, which need an edit, and which fail for unrelated reasons. Today they may only get that feedback after publishing the dependency.

## Context

Workbench [dependency streams](https://github.com/sneat-dev/wb/blob/main/spec/features/dependency-streams/README.md) coordinate draft branches across selected repositories. Local propagation lets a consumer build against the provider worktree. The [dependency bump workflow](https://github.com/sneat-dev/wb/blob/main/ai/skills/wb-deps/references/bump.md) plans and verifies upgrades to published versions in waves. **Bump Ahead** is a proposed Cockpit workflow that would use those capabilities while a provider PR is open.

## Recommended Direction

Offer **Prepare consumer PRs** on a provider PR. Show the provider base and head SHAs, known direct consumers, and the evidence for including each one. An authorized maintainer would select participating repositories and separately opt in to posting feedback on the provider PR. Each consumer would need to have authorized the installation, branch creation and approved checks before an agent could act.

### What the provider author would see

Use one Check named **Bump Ahead** on the current provider head. For every run, identify the exact base and head SHAs, the consumer selection and its visible denominator. Link authorized viewers to the consumer baseline SHAs, candidate pins, check suites and adaptation PR heads. Update a single summary for that run as results arrive. A push or force-push would supersede the old head; a late completion could update only its historical run. Retries on the same head would also verify the current run generation before updating the summary.

For example, a provider PR at `a318b94 → f61c502` might report **12 selected public consumers**:

| Outcome at this provider head | Consumers |
|---|---:|
| Passed with only the dependency pin changed | 4 |
| Passed after an adaptation in a consumer draft | 2 |
| Confirmed upgrade failure | 2 |
| Inconclusive baseline or infrastructure failure | 1 |
| Queued | 1 |
| Running | 1 |
| Skipped by policy | 1 |
| **Total** | **12** |

Each selected consumer occupies one current row. A confirmed failure requires a passing baseline and a reproducible candidate failure with the same consumer base, checks and environment. A missing baseline, unavailable artifact, timeout or unrelated failing build gives an inconclusive result. Passing counts describe the checks that ran for this revision.

Publish only the visibility-approved selection to the provider Check. A public PR must never reveal private consumer names, links, counts, totals, messages or timing updates. Build the public summary solely from its public selection. Keep the separately authorized private report and its denominator inside Cockpit.

### How consumer drafts would work

1. Pin the provider head, consumer base SHA and baseline dependency. Run a trusted, bounded consumer check on that baseline and on the same consumer SHA with only the dependency changed. Stage an immutable candidate in an isolated worktree or permitted staging registry. Record its commit and digest. A provider branch name alone cannot identify the tested artifact.
2. Keep at most one bot-owned draft per provider repository, PR number and consumer repository. Repeated deliveries reuse it. When a pin-only upgrade fails, an assigned agent could propose a bounded compatibility edit in that same draft and validate the adapted consumer head. Retain the original pin-only result for the reviewer. On a new provider head, regenerate against the latest approved consumer base, invalidate earlier results and rerun. Use a compare-and-swap on the bot branch head. If a person edited the draft or its branch moved unexpectedly, preserve their work and ask for review.
3. Block consumer merge while the provider PR is open. After it merges, wait for an available published dependency traceable to the merged change, including squash merges. Replace the provisional pin, regenerate lockfiles and rerun required consumer CI on the exact new draft head. The consumer’s usual reviewers and merge rules still decide whether to land it.
4. If the provider PR closes unmerged, cancel outstanding work and mark the drafts obsolete. Automatically close only an untouched bot-owned draft under an explicit cleanup policy. Preserve human edits and leave a withdrawal note for its maintainer. A reopened PR would require fresh validation.

## Alternatives Considered

Maintainers could start a Workbench stream manually before submitting the provider change, or wait for publication and use an ordinary bump wave. Both remain useful. The proposed action starts from one already-open PR and gives its author consumer results while the change is still under review.

## MVP Scope

Start with one dependency ecosystem, opt-in direct consumers, one approved check suite per consumer and explicit limits on fan-out, concurrency, retries, elapsed time and artifact retention. Stop scheduling after cancellation, revoked access or exhausted budgets. An untrusted fork PR must never receive secrets, write tokens or access to privileged consumer jobs. If isolated credential-free validation cannot run safely, skip it. Keep privileged reporting and draft creation separate from candidate execution.

## Not Doing (and Why)

- Transitive fleet rollouts would broaden the selected consumer set beyond the approved direct dependencies.
- Automatic consumer merges and general-purpose agent commands would exceed the permissions needed to prepare drafts and collect results.

## Key Assumptions to Validate

| Tier | Assumption | How to validate |
|---|---|---|
| Must-be-true | The provider author can use earlier feedback without exposing private consumers or confusing a broken baseline with a regression. | Rehearse a failing baseline, an adaptation that passes, a provider force-push and a private consumer on a public PR. Check the visible denominator and current head after delayed completions. |

## SpecScore Integration

This draft would complement Blast Radius by turning selected impact evidence into a preparation request. A later feature proposal would define the permission model, Check contract and provisional artifact support. No implementation or rollout is implied.

## Open Questions

- Which ecosystem can provide a reproducible provisional pin and verifiable published successor first?
- Which participating organizations would allow aggregate results or links to leave their consumer repositories?

---
*This document follows the https://specscore.md/idea-specification*
