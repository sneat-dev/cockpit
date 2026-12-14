---
format: https://specscore.md/feature-specification
status: Draft
---
# Feature: Portfolio and discovery handoffs

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/portfolio?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/portfolio?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/portfolio?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-dev/cockpit/spec/features/portfolio?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

A maintainer can explore a public question, bring a useful result into a Git-backed portfolio and revisit the question after a release. This draft describes optional client behavior. The user can work without a hosted discovery provider.

## Problem

A developer may have an idea before a repository. A mature product may span several repositories and share a website. Losing that context between evidence, implementation and release makes it hard to decide whether to build or promote anything.

## Behavior

### Personal portfolio

#### REQ: portfolio-scope

Cover everything the user owns or manages, including pre-project Ideas, dormant work, discontinued products and websites without code. A reader MUST distinguish a discovered candidate from an explicit Owned or Managed decision. Support exclusion and correction. A clone, access grant, name match or past contribution alone proves neither. Offer bulk review of the displayed unconfirmed rows with an explicit count. Keep unrelated repositories separate and surface missing or partial coverage. A personal view may combine authorized sources without copying them into a common repository.

Keep an explicit read-only folder choice as an alternative to GitHub. Read the local working copy, label results as candidates and preserve their sources. Never upload local inputs. Use only recognized metadata files and report skipped sources and truncation. For a reviewed Git relationship keep the existing repository, path, revision and audience rules. Discover covers the inventory, Develop focuses on projects and repositories, Grow on products and sites, Flow on decisions and dormant work. Renewals is a dedicated view of the same workspace.

#### REQ: portfolio-life

Users MUST be able to find dormant and ended work directly, see source, date and reason when recorded and propose keeping, parking, ending or revisiting an item. Show the previous reason and require evidence for reconsideration. Preserve SpecsCore maturity and archive independently. Parked and Stale appear under Dormant with distinct labels. Rejected means Ended. Archived alone implies neither. A stopped direction in a graveyard only describes that direction. Never classify work from inactivity, a failed request, redirects or DNS alone. Only an explicit curated website state of parked signals dormancy. A DNS or registrar status is insufficient.

An Idea, product, website and renewal each have independent decisions. A website may stay online for search traffic after an Idea ends. Support **Keep for SEO** with a reason and flag the need to check old claims and shared uses. A draft MUST show its source and proposed action separately. Stage changes in memory only, allow undo, and discard them on exit, sign-out or switching authenticated users. Keep local drafts on initial in-page sign-in. Label proposed actions separately from recorded lifecycle counts. Any durable change requires the authoritative owner workflow and separate approval for new storage.

#### REQ: repository-previews

After sign-in, Repositories MUST show available public rows from the existing browser cache while GitHub checks for updates. Show each owner as it becomes available, retain the active selection and filters during refresh, and give installed repositories precedence once verified. Keep the existing ten-minute freshness window and conditional requests. Only use matching public rows for public previews and skip previews older than 24 hours.

The owner approved this change on 2026-12-14.

> Also allow opt-in private name previews on trusted devices

Private GitHub App names MUST stay in memory by default. After explicit opt-in, store a single localStorage entry `sneat.cockpit.repoPreview.v1:<uid>:<githubId>` containing only `{savedAt, rows:[{owner:"acme",name:"api"}]}`. Read once after resolving both identities. Each successful repository refresh can write up to 100 private names, even with 100,000 repositories. Store no tokens, code, project links or portfolio contents. Add no Firestore writes. Explain that names can be read on this device and may be stale. Show saved names as read-only while checking access. Never infer permissions or issue requests from them.

The record itself represents consent. Clear it on opt-out, sign-out, identity change, access denial or 24 hours after the last successful save. Check expiry on restore and while open. A closed browser cannot run cleanup until Cockpit opens again. Continue live browsing if storage fails.

#### REQ: project-links

A Space owner or admin can choose an existing GitHub repository or start a new one from Discover, Develop, Grow, Flow or Renewals. Keep the current view through setup, refresh and Space changes. Offer repositories available through the GitHub App on demand and allow manual entry. For a new repository, open GitHub for explicit creation and visibility choice. Guide the user through initializing the default branch and committing `portfolio/focus.yaml` with `items: []`. Confirm the Space connection separately. Retain the local folder option.

In Repositories, show the selected Space and its portfolio. Show every matching project on a repository row in the combined directory and owner view. The row actions button and context menu offer **Assign to a project**. Pick a project by its main repository or key. Users can also propose starting a project from a repository with a root SpecsCore definition. Filter out stale Space data on navigation and account changes. Keep browsing available even if the portfolio is unavailable. Explain missing access or configuration.

The owner approved this change on 2026-12-14.

> Approve optional repositories on each project

The project record at `portfolio/projects/$records/<key>.yaml` retains `repository` and `path`. Plain Git portfolios can start with project records alone. For inGitDB, declare the optional `repositories` column as `[]string` in `portfolio/projects/.collection/definition.yaml` before assigning. Stop if the configured schema is missing or incompatible. Schema changes require separate review. A project may have up to 100 additional distinct GitHub repositories, compared without regard to case. A repository can belong to multiple projects. Existing two-field records pointing at a root `specscore.yaml` remain valid. Nested configs remain outside this reader.

```yaml
repository: example/app
path: specscore.yaml
repositories: [example/backend, example/cli]
```

Build the lookup in memory from one authorized Space portfolio snapshot, with no reads per row and no new Firestore or browser storage. At 100,000 assets, retain the hosted limits and offer local inspection rather than presenting a partial index as complete. One assignment changes one Git record through the existing review tool. Bind the proposal to the account, portfolio repository ID and source fingerprint. Check the linked repository and its audience before publication. Keep private repository names out of public portfolios. Preserve earlier links, reject duplicate, stale and over-limit changes and distinguish a downloaded request from an applied change. Refresh from the default branch after merge.

#### REQ: space-portfolio

GitHub is the default source. Open the signed-in viewer's Personal Space automatically. Switching to a team or company Space loads that Space's repository. A Space owner or admin can enter a GitHub URL or owner/repository, change it or forget it for everyone in that Space. Explain the audience before saving. Without a personal Space, offer explicit creation with the first selection. Never create one on page load. Never install an app or change GitHub permissions automatically.

The server checks current Space membership and the verified viewer's GitHub read access separately. App installation alone is insufficient. Resolve the default branch once and fetch only curated records, focus and native Ideas at that commit. Show the source and revision. Reject replaced repositories, unavailable grants, stale changes, malformed responses and over-limit snapshots. Offer retry and local access. On source, Space or account change, clear previews and ignore late responses. Never combine personal RenewOn entries with a team portfolio. Keep reviewed Git changes in the existing local workflow.

Storage approval on 2026-12-14 supersedes the earlier account proposal.

> May I supersede the account preference with one optional field on the existing `spaces/{spaceID}/ext/cockpit` document? Example for a team — `portfolio: {repositoryId:"98765", org:"example", repo:"portfolio"}`. Personal, team and company Spaces each get their own choice. The repo name and ID are visible to Space settings readers. Owners/admins set or clear it. Each reader needs both Space membership and GitHub access for contents. One settings read per open, one transaction reading and writing that document per change, plus existing Space list and membership checks. Same cost at 100,000 portfolio items, zero idle polling. No user preference, new collection, tokens or cached portfolio data. Open Personal by default and load a shared portfolio automatically when its Space is selected.

The owner replied

> Approve one repository per Space

First-use question on 2026-12-14

> Opus flagged a first-use case under your storage rule. If a Space has never used Cockpit, the `spaces/{spaceID}/ext/cockpit` document doesn’t exist yet. May the first successful repository selection create it using Cockpit’s existing standard defaults plus the approved `portfolio` field? For a team, `require_share_confirmation: false` (true for company), `requested_level: repositories`, `snapshot_history_days: 30`, `updated_at: <time>`. This uses the same one settings read and one write at any portfolio size. Opening a page creates nothing. No machine is connected or shared, and existing settings are preserved.

The owner replied

> Create standard settings on first selection

Store only that optional field on the existing Space settings document. The first selection enables Cockpit if necessary under the [existing Space module contract](https://github.com/sneat-dev/cockpit/blob/main/spec/features/cockpit-spaces/README.md#req-cockpit-module-record), using its standard defaults. Opening a Space alone creates nothing. Repository transfers and renames require an admin to confirm the new name. Reject links and submodules at record paths instead of treating inaccessible records as absent. A missing field means no default. Preserve other settings. No new indexes or browser persistence. At 100,000 assets, bound Git work separately from the fixed settings cost. Stop at 2,000 files, 1 MiB per file or 8 MiB total and explain the local alternative. Never silently save a partial order.

#### REQ: portfolio-focus

Offer **In focus** at the top of Discover for a GitHub or local portfolio. Use one shared `portfolio/focus.yaml` containing only an ordered `items` list of unique `product/<id>` or `project/<id>` references to the same portfolio. An empty list is valid. Resolve file keys in `portfolio/products/$records/` and `portfolio/projects/$records/`. A project record names the repository and path to its config. This reader supports root `specscore.yaml` projects. A product record names the product and links optional projects and websites.

When a scan finds several portfolios, require an explicit choice. Keep edits separate by source. Drag by handle or use keyboard-operable move buttons. Support adding, removing and undoing. A shared focus change never removes the underlying asset. Rank matching records first, then directly linked projects and websites in the same portfolio. An explicit rank wins. Use the earliest matching rank for a shared asset. Preserve date order in Renewals. Use Unlinked to find curated projects and websites without a product link in the current scan. An incomplete scan cannot establish absence from Git. Missing entries remain visible for repair. Invalid lists are read-only.

Keep previews in memory until the user leaves, signs out or changes account. Focus contents stay out of browser storage and Firestore. Show old and proposed orders. Require GitHub sign-in for a review download. Follow local review with the expected file digest or verified absence, valid references and exact diff. A merge changes one file. Updating the checkout and scanning again restores the order. The order costs one file read and at most one write regardless of portfolio size. At 100,000 assets, check only the up to 100 target paths during submission. The bounded discovery scan can be incomplete. Never truncate the saved list to scanned results.

#### REQ: local-review

Sign in with GitHub before preparing a local Git change. Select one owned or managed draft and one GitHub repository. The download MUST contain only the selected change, account ID, destination, key and source digest where applicable. Exclude service records, other drafts, local paths and credentials. Warn that the downloaded file survives session clearing. Browsing remains local and anonymous. The selected repository defines the audience. A local GitHub CLI identity check and live repository write permission are required independently of the browser session. No shared Space or hosted write is authorized.

Use the current GitHub default branch and an isolated WB worktree. Compare the selected source digest or require a new key to be absent. Preserve existing keys and unrelated fields. Show the websites collection definition in the diff if it needs initialization or the approved decision column. Refuse incompatible definitions. A website uses `portfolio/websites/$records/<key>.yaml` with its normalized host as the new key. Embed one bounded `decision` with optional action and reason together and independent optional renewalIntent. Use Git history for prior decisions. Keep existing renewal intent on purpose edits and vice versa. Park and End set the website state to parked and retired respectively. Keep, Revisit and Keep for SEO express intent without claiming availability. Omit unknown state. A website edit never changes service settings.

For a root SpecsCore Idea use the existing repository. Park uses the native reason and date. Revisit unparks eligible work with new evidence. Keep can unpark work. End requests Rejected through the native transition. Preserve evidence in the native Resolution section, validate the index and refuse illegal transitions. Archives and terminal rejections need separate follow-up. Other kinds remain session drafts.

Show repository, audience, base revision, branch and exact staged diff before explicit confirmation. Recheck permissions, identity, audience, base and reviewed tree before publication. Open only a draft pull request through WB. On uncertain submission look up the operation branch first. Preserve local changes on conflict. Never overwrite another request. A pending change has no effect on the default branch. The next local scan of the updated checkout shows the merged or reverted decision. Hosted synchronization remains separate.

#### REQ: renewon

Keep website purpose separate from renewal preference. Offer **Review later**, **Let expire** and **Keep renewing** for a domain or service, including hosting or other shared tools. Show reported expiry, renewal date and auto-renewal separately when known. A stale date is a reason to check. Never claim a service has expired from a date alone. Warn when auto-renewal conflicts with intent or is unknown. A website can remain useful until the current term ends.

Only on explicit request, read a bounded personal snapshot from RenewOn under the signed-in user's existing access. Resolve exactly one personal Space and require a server-confirmed result. Keep records separate from local websites, even for matching names. Offer a clean link to RenewOn without private parameters or referrer. Clear on disconnect, account change, exit or timeout. Do not copy service records to Git, initiate monitoring, change a subscription, renew or cancel anything. Read up to 101 dated records ordered by renewal date from an optional starting date, display at most 100 and distinguish truncation from invalid entries in that page. Disclose that undated records fall outside the query and completed services can appear. Bound the wait and ignore late results. Clear renewal data after five minutes. A failed request MUST leave ordinary discovery available.

### Navigation

#### REQ: choose-context

Offer Discover, Develop and Grow actions for the current context. The picker MUST distinguish Ideas, Projects, Products and Websites within the selected portfolio. A website includes its domain. Show only authorized items, with an explicit Space and repository context where relevant. A topic can start a discovery session without a repository. A repository can still be explored without a portfolio. Never infer ownership from a GitHub organization, hostname or suggested project.

Users can associate an existing project with several products and vice versa. A product can have zero or more websites. A site may serve multiple products. Show roles and destination path on each link. A primary website is optional per product. Reject a second primary or duplicate link, allow changing the primary in one edit, and require a destination choice when none is usable. Show the proposed Git diff before changing any association.

#### REQ: discover

A visitor MUST be able to inspect a small attributed example when available, without signing in. Offer relevant next actions on a public repository or topic. For example, find a public discussion in Riposter, compare evidence in PainSpotter or explore a related insight in WorthyThoughts. Keep research tools in their own applications. Request a bounded, versioned public sample only on demand for a catalog topic. Reject unexpected providers, expired or malformed results and unsupported destinations. Revalidate on reopen and selection. Keep full comparison in the provider. The Cockpit view shows a concise result, origin, date and action. Label examples and partial coverage. Distinguish no matches, unavailable service and stale results. Allow broadening or dismissing. Do not start a subscription, schedule a search or post a reply.

#### REQ: handoff

The client MUST show the destination and exact outbound context before an explicit handoff. Offer a public repository hint only after confirming public visibility. Allow only known destinations and validated public identifiers. Omit private context from URLs, referrers and analytics. Do not forward credentials. Keep the original view accessible. Allow a manual return with the user's own summary and permitted links. Switching context invalidates pending responses. External pages cannot select the user's write target.

### Work with a team

#### REQ: team-draft

A developer MAY choose **Prepare standup** from their own authorized activity. Show the selected window, evidence and intended Sneat Work team. Use the existing Sneat Work standup contract with Done, Today and Blockers. Yesterday is a time filter. Reuse the standup AI skill for assisted drafts from explicit selections only when draft-only mode is verified. Label merges separately from releases. Leave unknowns blank. Allow editing and cancellation. Optional AI requires an approved processor, permission and confirmation of the exact inputs. Always offer manual entry.

For the initial trial, verify the audience and recheck source and destination permissions before copying approved text on request. Limit export to permitted public facts and reviewed user wording. Keep evidence links private. Explain clipboard permanence and require the user to paste and submit in Work. If the audience cannot be verified offer only a blank editor. No automatic transfer or posting.

#### REQ: flow

Offer shared Flow views inside the existing portfolio journey. In Discover, compare selected requests, issues and research by provenance. Let a reviewer accept for review, decline, snooze or link a visible duplicate. A portfolio Idea can precede a project. Require explicit selection and the existing Git review for any save. In Develop show a filtered list or board, blocked tasks, project modules, cycles, dependencies and a roadmap of initiatives spanning projects. Count distinct visible task identities once per scope. Show planned and added scope separately. Display owner, freshness, unknown states and pending changes. A move requires confirmation through the authoritative workflow.

Use built-in filters first. Enable lasting decisions, saved private or team views and planning edits only with an approved owner and persistence contract. Label temporary selections. Reauthorize source, Space, repository where applicable and destination on every read and action. Never disclose hidden filter values, rows or counts. Clear drafts, results and pending actions on account, Space or grant changes. Reject late responses. Team features MUST remain optional. Allow declining a connection without leaving the current view.

### Shared progress example

Sneat Work owns these rules. Cockpit temporarily hosts this public test example until the Work team publishes the shared contract in the public Sneat Work repository. Require that publication and a common revision before production use. Simulate the initiative and cycle below in memory only. Any lasting initiative, module, dependency or cycle state requires separate approval. At the same observation time include these synthetic items in one simulated initiative.

| Item | How it appears | Contribution |
|---|---|---|
| Git task A | Two projects and a Work shortcut, completion recorded in the merged plan | One completed |
| Work task B | Open, linked to A for context, independently actionable | One open |
| Work task C | Visible, state mapping unavailable | One unknown |
| Task D | Viewer lacks permission | Omitted entirely |

Both clients show **1 of 3 completed, 1 unknown**. Identify a task by owner, source scope, kind and stable key. Follow shortcuts to the authorized target. Independent related tasks count separately. Use the authoritative Work completion state or the merged Git task state. A merged code change alone has no effect. If C joined after cycle start, show 1 of 2 planned tasks complete and C separately as added scope. Once persistence is approved, the same rules apply to saved views under current grants.

### Team decisions

#### REQ: team-return

Offer Work for a team retrospective and let users inspect authorized delivery progress from Work in Cockpit. Use the same handoff protections as discovery. Keep meeting contents, personal data and voting in Work. A user can propose a sanitized improvement for review. In Grow, only current release evidence for the selected product and current contact permission may enable review of a customer response in the owning channel. Recheck both before export. Never send or subscribe automatically.

### Repository sponsorship

#### REQ: sponsorship

On the public GitHub repository page near the README or repository links, offer **Maintain this project? Preview ReadmeAds sponsorships** as a secondary action. Show it only for a confirmed public, non-archived repository. A visitor can explore the publisher workflow without being treated as an owner. In Grow for a confirmed product offer **Explore sponsoring open-source projects**. Do not show that action merely because someone visits another project's repository.

Use fixed links to [ReadmeAds for publishers](https://readmeads.com/publishers/) and [ReadmeAds for advertisers](https://readmeads.com/advertisers/), labeled as previews. Show only destinations enabled by the integration owner. Omit the repository action when visibility is unknown, private or changes before selection. Require an explicit click, suppress the referrer and omit parameters. No third-party widgets, speculative requests, repository details, tracking or automatic enrollment. Dismissal MUST leave normal repository actions intact. Neither link edits a README or implies that sponsorship is available. The project maintainer retains review and approval.

### Develop and grow

#### REQ: save

Offer Save as Idea, attach to existing Idea and dismiss. Keep the guest draft in the same tab through initial sign-in. Clear private state when switching between authenticated accounts or Spaces. Reconfirm target and access after authentication. Use [SpecsCore Ideas](https://github.com/specscore/specscore/blob/main/spec/features/idea/README.md), including a proposal for a change to an existing Feature. Respect module configuration, archive identity and project repositories. Allow a portfolio Idea when there is no product. Require original conclusions and permitted references. Surface rejection of copied third-party reports before creating a change. Show source permissions, audience, destination branch, content diff and pending change link.

Use the owning backend's authorized Git change workflow. A pending proposal MUST remain distinguishable from a merged Idea. Never write directly into an index. Show the last confirmed revision and refresh the view after successful synchronization without requiring a manual reload. A conflict offers comparison and resubmission. If a separate product association fails after the Idea merges, retry only the link. Denied access stops the operation and clears affected private views. No change to a checkout is required to browse.

#### REQ: follow-up

With a confirmed product and a reviewed Git link between the Idea, release and current public proof, offer a return to the original evidence or a review of a possible response. A website improvement can be proposed for a chosen eligible destination. Show a missing proof or missing permission before any claim or edit. A user MUST be able to skip all actions. Generating a suggestion never publishes content. No cloud dependency may block existing repository, machine or worktree operations.

## Acceptance Criteria

### AC: picker (verifies REQ:choose-context)

**Given** a visitor without a repository and two products sharing a site
**When** the visitor explores a topic and an authorized owner later removes one primary
**Then** exploration works independently, the other product keeps its primary and a campaign on the first requires a destination choice.

### AC: preview (verifies REQ:discover)

**Given** examples, an empty result and an unavailable provider
**When** a guest navigates the actions using only the keyboard
**Then** each state has a distinct accessible label and usable next step. No sign-in or background search is triggered by rendering.

### AC: return (verifies REQ:handoff)

**Given** a public result and a separate private project
**When** a visitor opens a provider, returns and switches context during loading
**Then** only confirmed public inputs leave Cockpit and the late result cannot populate the new context.

### AC: git-review (verifies REQ:save)

**Given** an unsigned visitor with a draft
**When** they sign in, confirm a change, merge it and encounter a conflict on the separate product link
**Then** the draft survives authentication, the merged revision appears automatically and retrying the link creates no duplicate Idea.

### AC: sponsorship (verifies REQ:sponsorship)

**Given** a public active repository, private and archived fixtures and a confirmed product
**When** a visitor dismisses the action or opens either preview
**Then** only the active public repository offers the publisher route, the product offers the advertiser route and dismissal sends nothing. Opening a route sends no context, performs no mutation and leaves the original view available.

### AC: release (verifies REQ:follow-up)

**Given** an unverified release followed by a verified one
**When** the owner inspects both and skips follow-up
**Then** only the verified one offers a release-specific response, no communication occurs and normal development actions remain available.

### AC: draft (verifies REQ:team-draft)

**Given** a merge, a private blocker and a verified team
**When** I review a manual draft, cancel, then retry after access expires
**Then** cancellation and expiry leave the clipboard untouched and no submission occurs.

### AC: flow (verifies REQ:flow)

**Given** an in-memory fixture with two projects sharing one task and a restricted source
**When** I inspect an initiative, filter the board and switch Space during refresh
**Then** visible counts agree with the authorized Work view, the shared task counts once and no old results appear.

### AC: team-return (verifies REQ:team-return)

**Given** an agreed improvement and a release for a different product
**When** I return from Work and decline further action
**Then** I can inspect permitted progress without seeing meeting data, a customer reply is unavailable and no transfer occurs.

### AC: inventory (verifies REQ:portfolio-scope)

**Given** a managed website, an owned project, an archived Idea, and a contribution-only repository
**When** I select local sources and review proposed matches
**Then** all four are visible for review and I can confirm the first three, exclude the fourth and undo my choices without writing to Git.

### AC: lifecycle (verifies REQ:portfolio-life)

**Given** a parked approved Idea, a stale Idea, a rejected Idea, an implemented archive and an ended direction sharing a name with a site
**When** I filter dormant, ended and archived work and draft a return
**Then** the filters preserve these distinctions, show recorded reasons where available and require new evidence for a revisit without changing source history.

### AC: retain (verifies REQ:portfolio-life)

**Given** an Idea and a website that also serves another product
**When** I stage ending the Idea and keeping the website for SEO
**Then** both decisions appear independently in review, the other product remains intact and no publication or availability claim occurs.

### AC: renewal (verifies REQ:renewon)

**Given** a retained site with an old expiry date and a separate service with auto-renewal on
**When** I choose to let the site expire and keep renewing the service, then change my mind
**Then** each preference can be changed independently, provider settings remain untouched and the recorded date remains unverified.

### AC: limits (verifies REQ:renewon)

**Given** a late response, an unavailable provider or a change of account
**When** I cancel, leave the page or lose my session
**Then** private results and drafts are cleared on leaving or account change, stale responses cannot repopulate them and a provider failure preserves local work.

### AC: decision-save (verifies REQ:local-review)

**Given** a parked Idea and a useful website
**When** I sign in with GitHub, choose repositories and confirm each change separately
**Then** the reviewed diffs preserve independent history, a draft PR is distinguishable from a merge and scanning the updated checkout restores both decisions without any provider operation.

### AC: decision-conflict (verifies REQ:local-review)

**Given** a Git review with an expected source and destination
**When** the identity, permission, audience, source or base changes or a submission response is lost
**Then** the workflow stops on a mismatch, preserves the local proposal and looks up the existing request before retrying.

### AC: focus-order (verifies REQ:portfolio-focus)

**Given** a shared portfolio with products, projects and a website
**When** I drag a product, move a project with the keyboard, undo and submit a revised order through Git review
**Then** the new ranking is visible immediately, only the focus file is proposed and a new scan of the merged checkout reads the saved order.

### AC: focus-boundaries (verifies REQ:portfolio-focus)

**Given** two portfolios with identical keys and a missing reference
**When** I switch portfolios, change account or try to save a stale or invalid order
**Then** drafts remain isolated by source, account changes clear drafts and the saving tool refuses missing, duplicate or stale inputs.

### AC: space-default (verifies REQ:space-portfolio)

**Given** an owner who selected a repository and a second signed-in device with no folder API
**When** the owner opens Portfolio or an authorized teammate selects the configured Space
**Then** the current committed order and revision appear without another repository selection. Choosing a local folder keeps the default unchanged.

### AC: space-access (verifies REQ:space-portfolio)

**Given** a shared Space, a reader, an admin and two overlapping requests
**When** a reader attempts a change, GitHub access is lost or the viewer switches Spaces during loading
**Then** unauthorized writes fail and unavailable or stale contents stay hidden. An admin can clear the setting without GitHub content access. A subsequent visit offers setup.

### AC: setup-everywhere (verifies REQ:project-links)

**Given** an owner with a portfolio Space
**When** they choose an existing repository or start a new one on any of the five tabs
**Then** they can complete the GitHub steps and connect from the same tab, and an ordinary member cannot change the Space source.

### AC: repository-projects (verifies REQ:project-links)

**Given** two projects referencing one repository and a third eligible project
**When** the user opens the repository actions, selects Assign to a project and prepares a link to the third project
**Then** both earlier links remain visible, the third appears after merge and refresh, and switching to another Space hides all three unless independently linked there.

### AC: early-rows (verifies REQ:repository-previews)

**Given** saved public pages or a slow organization
**When** I open Repositories and select an owner while GitHub requests are pending
**Then** available rows appear before the slow response and refresh without resetting my selection.

### AC: trusted-device (verifies REQ:repository-previews)

**Given** private GitHub App repositories and a linked account
**When** I enable previews, reopen Cockpit and subsequently lose access
**Then** only bounded read-only names appear while access is pending, the saved record is removed on denial, and a late response cannot enable previews.

## Open Questions

- Which host can enforce draft-only execution? Keep AI off until the standup skill contract explicitly supports drafting without submission and a no-write test passes.

- Which public providers can support a reviewed handoff at launch? What refresh latency can the Git reader guarantee?

---
*This document follows the https://specscore.md/feature-specification*
