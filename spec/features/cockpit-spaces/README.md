---
format: https://specscore.md/feature-specification
status: Draft
---

# Feature: Cockpit Spaces

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-spaces?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-spaces?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-spaces?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/cockpit-spaces?op=request-change) |
**Status:** Draft
**Source Ideas:** —
**Decision:** [WB 0005](https://github.com/sneat-dev/wb/blob/main/spec/decisions/0005-sneat-dev-desk.md)

## Summary

Cockpit runs on Sneat spaces. It defines no tenancy of its own.

- **Personal space.** Every person who signs in to Cockpit has one. Every machine they connect is
  owned by them and lives there. Only they see it.
- **Team and company spaces.** The owner can **share** a machine into a `team` or `company`
  space at a **share level**: `summary`, `repositories`, or `full`. The level that takes effect
  is never higher than the machine's own detail level
  ([cockpit-connect](https://github.com/sneat-dev/wb/blob/main/spec/features/cockpit-connect/README.md)#req:detail-level-applied-on-the-machine).
- **Space roles** decide who may share machines, who may confirm shares, and who may see.
- **Directories.** GitHub organisations or enterprises and Entra ID / Active Directory may
  later fill a space's membership. They never decide what a machine shares.

This Feature specifies the data model, the sharing rules, and authorisation. What the pages
show is [cockpit-fleet-view](../cockpit-fleet-view/README.md).

## Problem

A team lead wants to see where each developer's machines stand. A developer wants that without
handing their employer their personal side projects, or task names they consider private.
Tenancy that is all-or-nothing per account fails one of them. Sharing must be:

- per machine;
- per space;
- capped by what the machine sends;
- revocable by the machine's owner at any time.

## Behavior

### Spaces and the Cockpit module

#### REQ: cockpit-space-types

Cockpit MUST operate only on spaces of type `personal`, `team`, and `company`
(`sneat-go-core/coretypes`). Other space types are not offered in Cockpit and are refused by its
API.

#### REQ: personal-space-ensured

On a person's first Cockpit sign-in, Cockpit MUST use their existing personal space or create it
through the Sneat space lifecycle, and enable the Cockpit module on it. Every machine connection
binds to this space (cockpit-connect#req:space-chosen-at-approval). No one but the person may be a
member of it in Cockpit's eyes. A personal space never has shares.

#### REQ: cockpit-module-record

Enabling Cockpit on a space MUST create the space module record at
`/spaces/{space}/ext/cockpit`. It holds the space's Cockpit settings:

- `require_share_confirmation` (bool, default `false` for `team` and `true` for `company`);
- `requested_level`, the level the space asks members to share at (default `repositories`);
- `snapshot_history_days` (default 30, maximum 90).

Only a space `owner` or `admin` may enable Cockpit on a `team` or `company` space or change these
settings.

### Machines and snapshots

#### REQ: machine-owned-in-personal-space

A machine record MUST live at `/spaces/{personal}/ext/cockpit/machines/{machine_id}`. It holds:

- the owner's user id;
- the machine name;
- the WB version, operating system, and architecture;
- the machine's declared detail level and `task_key_id`;
- the last heartbeat time;
- the hash and time of the latest accepted snapshot.

Machine credentials are stored apart from the machine record, only as peppered digests, as the
hub's machine credentials are. No other space holds a copy of the machine or of its snapshots.
Shares refer to the machine.

#### REQ: snapshot-stored-once

A snapshot accepted under cockpit-connect MUST be validated against its declared level, and one
that exceeds it is refused. Cockpit then stores it once, under the machine:

- the latest snapshot;
- history, kept for the longest `snapshot_history_days` among the machine's personal space and
  the spaces with an active share, and pruned past that.

Deleting a machine deletes its snapshots, its history, and every share of it, and revokes its
credential.

### Sharing

#### REQ: share-record

A share MUST be a record at `/spaces/{space}/ext/cockpit/shares/{machine_id}` holding:

- the machine's owner and machine id;
- the `level` (`summary`, `repositories`, or `full`);
- the `state` (`pending`, `active`, or `revoked`);
- who created it and when;
- who confirmed it and when.

A machine has at most one share per space. A new share in a space that has one replaces it.

#### REQ: share-levels

A share level MUST select, from the machine's stored snapshot:

- **`summary`**: machine facts (name, WB version, operating system, architecture, online
  state, last heartbeat, last sync) and aggregate numbers only:
  - repository count and counts by forge host;
  - counts of at-risk work by risk code;
  - counts of open pull requests and failing checks;
  - agent counts by state.

  It includes no repository identity.
- **`repositories`**: `summary`, plus everything the cockpit-connect `repositories` detail level
  carries, including repository identities and task keys.
- **`full`**: everything the machine sent at `full` detail.

The effective level of a share is the lower of the share level and the machine's current
detail level. Lowering the machine's detail level lowers every share's effective level from
the next snapshot on. Raising it never raises a share above its own level.

#### REQ: who-may-share

Only the machine's owner MAY create a share or raise its level. They may do so into a space
where they hold the role `owner`, `admin`, or `contributor`. A `spectator` may view but not
share. An `excluded` member may neither share nor view. Anyone who isn't the owner, including a
space admin, can never create or raise a share of someone else's machine.

#### REQ: share-confirmation

In a space with `require_share_confirmation`, a new share or a raised level MUST stay `pending`
until a space `owner` or `admin` confirms it. While pending, the space shows nothing from the
machine, or keeps showing it at its previous confirmed level. An admin may decline a pending
share, which revokes it.

#### REQ: share-revocation

The machine's owner MUST be able to revoke or lower a share at any time without approval. A
space `owner` or `admin` MAY revoke a share in their space. Revocation takes effect on the next
read: Cockpit never serves a revoked share's data, including from caches. Revoking a share doesn't
touch the machine, its credential, or other shares.

#### REQ: leaving-a-space-revokes-shares

When a person leaves a space, is removed from it, or becomes `excluded`, Cockpit MUST revoke all of
that person's shares in that space in the same transaction as the membership change. Their
machines, credentials, and other shares are untouched, and their machines keep publishing.

### Authorisation

#### REQ: read-authorisation

A read of machine data MUST be allowed only when the viewer is signed in and one of these holds:

- the viewer owns the machine, reading through their personal space at the machine's full
  stored level; or
- the viewer holds a role of `spectator` or above in a space with an `active` share of the
  machine, and reads through that space at the share's effective level.

The level is applied on the server before any response is built. Responses never carry data
above the effective level, including in counts that would reveal a hidden identity. Every read
names its space, and Cockpit never merges data across spaces in one response.

#### REQ: no-anonymous-access

Cockpit MUST serve no machine, repository, or space data without a signed-in viewer. There are no
public or link-shared fleet pages in this Feature.

### Membership and directories

#### REQ: invitations-through-invitus

Inviting members to a Cockpit space MUST use the Sneat invitation flow with the invite gate
`cockpit.space_join`. Accepting an invite never shares a machine. Cockpit then offers the new member
a choice of their connected machines to share, with the space's `requested_level` preselected
and nothing selected by default.

#### REQ: membership-source-recorded

Every Cockpit space membership MUST record its `source`: `manual`, or the name of a directory
connector. A directory-sourced membership can be created and removed by its connector and by a
space `owner` or `admin`. A connector MUST never create, raise, or keep a share: shares remain
the machine owner's acts, and REQ:leaving-a-space-revokes-shares applies to removals by
connectors too.

### Audit

#### REQ: audit-log

Cockpit MUST append an audit event, and never update or delete one, for each of the following:

- a machine connected, reconnected, disconnected, or deleted (in the personal space);
- a share created, raised, lowered, confirmed, declined, or revoked;
- a member joined, left, or changed role (with its source);
- Cockpit settings changed (in the space concerned).

Each event records the actor, the time, the subject ids, and the levels before and after. It
records no snapshot content. A space `owner` or `admin` can read their space's audit log, and a
person can read their own personal space's log.

## Acceptance Criteria

### AC: personal-by-default

**Requirements:** cockpit-spaces#req:personal-space-ensured, cockpit-spaces#req:machine-owned-in-personal-space, cockpit-spaces#req:snapshot-stored-once

A person signing in for the first time gets a personal space with Cockpit enabled. A machine they
connect with "Personal only" is visible to them and to no one else. Its snapshot exists once.
Deleting the machine removes its snapshots, shares, and credential.

### AC: share-capped-by-machine

**Requirements:** cockpit-spaces#req:share-record, cockpit-spaces#req:share-levels, cockpit-spaces#req:read-authorisation

A machine publishing at `repositories` detail, shared into a team at `full`, is read by a team
member at `repositories`. Shared at `summary`, it is read with aggregate numbers and no
repository identity, and no response from that space reveals one. A member of a second space
without a share of that machine sees nothing from it.

### AC: owner-controls-sharing

**Requirements:** cockpit-spaces#req:who-may-share, cockpit-spaces#req:share-confirmation, cockpit-spaces#req:share-revocation

A space admin can't share or raise another person's machine. In a space requiring
confirmation, a new share stays invisible until an admin confirms it. The owner's revocation
removes the machine from that space's very next read, while the machine keeps publishing and
other spaces are unaffected.

### AC: leaving-revokes

**Requirements:** cockpit-spaces#req:leaving-a-space-revokes-shares, cockpit-spaces#req:membership-source-recorded

Removing a member from a space, whether by hand or through a directory connector, revokes
their shares there in the same transaction. Their machines stay connected and visible in their
personal space and in their other spaces. No connector action creates or raises a share.

### AC: invites-never-share

**Requirements:** cockpit-spaces#req:invitations-through-invitus, cockpit-spaces#req:no-anonymous-access

Accepting a `cockpit.space_join` invite adds the member and shares nothing until they choose
machines. A request without a signed-in viewer receives no fleet data.

### AC: audited

**Requirements:** cockpit-spaces#req:audit-log, cockpit-spaces#req:cockpit-module-record, cockpit-spaces#req:cockpit-space-types

Every share, membership, and settings change appears once in the right audit log with the
actor and levels, and with no snapshot content. Only owners and admins of a team or company
space can change its Cockpit settings. Cockpit refuses a `family` or `club` space.

## Open Questions

- Should a `company` space be able to require a minimum share level as a condition of
  membership, or only request one (`requested_level`)? The current lean is request only: a
  floor would push people to share more than they chose.
- Plan limits (machines per person, members per space, history days) and where the paid
  boundary sits within team features.

---
*This document follows the https://specscore.md/feature-specification*
