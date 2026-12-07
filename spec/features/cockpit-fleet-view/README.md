---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Cockpit Fleet View

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-fleet-view?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-fleet-view?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-fleet-view?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-fleet-view?op=request-change) |
**Status:** Draft
**Source Ideas:** —
**Decision:** [WB 0005](https://github.com/sneat-dev/wb/blob/main/spec/decisions/0005-sneat-dev-desk.md)

## Summary

The Cockpit web app at `cockpit.sneat.dev` shows the fleet of one space at a time: the viewer's
personal space, or a team or company space they belong to. Its pages are:

- **Overview**: what needs attention, across every visible machine.
- **Machines**: each machine's state and freshness.
- **Repositories**: merged across machines and forges.
- **Tasks**: where the detail level allows.
- **Pull requests.**

Team and company spaces add a **Stage board** (members × machines) and a **Matrix**
(repositories × members).

Cockpit is a read-only overview. Deep inspection and actions stay in Cockpit, on the machine
itself.

## Problem

The questions worth a hosted page are fleet-wide ones:

- Is there unpushed or at-risk work anywhere?
- Which machine is stale or offline?
- Which repositories are behind?
- Which pull requests are failing?
- In a team: where does each developer's setup stand?

Today, answering them means opening Cockpit on each machine, or reading `wb remote status`.
Neither works across forges, offline machines, or people.

## Behavior

### Data and derivation

#### REQ: space-fleet-document

Cockpit MUST serve `GET /v0/cockpit/spaces` for a signed-in viewer, answering `{"spaces":[…]}` with
the viewer's existing personal space first (never creating one on a read) followed by their
readable `team` and `company` spaces (`spectator` or above, excluding `excluded` members),
sorted by title.

For a space, Cockpit MUST serve `GET /v0/cockpit/spaces/{space}/fleet` returning
`{"schema_version":1,"space":{"id","type","title"},"machines":[…]}` with no wall-clock fields of
its own, built from the viewer's readable machines in that space, each at its effective level
(cockpit-spaces#req:read-authorisation). Each machine entry carries `machine_id`, `name`,
`wb_version`, `os`, `arch`, `owner` (`user_id` and display `name`; in a personal space, the
viewer), `effective_level`, optional `level_note` (`repositories_copy_missing` when a `full`
snapshot lacks a repositories copy), `last_heartbeat_at`, `snapshot_at`, `cockpit_state`, optional
`cockpit_error`, aggregate `summary` counts, and the stored envelope's verbatim `fleet` object at
`repositories` and `full` levels only. Unknown and unreadable spaces both answer `404`.

The response carries a strong `ETag` over the body bytes, `Cache-Control: private, no-cache`,
and `Vary: Authorization`, and is answered `304` on a matching `If-None-Match`.

#### REQ: shared-derivation

The app MUST derive merged repositories, tasks, "Needs attention", and health with
`@cockpit/fleet-data`'s `FleetModel`, consumed as a published npm package. It must not
re-implement those derivations. A derivation Cockpit needs that Cockpit doesn't have is added to
the library, not to Cockpit.

#### REQ: refresh-cadence

While a page is visible, the app MUST re-read the fleet document every 30 seconds with
`If-None-Match`. It stops while the page is hidden, and re-reads at once when the page becomes
visible again. An unchanged response recomputes nothing.

### Freshness and honesty

#### REQ: machine-freshness

Each machine MUST show one `cockpit_state`:

- **online**: a heartbeat within twice its heartbeat interval;
- **stale**: a heartbeat within 24 hours;
- **offline**: no heartbeat, or none within 24 hours;
- **revoked**: its credential was revoked;
- **error**: its last reported `cockpit_error`, as a code, with the fix command.

`revoked` wins over every other state. `error` applies only while the last heartbeat is within
24 hours; after that the machine is `offline`, even with a `cockpit_error` recorded.

Every value from a machine that isn't online is shown with its age, from the last accepted
snapshot. An offline machine still contributes its last known at-risk work to "Needs
attention", marked with that age.

#### REQ: hidden-is-not-empty

Where a machine's effective level withholds a field, the app MUST say so, for example
"Branch names hidden by this machine's detail level", rather than show an empty value or a
zero. At `summary` level, repository lists show the counts only. At `repositories`, a task
appears as a short `task_key` prefix with the number of machines it spans. A task key is never
shown as if it were a name.

### Pages

#### REQ: space-switcher-and-addresses

Every page MUST be scoped to one space, at `/s/{space}/…`, with a switcher listing the viewer's
Cockpit spaces. The personal space is the default after sign-in. List state (filter, sort,
selected row) is held in the address, as in Cockpit.

#### REQ: overview-needs-attention

The Overview MUST list, ordered by severity and then by age, each of the following:

- work at risk of loss: unpushed commits, dirty canonical clones, orphaned worktrees, by risk
  code;
- repositories behind their default branch;
- open pull requests with failing checks or merge conflicts;
- machines that are stale, offline, revoked, or in error;
- machines whose WB version is older than the latest release.

Each row names the machine, the owner (in team spaces), and the repository where the level
allows. Each row links to its detail.

#### REQ: machines-page

The Machines page MUST list each visible machine with:

- owner, name, `cockpit_state` and age;
- WB version, with drift against the latest release;
- operating system and architecture;
- last sync;
- repository count;
- at-risk count;
- open pull request count;
- running agent count.

The owner viewing their own machine also gets an "Open Cockpit on this machine" link to the
loopback Cockpit address. It is labelled as working only from that machine.

#### REQ: repositories-page

The Repositories page MUST merge repositories across machines by forge host and `owner/name`.
It shows:

- a forge badge (GitHub, Bitbucket, GitLab, other);
- the web address, from `remote_url_web`;
- the machines holding a clone, with each one's behind count, worktree count, and at-risk
  count;
- open pull requests and their check state.

A repository known only from machines is listed even when no forge connector exists for its
host.

#### REQ: tasks-and-pull-requests-pages

The Tasks page MUST list tasks across machines at the levels that carry them: by name at
`full`, and by task key at `repositories` (REQ:hidden-is-not-empty). Each task shows its
machines, repositories, lifecycle, owner state, and last activity. The Pull requests page lists
pull requests with their repository, state, merge state, and checks, grouped by repository.

#### REQ: team-stage-board

In a `team` or `company` space, the Stage board MUST show one row per member and one cell per
shared machine. Each cell shows:

- `cockpit_state` and age;
- WB version drift;
- last sync age;
- at-risk count;
- active task count;
- running agent count;
- open pull request count.

A member who shares no machine appears with "No machines shared" and no further detail. The
board never reveals unshared machines or their count.

#### REQ: team-repository-matrix

In a `team` or `company` space, the Matrix MUST show repositories as rows and members as
columns. Each cell says whether the member has a clone, and shows its behind count and
worktree count, at effective level `repositories` or above. Machines shared at `summary` add to
a per-member "+N machines at summary level" note, never to a cell.

#### REQ: read-only

The app MUST NOT change machine state. It may offer, as text to copy, a `wb` command that the
viewer would run on their own machine, and only for their own machines. Actions sent from Cockpit
to machines are a separate, later Feature.

### Bench retirement

#### REQ: bench-parity

Before `sneat.work/bench/dashboard` redirects to Cockpit, Cockpit MUST cover what the bench dashboard
covers:

- the GitHub connection and its installations;
- organisation pages and repository pages;
- the stats, series, and leaderboards;
- latest merges.

Each parity page lists which bench route it replaces, and the redirect maps each bench route to
its Cockpit page.

### Quality

#### REQ: responsive-and-accessible

Every page MUST work from phone width (360 px) up, with no horizontal page scroll. Wide tables
scroll inside their own container. Pages work in light and dark themes, are fully usable by
keyboard, and convey state with text as well as colour.

## Acceptance Criteria

### AC: one-picture-across-machines-and-forges

**Requirements:** cockpit-fleet-view#req:space-fleet-document, cockpit-fleet-view#req:shared-derivation, cockpit-fleet-view#req:repositories-page, cockpit-fleet-view#req:overview-needs-attention

For a person with a Mac and two VMs holding GitHub and Bitbucket clones, the personal space's
Repositories page lists each repository once, with its forge badge and every machine holding
it. An unpushed commit on any machine appears in Overview within one publish and one refresh
interval, naming the machine and the repository.

### AC: honest-freshness

**Requirements:** cockpit-fleet-view#req:machine-freshness, cockpit-fleet-view#req:refresh-cadence

A machine whose heartbeats stop moves from online to stale and then to offline at the stated
thresholds. Its values carry their age, and its last known at-risk work stays in Overview with
that age. A hidden tab makes no fleet requests, and an unchanged document causes no
re-render.

### AC: levels-respected-in-the-ui

**Requirements:** cockpit-fleet-view#req:hidden-is-not-empty, cockpit-fleet-view#req:tasks-and-pull-requests-pages

At `summary` level, a machine shows counts with a "hidden by detail level" note and no
repository names. At `repositories` level, its tasks appear as key prefixes with machine
counts. At `full`, they appear by name. No page shows a withheld field as empty or zero.

### AC: team-views

**Requirements:** cockpit-fleet-view#req:team-stage-board, cockpit-fleet-view#req:team-repository-matrix, cockpit-fleet-view#req:space-switcher-and-addresses

In a team space with three members, one of whom shares nothing, the Stage board shows three
rows. The non-sharing member's row says "No machines shared" and reveals no machine count. The
Matrix fills cells only from machines at `repositories` or above. Switching to the personal
space shows only the viewer's own machines.

### AC: read-only-and-parity

**Requirements:** cockpit-fleet-view#req:read-only, cockpit-fleet-view#req:machines-page, cockpit-fleet-view#req:bench-parity, cockpit-fleet-view#req:responsive-and-accessible

No page issues a state-changing request to a machine. Copy-command text appears only on the
viewer's own machines. Every bench dashboard route has a mapped Cockpit page before the redirect
ships. Every page passes a 360 px layout check and a keyboard-only walkthrough in both themes.

## Open Questions

- Should the fleet document be pushed to the browser (server-sent events) instead of polled
  every 30 seconds, once the number of viewers justifies it?
- Does the Stage board show WB *configuration* drift (for example, different `cockpit.detail` or
  publish intervals across a member's machines), or only versions?

---
*This document follows the https://specscore.md/feature-specification*
