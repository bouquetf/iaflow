# IAFlow

IAFlow is a Go CLI that installs a Codex workflow in a repository, tracks local changes and helps you contribute improvements to the shared catalog. The bundled skills and agent profiles cover planning, implementation, alignment checks, review and deployment.

**[Explore the workflow diagram](docs/workflow.md)** to see what the assistant does, where people decide and how to connect your project's build, tests and deployment procedures.

## Follow parallel stories

Use the [local dashboard](docs/dashboard.md) to track decisions, cycles, reviews and delivery across linked worktrees.

Use the optional [dispatcher](docs/dispatch.md) to run an isolated worker for events selected by a trusted plan.

## Trace required outcomes

Define each mandatory non-functional outcome in a specification under a unique
heading such as `### NFR-A11Y-001`. Explain when it applies and how to verify it.
Keep recommendations and declined checks outside these headings. In a story
and each task, list the applicable IDs on one line, for example
`- NFR: NFR-A11Y-001 NFR-PERF-002`. Use `- NFR: NONE` if none apply and explain
why on the following line.

```sh
iaflow check-nfr story.md task-001.md task-002.md --spec requirements.md
```

Pass project-relative paths, including completed tasks and all relevant
specifications. The command reads plain Markdown lines, ignores fenced examples
and checks declared IDs without changing files or requiring initialization.
Unknown IDs, duplicate definitions and uncovered requirements fail the check.
Review scope, exclusions and actual evidence separately. Existing projects
can keep their manual review process until they adopt the convention.

## Install

Download the binary for your platform from [GitHub Releases](https://github.com/bouquetf/iaflow/releases). Compare the file's SHA-256 digest with the entry in `SHA256SUMS`, rename the binary to `iaflow` or `iaflow.exe`, and place it on your PATH. On Linux and macOS, run `chmod +x iaflow` to make it executable.

On macOS, choose `iaflow-darwin-arm64` for Apple Silicon or `iaflow-darwin-amd64` for Intel. The release workflow cross-compiles both binaries on Linux without running native macOS tests.

On Windows x64, run this PowerShell command in your downloads folder to calculate the digest.

```powershell
Get-FileHash .\iaflow-windows-amd64.exe -Algorithm SHA256
```

You can also build from a clone with Go 1.25 or later.

```sh
go build -trimpath -ldflags="-s -w" -o iaflow .
```

On Windows, use `-o iaflow.exe`. IAFlow uses the pinned go.yaml.in/yaml/v3 module to read project configuration. Git is required to generate patches and merge concurrent changes.

## Set up a project

Create a dedicated branch and run these commands from the target project's root.

```sh
iaflow init --dry-run
iaflow init
iaflow doctor
git status --short
```

If the project already has an `AGENTS.md` file, use `iaflow init --skip-agents-md` and reference the skills in your existing instructions. IAFlow remembers this choice during updates. It can adopt identical files and stops before overwriting conflicting files.

Review and commit the files created under `.agents/skills/` and `.codex/agents/`, along with `.iaflow/workflow.lock` and, if applicable, `AGENTS.md`. The lock stores the original catalog text for offline comparisons. Anyone who clones the repository gets the instructions without having to install the CLI.

In Codex, try “Use iaflow-plan to plan a date filter, including edge cases and tests.” After implementing the change with `iaflow-build`, request a review with `iaflow-review`. The `iaflow_builder` and `iaflow_reviewer` profiles separate responsibilities when delegation is allowed. The CLI installs the instructions. Your assistant follows them under your project's rules.

## Adopt an existing workflow

Use IAFlow 0.2 or newer. Commit your current workflow and lock on a dedicated branch before adoption. The same steps work with an existing 0.1 installation.

```sh
iaflow scan
iaflow compare
iaflow adopt --dry-run
iaflow adopt
iaflow doctor
git status --short
```

- `scan` lists `AGENTS.md`, skill entry points and agent profiles. It counts Python files directly under `tools/` without running or adopting them. Component IDs start with a lowercase ASCII letter and contain lowercase letters, digits, hyphens or underscores.
- `compare` reports missing files, catalog matches, customizations and conflicts. A question mark indicates a possible role overlap inferred from the name. Review the files yourself before deciding whether they serve the same purpose.
- `adopt` writes only `.iaflow/workflow.lock`. It keeps existing baselines and skips unmanaged `AGENTS.md` by default. Matching catalog files become managed. Other skills and profiles remain local extensions. The lock records their paths and SHA-256 digests after CRLF normalization. It never includes the local extension text. Repeating adoption preserves the original digests.
- To select components, pass paths to `adopt`. If an existing file differs from the catalog at the same path, automatic adoption stops. Explicitly selecting it accepts the bundled text as the comparison baseline and keeps the local edits. Selecting `AGENTS.md` also opts it into future diffs and updates.
- `status` and `doctor` report changes to local extensions. `diff` covers managed files only. A missing tracked file fails `doctor`. Review the lock before committing it. Older clients reject adopted locks (schema 2).

### Migrate selected components

Adoption never installs missing catalog files. To add or reconcile a specific catalog component, preview and then explicitly apply the same selection.

```sh
iaflow migrate --dry-run .agents/skills/iaflow-plan/SKILL.md
iaflow migrate --apply .agents/skills/iaflow-plan/SKILL.md
iaflow doctor
git diff
```

Migration recalculates the plan at execution time. It keeps differently named local components intact. Resolve overlapping roles in your project instructions. A conflict blocks the entire plan. After adoption, `update` refreshes only managed components and stops if one disappears upstream. The lock version records the last full refresh. Individual file baselines govern merges after a partial migration.

To undo adoption before migration, restore the previous lock from Git or remove only the newly created lock if none existed. After migration, revert the dedicated commit containing the lock and affected files together.

## Improve the workflow

Edit a skill in your project and test it on a real task. Run `iaflow status` to compare managed files with the installed baseline. Use `iaflow doctor` to check the lock structure and identify missing files. Local edits are allowed. Run `iaflow diff` to inspect them.

To share only the selected skill, follow the [contribution guide](CONTRIBUTING.md). IAFlow does not upload changes automatically.

## Update the workflow

Save your changes in Git, replace the binary with the desired version and run the following commands.

```sh
iaflow version
iaflow update --dry-run
iaflow update
iaflow doctor
git diff
```

IAFlow uses the catalog bundled with the binary, even if it is older than the installed version. Local edits survive when the corresponding catalog file remains unchanged. When both sides change the same file, Git attempts a three-way merge. A conflict stops the entire update before any files are written.

To resolve a conflict, save your edits in Git, restore the original text from the lock, apply the update and reapply the relevant changes. Review automatic merges as well.

If a write fails, IAFlow attempts to restore the previous files. Avoid concurrent writes. An abrupt interruption can leave temporary files or a partial update. Use Git to restore the lock and managed files together. Use a local filesystem that supports hard links.

## What belongs in your project

Keep application scripts, pipeline configuration and business rules in the consuming project. IAFlow does not run pipelines or publish contributions. Review the lock and instructions before trusting them in your project.

See the [changelog](CHANGELOG.md).

## Project capabilities

After `init` or `adopt`, use `iaflow configure --dry-run` to preview a project
manifest. `iaflow configure` creates `.iaflow/project.yaml` once, with deployment
disabled. Edit the project name, language and actual default branch before
enabling any integration. Commit the manifest, local skills and runbook with
your project. Neither the manifest nor local procedures belong in the shared
catalog. Repositories without a manifest can continue using their existing
workflow.

For example, a project that already has these local files could declare:

```yaml
project:
  name: example
  default_branch: trunk
  language: en
conventions:
  contributing: CONTRIBUTING.md
  deployment: docs/release.md
skills:
  build: project-build
  test: project-test
  deploy: project-deploy
  rollback: project-rollback
deployment:
  enabled: true
  trigger: after-merge
  reconciliation:
    after-ci: true
    after-merge: true
    ensure-running: true
    ensure-current: true
  approval: required
  environment: staging
  checks: [readiness, homepage]
  requires: [scripts/deliver.sh]
```

Each skill identifier resolves to `.agents/skills/IDENTIFIER/SKILL.md` with
matching YAML front matter. Add other capability names such as `design`,
`review`, `documentation` or `cleanup` as needed. Use lowercase letters,
digits, underscores and hyphens, starting with a letter. Conventions and
required files are repository-relative UTF-8 files. Symlinks and path
traversal are rejected. Keep secrets outside the manifest. Use `iaflow adopt`
with selected local entry paths to track local extensions.

```sh
iaflow doctor
iaflow capabilities
iaflow plan build
iaflow plan test --json
iaflow plan deploy
iaflow plan deploy --json
```

Doctor checks declared files and bindings in addition to the workflow lock.
Capabilities lists the local procedures. Plan resolves one capability without
executing scripts or inspecting live infrastructure. Adapters can consume
the JSON object and must stop on a nonzero exit. The project owns the meaning
and implementation of each named check. An enabled deployment requires a
project deploy skill, the generic deployment skill and agent, a target, a
nonempty list of checks and explicit human approval. A disabled deployment
blocks both deploy and rollback plans. `manual` waits for a request.
The optional `deployment.reconciliation` block selects at least one event
and one read-only check for an enabled deployment. Omitted flags default to
false. Omit the block to keep existing behavior. Upgrade the CLI and catalog
before adding the block. Older versions reject unknown fields.

At the end of each delivery build (including failure or cancellation) with
`after-ci`, or after integration with `after-merge`, the coordinator follows
the trusted project runbook. Provide probes for readiness (`ensure-running`)
and running artifact identity against the integrated default branch
(`ensure-current`). Inspect the policy with `iaflow capabilities` or
`iaflow plan deploy --json`. IAFlow does not install a listener or execute
probes itself. An external CI workflow must involve the coordinator to run
these checks. Report downtime, drift or missing evidence separately.
Even with a manual trigger, checks can run without authorizing any changes.

`after-merge` asks the coordinator to prepare a plan after integration.
Neither trigger is a background hook. Recovery requires separate approval.

### UI viewport widths

Add this optional section at the top level of `.iaflow/project.yaml` for
affected UI journeys. The example uses CSS pixels. No widths are built in.

```yaml
validation:
  viewports:
    required: [1280, 1440, 412]
    recommended: [768, 1920]
    optional: [320]
```

- **Required** widths need passing evidence for each affected journey.
- **Recommended** widths are advisory. Report gaps separately.
- **Optional** widths are for exploration outside routine runs. A defect
  limited to a recommended or optional width does not block approval by
  itself. Check whether it violates another requirement.

Provide at least one width across the three lists. Omit unused lists.
Use positive integers and list each width only once. Order within each
list is preserved. Use browser viewport widths rather than physical
display resolutions.

Run `iaflow doctor` to validate the manifest and `iaflow capabilities` to
see the policy. For a bound test skill, `iaflow plan test --json` exposes
the lists under `validation.viewports`. Empty lists are omitted. The same
policy is available in all plans except deploy and rollback. Project test
runners can read these lists to select cases. IAFlow does not run tests
or rewrite existing browser suites.

Upgrade the CLI before adding this section. Older versions reject unknown
fields. Use `iaflow update --dry-run` to review the bundled skill changes.
Projects without the section keep their existing validation rules.

## Deployment after integration

With after-merge enabled, the coordinator invokes `iaflow_deployer` with `iaflow-deploy`.
For example, ask it to check the latest integrated revision for the local
environment. Supply a trusted project runbook with target, artifact mapping,
verification, locking and recovery commands. The agent reports any missing
prerequisites and waits for explicit release approval. The CLI installs this
workflow. It does not install a background watcher or deploy during updates.

Existing repositories can preview with `iaflow update --dry-run`, apply
`iaflow update` and check `iaflow doctor`. If AGENTS.md is locally managed,
add the post-merge handoff there as well.

Adopted workflows only update previously selected components. To add
deployment, review and apply the following selection before updating.

```sh
iaflow migrate --dry-run .agents/skills/iaflow-deploy/SKILL.md .codex/agents/iaflow_deployer.toml
iaflow migrate --apply .agents/skills/iaflow-deploy/SKILL.md .codex/agents/iaflow_deployer.toml
```

### Follow pending integrations

Run `iaflow dashboard sync github` after refreshing local Git references, after a build, and after each integration. The dashboard checks the 20 most recently updated pull requests. For open requests targeting the default branch, it compares both tips locally. An unavailable history calls for a refresh. A branch with unique commits on both sides needs linear replay and revalidation. A head already in the target needs a PR status check. Otherwise verify qualification and approval for that head and target.

For new stories, agree on one outcome with explicit scope, checks, budget
and stops. Include a bounded correction after review and final documentation.
Where policy permits, prepare the plan and closure in the same PR and confirm
closure only on verified integration. Keep existing closure requests visible
independently of implementation requests. Record an external wait or dependency
with an owner and resumption signal. Recheck blocked requests when their
dependencies finish. Serialize integrations per target and discard stale
evidence and approvals when either tip changes. Synchronization only reads Git
and GitHub. It never grants approval or merges a request.

## Check an existing worktree

Start with `iaflow preflight --json` in each worktree. Follow the [migration and
dependency checks](docs/preflight.md) before applying changes. A local
archive alone cannot prove integration. See the [dashboard guide](docs/dashboard.md)
for distinct local, published and tested revisions.

## Bounded delivery

Use [iaflow mandate](docs/mandate.md) to plan risk-based checks, compare
the live working tree with an agreed scope and identify when to pause.
The result is advisory. It never grants permissions or runs a delivery.

## Requester decision on coverage

For an independent critical review, follow iaflow-pr-review and its
criterion-by-criterion scope check first. Use the same CI trigger and
reading pack. After review.started record report.available with phase
review.coverage, the full target in base, full source in revision,
causationId of the terminal delivery event, verdict, concise findings
and evidence. Use NO GO for failed CI or missing mandatory evidence.
The dashboard attaches a linked question. On older clients check status
and, only if missing, send one decision.requested linked to the report
with accept assessment only, redirect or defer. Never translate unrelated
letter choices into another decision. A new attempt or changed input
requires a fresh assessment. For local work without CI, present the
report directly, without inventing a build.

Keep the attestation status visible. If a separate mandatory receipt is
missing, explain the missing authority, evidence and next step in the same
handoff. Never replace a pending question. After the actual reply, route
corrections or resume the existing attestation protocol on the same
attempt. Never turn acceptance of coverage into approval of a receipt.
