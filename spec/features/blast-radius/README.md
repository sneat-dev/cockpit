---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Blast Radius

> [SpecScore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/desk/spec/features/blast-radius?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/desk/spec/features/blast-radius?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/desk/spec/features/blast-radius?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/desk/spec/features/blast-radius?op=request-change) |
**Status:** Draft
**Source Ideas:** blast-radius
**Decision:** —

## Summary

Inspect scoped consumer evidence for two provider commits and request isolated verification for one consumer.

The [Blast Radius idea](../../ideas/blast-radius.md) gives the motivation. Related work on [event-driven repository audits](../../ideas/github-event-driven-repository-audits.md) covers freshness. This draft specifies the hosted review experience. CodeGrapher owns the analysis and its versioned report. [Upstream Blast Radius feature](https://github.com/code-grapher/codegrapher/blob/a7514a5671ee30e51c1e2dbbe222907849a9b8df/spec/features/blast-radius/README.md) · [Earlier audit proposal](https://github.com/sneat-co/desk/pull/12) · [Audit tracking issue #11](https://github.com/sneat-co/desk/issues/11)

## Problem

After a provider interface changes, the reviewer needs to distinguish “this module depends on the provider”, “this type implements the changed interface”, and “this consumer failed its upgrade check”. Each statement requires different evidence. Indexing gaps, moved branches and hidden repositories constrain what Cockpit can conclude.

## Behavior

### Review the selected change

#### REQ: pinned-comparison

Cockpit MUST bind a report to the provider repository, immutable base and candidate commits, and declared analysis scope. It MUST show the report’s source, analysis time when supplied, consumer index coverage and consumer revisions. Each source reference MUST point to the reported revision. A different repository, base or candidate MUST prevent a report from appearing as evidence for the current selection. A historical report may still be inspected with its original revisions and an explicit historical label.

#### REQ: scoped-evidence

The in-place Blast Radius view MUST distinguish a dependency declaration, an indexed reference to a symbol or implementation, and an isolated upgrade check. It MUST preserve CodeGrapher’s evidence type, uncertainty and coverage limitations. It MUST identify unavailable indexes and partial or stale results where disclosure is authorized. A known empty result MUST state “None found in the examined scope” and identify the scope. Missing, unreadable or incompatible reports MUST have an unavailable state.

#### REQ: visibility

A public report MUST contain only public evidence, including rows, source links, repository names and aggregate counts. Opening an imported report or a public PR MUST NOT publish anything. If private evidence is supported, Cockpit MUST check current user access, installation selection and workspace authorization at read time. Entitlement alone cannot grant repository access. On loss of access, suppress the evidence and recompute any public counts using public inputs. Only explicitly opted-in publication may produce a public PR report.

#### REQ: specialist-handoff

A permitted user MUST be able to open the corresponding CodeGrapher comparison with the same provider repository, base and candidate commits. Cockpit MUST NOT send credentials, private report contents or unauthorized identifiers to a public viewer. When the destination lacks the required access, keep the evidence in the authorized view and explain why the handoff is unavailable.

### Verify one consumer

#### REQ: selected-verification

Starting a verification MUST require a separate user action identifying the consumer revision, provider base and candidate, check and authorized isolated execution environment. Compare two runs of that check on the same consumer commit under equivalent toolchain, dependency and environment settings. Mark an incompatibility as verified on upgrade only if the baseline passes and the candidate fails with a diagnostic attributable to the provider change. Show both outcomes, revisions and available diagnostics. A failing baseline, unavailable dependency, timeout or unrelated failure is inconclusive. Two passing checks establish that the named check passed at both revisions. Without an authorized runner, leave verification unavailable.

#### REQ: no-automatic-actions

Viewing a report, receiving a repository event and following a source link MUST NOT trigger a verification run, paid model review, comment, check publication, merge, close, retirement or branch deletion. The event-driven audit may flag a report as stale. Any refresh or publication MUST follow the permissions and opt-in policy for that operation.

## Acceptance Criteria

### AC: go-interface-addition

**Requirements:** blast-radius#req:pinned-comparison, blast-radius#req:scoped-evidence, blast-radius#req:selected-verification

Given a public provider at revisions P0 and P1, P1 adds a method to an exported Go interface. Consumer C at C0 assigns its own type to that interface and has no call to the new method. A second consumer only declares the module dependency. Cockpit shows implementation evidence for C0 and declaration evidence for the second consumer. When the reviewer selects C0 for isolated verification, a passing baseline and a candidate compilation error naming the missing method produce a verified-on-upgrade result for C0. The second row retains its original evidence level.

### AC: empty-partial-and-inconclusive

**Requirements:** blast-radius#req:scoped-evidence, blast-radius#req:selected-verification

Given three permitted public consumers, two indexed and one unavailable, a report with zero matches identifies both the two examined consumers and the coverage gap. No check has run. A selected consumer whose baseline later fails shows an inconclusive outcome. Supplying no report shows unavailable evidence without a zero count.

### AC: moving-head-and-handoff

**Requirements:** blast-radius#req:pinned-comparison, blast-radius#req:specialist-handoff, blast-radius#req:no-automatic-actions

Given a report for P0 to P1, opening CodeGrapher sends that exact pair. When the provider branch advances to P2, Cockpit cannot display the P1 result as current for P2. Opening the historical selection keeps P1 and starts no analysis, verification, publication or repository change.

### AC: public-and-revoked

**Requirements:** blast-radius#req:visibility, blast-radius#req:specialist-handoff, blast-radius#req:no-automatic-actions

A mixed-access workspace can show private evidence only to an authorized viewer. The public view and its counts reveal only public consumers. When access to a private consumer is revoked, its cached source links and diagnostics disappear from the viewer’s results. Neither a public viewer link nor a PR check exposes the private identifier. Loading the report makes no external publication.

## Open Questions

Which runner and report-retention policy should Cockpit support first for selected consumer checks?
