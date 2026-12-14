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

I start without a repository, inspect a public result, save an Idea and see the reviewed revision appear automatically. As an existing maintainer I can return after release and choose to do nothing.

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

## Open Questions

None at this time.

---
*This document follows the https://specscore.md/plan-specification*
