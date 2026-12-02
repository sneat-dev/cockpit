---
format: https://specscore.md/idea-specification
status: Specifying
---

# Idea: Blast Radius

**Status:** Specifying
**Date:** 2026-12-02
**Owner:** Sneat Cockpit
**Promotes To:** blast-radius
**Supersedes:** —
**Related Ideas:** —

## Problem Statement

A Go library adds a method to an exported interface. Which of the repositories on this developer’s desk deserve a closer look before they upgrade? A consumer can implement the old interface without ever calling the new method. A list of call sites misses it. A list of every module that declares the dependency gives the developer more repositories to inspect than the evidence warrants.

## Context

The [hosted GitHub audit](https://github.com/sneat-co/desk/pull/13) proposes browsing branches and opening artifacts at a selected commit. [Cockpit issue #11](https://github.com/sneat-co/desk/issues/11) and the [event-driven audit proposal](https://github.com/sneat-co/desk/pull/12) describe keeping reviews current and an optional public PR report. Blast Radius gives the consumer-impact question its own Cockpit workflow.

## Recommended Direction

Offer **Blast Radius** beside a selected comparison. Show the provider’s exact base and candidate commits, the set of consumers examined, and what CodeGrapher observed for each consumer revision. Let a reviewer open the evidence, continue in CodeGrapher at the same two commits or request verification for one selected consumer. Record what the baseline and candidate checks actually did.

## Alternatives Considered

A count on a PR is easy to scan, but cannot distinguish a declared dependency from an observed implementation or explain an index gap. Opening CodeGrapher from the outset remains useful for graph exploration. An in-place summary lets the reviewer choose which repository to investigate before leaving Cockpit.

## MVP Scope

Start with one public provider comparison and a bounded set of public consumers. Accept an explicitly opened report. Label incomplete coverage and old revisions. A zero count should read **None found in the examined scope**, with enough detail to identify that scope. Keep report publication and selected verification separate opt-ins.

## Not Doing (and Why)

- Reimplementing consumer discovery in Cockpit would create a second source of evidence. CodeGrapher owns discovery and report generation.
- A branch push or imported report grants no authority to run consumer code, publish findings, change branches or land a PR.

## Key Assumptions to Validate

| Tier | Assumption | How to validate |
|------|------------|-----------------|
| Must-be-true | Reviewers can distinguish a declaration, an indexed implementation and a completed upgrade check from their evidence. | Present a manifest-only dependency, an interface implementation and an unavailable consumer index. Ask which one justifies verification. |

## SpecScore Integration

The [draft Cockpit feature](../features/blast-radius/README.md) defines the display, permission checks and verification handoff. The [CodeGrapher idea](https://github.com/code-grapher/codegrapher/blob/a7514a5671ee30e51c1e2dbbe222907849a9b8df/spec/ideas/blast-radius.md) and [upstream feature](https://github.com/code-grapher/codegrapher/blob/a7514a5671ee30e51c1e2dbbe222907849a9b8df/spec/features/blast-radius/README.md) define how the report is produced.

## Open Questions

Which existing isolated runner should receive an explicitly requested consumer check first?
