# Changelog

## 0.11.0

- Check mission outcomes with `iaflow dashboard complete`. A planning
  session can finish while implementation remains pending. Partial results
  identify the remaining work, its owner and the condition for resuming.
- Track progress with stable task IDs. When the scope changes, explain
  which completed tasks still apply or reopen them for verification.
- Preview tracking gaps with `iaflow dashboard reconcile`. See the event
  behind each discrepancy and the next step. Separately authorized
  corrections can adjust displayed counts or link a dependency across
  runs. They preserve the original journal and can be reversed.
- Filter the dashboard by agent actions, human decisions and waits.
  Outstanding questions remain visible across filters. Inspect unfinished
  tasks, conflicting revisions and outstanding checks after a merge.
- Verify squash merges against Git and cached pull request evidence.
  Link historical sessions to local work or follow-ups in the private
  plan. New observations invalidate outdated labels.
- Run checkout and Go setup on Node.js 24 in GitHub Actions.

Upgrade the CLI and dashboard monitors together. Stop older monitors,
preview `iaflow update --dry-run`, review the changes, then run
`iaflow update` and `iaflow doctor`. Rebuild the dashboard, restart
monitoring and reload the page. Check `iaflow dashboard capabilities`
on every client before using checked missions, task inventories or
correction writes. Older readers ignore the separate correction journal.
Keep both journals together. Existing v1 events need no migration.

## 0.10.0

- Explore story dependencies, outcomes, task graphs, status explanations,
  commit subjects and timelines in the local dashboard. Use an optional
  private plan to include work that has not started.
- Distinguish readiness from verified integration. Keep the workflow open
  for outstanding changes across worktrees, pending branches and known
  open pull requests targeting the default branch.
- Show incomplete observations instead of reporting completion when a
  dashboard source is unreadable or an open or draft PR lacks a target.
- This release also includes the changes listed under 0.8.1 and 0.9.0
  since the last published release, 0.8.0.

Upgrade the CLI and dashboard monitors together before using new event
fields. Stop older monitors, preview the project update with
`iaflow update --dry-run`, then apply the reviewed update and run
`iaflow doctor`. Rebuild the dashboard, restart monitoring and reload
the page. Existing v1 journals need no migration.

## 0.9.0

- Document the delivery workflow, human decisions and local extension points.
- Check story coverage before requesting a decision and surface outstanding waits.
- Track follow-up stories separately and display local measurement progress.
- Add an optional dispatcher for trusted plans and isolated workers.

- Plan a bounded outcome with explicit scope, budget and permitted publication steps.
- Recheck actual changes and add risk-based controls without dropping project gates.
- Stop at missing prerequisites, increased risk and independent human decisions.
  The command does not execute operations or issue attestations.

## 0.8.1

- Check managed worktrees, versions and integration evidence before starting.
  Preview by default. Apply only an authorized reconciliation.
- Compare local and remote heads with the tested commit and mark stale CI.
  Upgrade all dashboard readers before recording new head fields.
- Generate scoped Markdown drafts from dashboard history.

## 0.8.0

- Pair independent PR reading packs with explicit human review decisions.
  Keep attestation, finalization and merge approval separate.

- Plan bounded outcomes with focused corrections, final documentation,
  evidence reuse checks and conditional closure in one PR for new stories.
  Existing delivery gates and separate human decisions remain in force.
- Distinguish external and dependency waits from pending choices. Group
  explicitly linked questions and browser alerts while retaining each reply.
- Show the recorded candidate, remote head, dated verdict and last terminal
  CI result with its SHA and freshness. A target SHA change expires old CI.
  Existing v1 logs remain readable. Omit decisionGroup on older clients.

## 0.7.1

- Show the next verification step for open pull requests targeting the
  default branch. Distinguish diverged branches, commits already integrated
  and unavailable local history. Refresh Git references before running
  `iaflow dashboard sync github`.
- Request the 20 most recently updated pull requests in descending order.
  Existing manifests and workflow settings need no changes.

## 0.7.0

- Configure optional read-only deployment reconciliation after CI or after
  integration. Choose service readiness, revision verification or both.
  Inspect the plan with `iaflow plan deploy --json`.
- Checks never authorize rollout or recovery. Existing manifests remain
  compatible. Run `iaflow update` to refresh the deployment guidance.

## 0.6.0

- Track parallel stories, decisions, validation history and delivery stages in
  a local, read-only dashboard shared across linked Git worktrees.
- Use `iaflow dashboard sync github` to inspect recent public pull requests,
  default branch integration, tags and releases. Ancestry checks use local
  Git history. The dashboard otherwise works offline.
- Run `iaflow update` to refresh coordinator guidance. Existing project
  manifests remain valid. Automatic monitoring and opening are opt-in.

## 0.5.2

- Clarify how to plan manual security checks, resume interrupted checks and
  review evidence for the exact release candidate. Mandatory automated checks
  still apply. Run `iaflow update` to refresh the planning, build and review skills.

## 0.5.1

- Run release tests on Linux and Windows so macOS runner shortages no longer
  block publication. Linux still cross-compiles macOS binaries for Intel and
  Apple Silicon. These binaries are not tested on macOS.

## 0.5.0

- Configure required, recommended and optional UI viewport widths per project.
  Inspect the policy with `iaflow capabilities` or `iaflow plan test --json`.

## 0.4.0

- Create an optional project manifest with `iaflow configure` and validate local conventions and skill bindings with `iaflow doctor`.
- List project skills with `iaflow capabilities` and preview a procedure with `iaflow plan CAPABILITY`. Use `--json` for automation.
- Add a deployment skill and agent for verified default branch integrations. Deployment is disabled by default and requires explicit human approval.
- Run `iaflow update --dry-run` to preview catalog changes. Existing projects can continue without a manifest.

## 0.3.0

- Add `iaflow check-nfr` to check non-functional requirement IDs across specifications, stories and tasks.
- Update the planning, build and review skills to trace requirements and verification evidence.
- Run `iaflow update` to refresh managed skills. Existing projects can adopt the Markdown convention gradually.

## 0.2.0

- Inventory existing workflows and show potential role overlaps for human review.
- Adopt existing components with a schema 2 lock, preserving project instructions and local extension content.
- Preview and apply selected catalog migrations without installing unrelated files.
- Prepare selected contributions with `iaflow contribute prepare`. Existing contribution commands remain compatible.

## 0.1.1

- Stop the update if another process changes the workflow lock during planning.

## 0.1.0

- Install planning, implementation and review skills offline with two Codex agent profiles.
- Preserve existing project instructions with `--skip-agents-md`.
- Compare local changes with the original catalog and export selected changes as Git patches.
- Preview updates and apply three-way merges. Stop before writing any files if a conflict occurs.
