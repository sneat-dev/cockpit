---
format: https://specscore.md/plan-specification
status: Draft
---
# Plan: Deliver the optional portfolio journey

**Status:** Draft
**Source Feature:** portfolio
**Date:** 2026-12-14
**Owner:** alex
**Supersedes:** —

## Summary

I sign in, choose my portfolio repository once and see my priorities on a second device. When I switch to our team Space I see its own portfolio. A teammate with access can open it without configuring anything. I can still inspect an uncommitted local folder without changing the shared source.

I start without a repository, inspect a public result, save an Idea and see the reviewed revision appear automatically. As an existing maintainer I can return after release and choose to do nothing.

As a developer I can prepare a standup and finish it in Sneat Work. My team can review a request, plan the work and return to it after release. I can use Cockpit independently at every step.

I can review everything I own or manage. I can end an Idea while retaining a useful site, then choose whether to let the domain expire and review other services in RenewOn.

I sign in with GitHub, choose my repository and prepare one decision locally. I see who will read it and review the exact diff. I can stop there. If I submit, I see a pending request. After merge I update the checkout and scan it again. The saved decision appears even after leaving Cockpit. My registrar settings stay unchanged.

I open my portfolio and see my current priorities first. I can drag a product to the top, add a project or undo a change. The new order appears immediately. After a reviewed merge and a fresh local scan I see the same order. My renewal dates and project files stay unchanged.

## Approach

Use isolated providers and a test repository with a second reviewer. Check view state, the Git tree and outbound requests. Each capability requires a validated provider contract and appropriate Git authorization before rollout.

## Tasks

### Task 1: Open and return from public discovery

**Id:** return
**Verifies:** portfolio#ac:return
**Depends-On:** —
**Status:** planning

Record the outbound fields from a deliberate public handoff. Switch context before the response and confirm a late result cannot populate a private project.

### Task 2: Connect approved portfolio views

**Id:** picker
**Verifies:** portfolio#ac:picker
**Depends-On:** —
**Status:** planning

Test an empty portfolio, shared sites and changing a primary in one diff. Confirm that no campaign action picks an ambiguous site automatically.

### Task 3: Exercise the Git review flow

**Id:** git-review
**Verifies:** portfolio#ac:git-review
**Depends-On:** 1, 2
**Status:** planning

Submit a signed-out draft through authentication, have the reviewer merge it and observe the revision without reloading. Simulate a conflicting product association and recover it without a second Idea.

### Task 4: Validate optional previews

**Id:** preview
**Verifies:** portfolio#ac:preview
**Depends-On:** 3
**Status:** planning

Exercise a keyboard-only journey across available, empty and failed samples. Check labels, limits and request logs. No new provider work starts merely by viewing an example.

### Task 5: Repeat after a release

**Id:** release
**Verifies:** portfolio#ac:release
**Depends-On:** 4
**Status:** planning

Run the full browser journey with and without a linked project. Start with an unverified release, supply public proof, revoke it, then skip the proposed action. Verify no post and no interruption of normal development.

### Task 6: Verify the ReadmeAds preview links

**Id:** sponsorship
**Verifies:** portfolio#ac:sponsorship
**Depends-On:** 2
**Status:** planning

Check the repository overview and the product Grow action separately. Use public, private, archived, unknown and changed-visibility cases. Confirm both configured destinations, keyboard dismissal, absence of prefetched content, referrer suppression and no README mutation. Disable the destinations and verify the actions disappear.

### Task 7: Prepare a standup from selected activity

**Id:** draft
**Verifies:** portfolio#ac:draft
**Depends-On:** —
**Status:** planning

Confirm source access and test audience first. Use manual preparation until the skill owner approves a draft-only host and contract and a no-write test passes. Use a public fixture, an unselected task and a private blocker. Verify the exact reviewed clipboard text, correct team, manual fallback, cancellation, malicious input and changed permissions. Verify zero automatic requests to Work or an AI processor. Disable export if audience checks fail.

### Task 8: Compare Flow views with Sneat Work

**Id:** flow
**Verifies:** portfolio#ac:flow
**Depends-On:** 3
**Status:** planning

Verify the [public progress contract](../../features/portfolio/README.md#shared-progress-example) first. Simulate two Spaces, lists, boards, initiatives, dependencies and cycles in memory using that fixture. Require approval before persisting any of these planning relationships. Confirm both clients target the same Work-owned public contract revision before production use. Compare visible identities and counts under matching permissions. Exercise presets, dependencies, added scope, pending moves and late responses. After Task 3, exercise accepted requests and duplicate linking through review. Gate durable triage, saved views and edits on separate approval. Disable each unsupported action independently.

### Task 9: Return from a team decision

**Id:** team-return
**Verifies:** portfolio#ac:team-return
**Depends-On:** 5, 8
**Status:** planning

Propose a sanitized improvement through the existing review. Test wrong-product, confirmed and withdrawn releases with a permitted coordinator. Revoke consent before export and inspect requests for private context or automatic messages. Disconnect and repeat ordinary development without Work.

### Task 10: Inventory the full personal portfolio

**Id:** personal-scope
**Verifies:** portfolio#ac:inventory
**Depends-On:** —
**Status:** in_progress
**Evidence:** https://github.com/sneat-dev/cockpit/pull/32

Start with a local preview using synthetic and owner-selected sources. Test a single repository and an owner/repository workspace. Compare against source counts and investigate missing sources. Check cancellations, large files, malformed metadata, no private outbound traffic and per-row and bulk classification. Distinguish incomplete coverage from an empty portfolio. Keep this rehearsal independent of hosted writes.

### Task 11: Review dormant and ended work

**Id:** lifecycle
**Verifies:** portfolio#ac:lifecycle, portfolio#ac:retain
**Depends-On:** 10
**Status:** in_progress
**Evidence:** https://github.com/sneat-dev/cockpit/pull/32

Open a retired direction with a useful website. Compare a parked Idea, a rejected Idea and an archive. Stage independent decisions, inspect reasons, undo and clear. Test narrow screens and account changes. For later durable changes show the exact diff, storage costs, readers and conflict tests for owner approval first. Use native SpecsCore commands for Idea transitions.

### Task 12: Review domains and service renewals

**Id:** renewon
**Verifies:** portfolio#ac:renewal, portfolio#ac:limits
**Depends-On:** 10
**Status:** in_progress
**Evidence:** https://github.com/sneat-dev/cockpit/pull/32

Exercise a dated inventory and a simulated personal RenewOn response. Check date validation, opt-in, a full page, missing or ambiguous Space, denied access, account changes, cancellation and timeout. Try both renewal choices for an SEO site and a shared service. Verify no provider action, background refresh or local metadata transfer. Confirm a live authorized read separately before claiming end-to-end account acceptance.

### Task 13: Save a reviewed lifecycle decision

**Id:** decision-save
**Verifies:** portfolio#ac:decision-save, portfolio#ac:decision-conflict
**Depends-On:** 11, 12
**Status:** in_progress

Use the existing GitHub sign-in, WB isolated checkout and draft PR, and native SpecsCore lifecycle commands. Rehearse a retained SEO site and a separately rejected Idea. Verify the selected download omits unrelated data. Exercise the local diff and native lint with disposable Git fixtures. Simulate stale sources, permission loss, cancellation and uncertain submission. Verify same-account GitHub submission, merge and fresh scan separately in an authorized pilot. Keep this task open until that journey passes. Hosted writes and repository grants are separate decisions.

### Task 14: Order the shared portfolio

**Id:** focus-order
**Verifies:** portfolio#ac:focus-order, portfolio#ac:focus-boundaries
**Depends-On:** 13
**Status:** in_progress

Verify the reader on a single checkout and a workspace with colliding keys. Exercise drag and keyboard moves, membership changes and undo in the browser. Confirm guest gating and the exact download. Reject stale or malformed proposals, missing targets and extra writes. Prove persistence by scanning the merged list. Repeat an interactive reorder through an authorized user PR before closing the live pilot.

### Task 15: Open the GitHub portfolio for the selected Space

**Id:** space-default
**Verifies:** portfolio#ac:space-default, portfolio#ac:space-access
**Depends-On:** 14
**Status:** in_progress

1. Verify the approved Space setting survives other settings changes. Check personal ownership, team roles, stale edits and independent GitHub access before returning content.
2. Open Discover with no local files. Verify a second browser receives the same default-branch revision, a different Space has an independent choice and a late response cannot restore old data. Confirm local scanning and review downloads still work.
3. Deploy the Cockpit extension through the host and verify the web app. Exercise the private selection on two authorized devices before closing live acceptance. Keep repository contents and user tokens out of persistent storage.

### Task 16: Set up a portfolio and link repositories to projects

**Id:** project-links
**Verifies:** portfolio#ac:setup-everywhere, portfolio#ac:repository-projects
**Depends-On:** 15
**Status:** in_progress

1. An owner chooses an existing repository or creates one on GitHub and commits the starter file. Exercise setup from each tab and check the read-only member view.
2. A contributor chooses a Space in Repositories, checks current memberships and proposes one assignment. Test both directory layouts and keyboard access. Validate existing project records and exercise the 100-link boundary.
3. The reviewer checks identity, access, visibility and the exact Git diff. Test stale files, private links and duplicates. After an authorized merge, refresh and confirm membership on another device. Keep live account acceptance separate from fixture tests.

### Task 17: Show saved repository names while checking GitHub

**Id:** repository-previews
**Verifies:** portfolio#ac:early-rows, portfolio#ac:trusted-device
**Depends-On:** 16
**Status:** complete

1. In a browser test, delay GitHub responses on a return visit. Render saved public pages, allow owner selection and update owners independently. Test cold loads with one slow organization.
2. On a trusted device, opt in after live access succeeds. Reload with GitHub App access pending, then verify the exact record, read-only rendering, opt-out, access loss, expiry, sign-out, account changes and unavailable storage.
3. Review the change and run the web suite. After deployment, verify the live route separately. Browser fixtures cover signed-in behavior. Real-account acceptance is separate.

## Open Questions

None at this time.

---
*This document follows the https://specscore.md/plan-specification*
