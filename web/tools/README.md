# Save a Portfolio decision through GitHub

GitHub is the default source. Sign in, choose a Space and enter a repository URL or owner/repository. The owner or admin sets one source for that Space. The repository name is visible to Space settings readers. Each viewer needs GitHub read access and the GitHub App needs access to the repository. Open the same Space on another device to read the current default branch. **Choose folder** reads a local checkout without changing the saved setting. **Disconnect** removes the Space setting and leaves Git unchanged.

You choose which decision to download. The local review command uses your own GitHub account and creates a draft pull request only after you confirm the exact diff. A draft branch is visible to repository readers and connected applications as soon as it is pushed.

1. In a trusted Cockpit checkout use Node 24.12 or newer, pnpm and `pnpm --dir web install --frozen-lockfile`. Have Git, GitHub CLI, WB and SpecsCore on your path. Configure WB with your projects root. Use `gh auth login` for github.com with the same GitHub account as Cockpit. Use a trusted repository with a default branch and write access. Verify Git push credentials use that same account.
2. In [Portfolio](https://cockpit.sneat.dev/portfolio) open the Space portfolio or choose its local checkout. Choose an Idea or website, mark your role, stage a decision and open **Review drafts**. Sign in with GitHub and enter the destination as **owner/repository**. For an existing record use the original checkout name. For a new website choose your portfolio repository. Check for any existing alias or custom key before creating a record.
3. Download one private request. It includes your GitHub ID, the repository, the decision and the expected source fingerprint if present. It survives sign-out. Use your actual download path in the command below.

```sh
pnpm --dir web portfolio-review ~/Downloads/portfolio-review.json
```

4. Verify the destination and audience before typing `prepare`. WB creates a dedicated local worktree. Read the entire staged diff, including any index and schema changes. The first website can introduce its collection definition. Check the rights to share all facts and references. For public repositories anyone can read your reason. If approved, type the exact repository and visibility shown. WB commits and submits a draft PR. Follow its link for review under that repository's policy.
5. Update the local checkout after merge and scan again. The next scan reads the recorded decision. Keep renewal changes with the provider. Delete the private request when finished.

## Reorder a portfolio

Open your Space or the checkout containing the portfolio, then use **In focus** in Discover. If the scan found several portfolios, select one. Drag a handle or use the up and down buttons. You can add portfolio products and projects, remove them from the list or undo the draft. Select **Review order**, sign in, verify the original repository and download one request. The same local command checks the scanned version and the referenced files, then proposes a change only to `portfolio/focus.yaml`. The order is shared with repository readers. Leaving the page clears unsaved changes.

## Recovery

- For an uncertain result, run the **same file** again. The command checks for the existing PR first. A branch without a PR, a changed source or a changed base requires inspection. Never overwrite the branch. Compare the worktree and current checkout before refreshing the proposal.
- Stopping after preparation leaves a local review worktree. Inspect it with WB and preserve any wanted edits before retiring it through the repository's normal workflow.
- Parking and un-parking use SpecsCore. Ending requests Rejected. Terminal and archived Ideas may require a follow-up Idea. Website purpose never certifies a site is live. Roles, service records and unrelated drafts stay out of Git.
- `pnpm --dir web test:portfolio` exercises disposable Git repositories and native SpecsCore commands with simulated GitHub and WB responses.

## Project assignments

In **Repositories**, select the portfolio Space. Open a row’s **•••** menu or right-click and choose **Assign to a project**. Select a project or start one from a repository with a root `specscore.yaml`. The main repository remains linked. A project can list up to 100 additional repositories.

Download the assignment and use the same local `pnpm --dir web portfolio-review ~/Downloads/portfolio-review.json` command with your actual path. Review the destination, audience and single project diff. Private or internal names require a private portfolio. After the draft PR merges, choose **Refresh projects**. A download alone changes no links.

A plain Git portfolio needs no inGitDB setup. For an inGitDB portfolio, review `portfolio/projects/.collection/definition.yaml` separately. The project columns are `repository` and `path` (strings) and `repositories` (optional `[]string`). The assignment tool stops if the definition needs updating.
