# From a request to a verified delivery

This guide describes the IAFlow 0.11.0 source tree. Run `iaflow version` and
`iaflow doctor` in your project before using the examples. The CLI installs
instructions, checks project configuration and records progress. A coding
assistant follows those instructions and invokes the tools your project provides.
Your CI provider runs the pipeline configured in your repository.

## Ending a mission

Agree on the mission type, scope and expected result before launch. Check
that all clients sharing the journal support checked missions before using
the [checked completion protocol](dashboard.md#checked-missions). Keep
older clients on legacy cycles until the upgrade is coordinated.

For example, a planning mission can finish with an approved draft while
implementation remains pending. Record the draft as evidence of the plan.
Leave implementation, review and delivery on their own tracks. For a
partial result record the remaining work, owner and condition for resuming.
After a rejected write, reread the current checkpoint and resolve conflicts
before retrying. Never erase the journal to repair a failed transition.

## Tracking work across revisions

Use the [task inventory](dashboard.md#scoped-task-inventory) when all
journal clients support it. Record every task, including removed work
with its disposition. Only done tasks count toward completion. Three
done, one deferred and one blocked give 3/5. A change of target, source,
PR or CI attempt requires a fresh scope comparison. Justify unaffected
work and reopen affected tasks. Keep the candidate's CI and human decisions
separate from that comparison. Track documentary closure in its own
checked mission with a distinct cycle and fresh task IDs.

## Reviewing tracking gaps

With a compatible client, run [dashboard reconciliation](dashboard.md#reconciling-journal-gaps)
at startup, on resume, after candidate changes, terminal CI and integration,
and before closure or handoff. Compare the mission result with outstanding
scope, dependencies and delivery. A completed planning PR can still leave
implementation pending. Investigate missing evidence and bring open choices
to the person responsible. Continue independent authorized work.

Keep the preview read-only until every journal client supports corrections
and a human authorizes the exact change. If a checkpoint changes, inspect
a fresh preview. Compensating a correction requires a separate decision.
Keep completed stories archived.

## Who does what

Read down the diagram for a story delivered through a pull request.
**Blue rectangles** show agent work, **amber nodes** show human participation,
**green rounded boxes** show tool results and **dashed arrows** connect project
extensions. Each approval covers only the named action. A declined or deferred
action stays paused. Independent work can continue.

```mermaid
flowchart TD
    H{"Human · Define the outcome and constraints"}
    P["Agent · Check prerequisites and plan acceptance tests"]
    S{"Human · Agree on scope, checks and budget"}
    B["Agent · Implement, test and document"]
    R["Reviewer · Check the diff and evidence"]
    U{"Human · Authorize push and PR creation"}
    C("CI · Record result for source and target commits")
    I["Human · Inspect the diff and evidence"]
    A["Agents · Check coverage and prepare the reading pack"]
    G["Coordinator · Report gaps and required corrections"]
    V{"Requester · Accept coverage assessment?"}
    T("If required, verify receipt and check promotion eligibility")
    F{"Human · Finalize review"}
    M{"Human · Authorize merge"}
    J["Coordinator · Verify integration before closure"]
    D["Agent · Prepare deployment if enabled"]
    Y{"Human · Approve revision and environment"}
    Z("Run project rollout and verify service checks")

    H --> P --> S -->|Agreed| B --> R
    R -->|Focused fix| B
    R -->|Ready| U -->|Authorized| C
    C -->|Any terminal result| I
    C -->|In parallel| A
    I -->|Feedback or pending| G
    A --> G
    G -->|Authorized correction| B
    G -->|Present report| V
    V -->|Redirect| P
    V -->|Accepted and required checks pass| T
    T -->|Satisfied| F -->|Finalized| M
    M -->|Approved merge| J -->|Verified| D
    D -->|Plan ready| Y -->|Approved| Z

    X1[/"Project rules and local skills"/] -.-> P
    X2[/"Build and test scripts"/] -.-> B
    X3[/"Deployment runbook"/] -.-> D

    classDef agent fill:#e0edff,stroke:#265492,color:#102f54
    classDef human fill:#fff0c7,stroke:#986300,color:#503100
    classDef tool fill:#def5e9,stroke:#247256,color:#124531
    classDef hook fill:#f1eaff,stroke:#7246ae,color:#412568
    class P,B,R,A,G,J,D agent
    class H,S,U,I,V,F,M,Y human
    class C,T,Z tool
    class X1,X2,X3 hook
```

### What happens when the path changes

1. **Before coding**, the coordinator checks the worktree and dependency
   evidence with [preflight](preflight.md). The [mandate](mandate.md)
   compares the planned outcome with actual changes. A scope increase,
   exhausted budget or missing permission pauses the affected step.
   The planner allows one focused correction within the agreed limits.
2. **During implementation**, the builder ties each requirement to a check
   and its observed result. The reviewer checks failure cases and missing
   evidence. A passing local review still requires permission to publish.
3. **After CI**, even a failed or cancelled run triggers an invitation to
   inspect the PR alongside authorized analysis. The coordinator can report
   while human feedback is pending. Failed CI or missing mandatory evidence
   means **NO GO**. If the source or target changes, refresh the comparison,
   CI, receipts and revision-specific approvals. A new CI attempt supersedes
   the previous attempt's pending decision.
4. **Before merge**, the requester decides whether the assessment covers the
   agreed story. A required independent attestation must come from an
   authorized reviewer through a separate trusted channel. The coordinator
   verifies it and checks promotion eligibility without changing anything.
   Failure at either step blocks finalization. Neither a comment nor a
   dashboard entry supplies that receipt.
5. **After integration**, verify the delivered change on the default branch.
   A story can include closure in the same PR where policy allows. Closure
   takes effect only after verification. Release publication needs its own
   authorization and follows the project's release process.

The [local dashboard](dashboard.md) tracks these steps across worktrees.
Use `iaflow dashboard status` to distinguish a pending decision from an
external wait, such as a CI job still running. Recording an event grants
no permissions.

## Connect your project

Start with [setup](../README.md#set-up-a-project) or
[adoption](../README.md#adopt-an-existing-workflow). Keep project rules in
`AGENTS.md` and `CONTRIBUTING.md`. Use `iaflow configure --dry-run` to preview
the optional manifest and `iaflow configure` to create it once.

| To change | Edit | How the coordinator uses it |
| --- | --- | --- |
| Required checks and human decisions | Project instructions and conventions | Reads them before assigning work |
| Build, test or review procedure | `skills` in `.iaflow/project.yaml` | Resolves the capability to a local skill |
| Commands and expected evidence | `.agents/skills/<name>/SKILL.md` | Follows the procedure within the authorized scope |
| Delegated responsibilities | `.codex/agents/*.toml` | Selects a profile when delegation is allowed |
| CI jobs | Your CI configuration | Checks the provider's result for the exact revision |
| Environments and service probes | Deployment settings and trusted runbook | Checks readiness and artifact identity when configured |

### Example — run a Go project's tests

Suppose your team wants every date filter change to cover empty ranges
and reversed dates. Put those cases in the story and implement the tests
in the project. Add this binding under the existing `skills` mapping in
`.iaflow/project.yaml`, keeping the other entries.

```yaml
skills:
  test: project-test
```

Create `.agents/skills/project-test/SKILL.md` with matching front matter.

```markdown
---
name: project-test
description: Run the Go test suite and report failures.
---
Run go test ./... from the repository root.
Report the revision, exit status and any failing package or skipped test.
Stop on failure and return the evidence to the coordinator.
```

Check the binding from the repository root.

```sh
iaflow doctor
iaflow capabilities
iaflow plan test --json
```

Expect the plan to identify `project-test`. If the file is missing or its
name differs, fix the binding before continuing. Planning runs no tests.
Ask the assistant to implement the agreed story using the local test skill.
Check its report for the two cases and the suite result. An adapter consuming
the JSON must stop on a nonzero exit.

### Choose what happens after integration

Deployment starts disabled in a generated manifest. With `manual`, wait
for a separate request. With `after-merge`, prepare the deployment plan
after verified integration. Both require explicit authorization for the
exact revision and named environment. Without a manifest, follow an existing trusted runbook
or report the missing procedure. Rollback needs a separate mandate.

If you enable read-only reconciliation, run the selected checks at every
configured event, even with manual deployment. Choose terminal CI (including
failure or cancellation), verified integration or both. Use `ensure-running`
for availability and readiness. With `ensure-current`, compare the running
artifact with the remote default branch tip, even when testing a PR.
Report service health, CI, integration and rollout separately. A failed
probe never authorizes a restart. See the [manifest example](../README.md#project-capabilities)
and [deployment procedure](../.agents/skills/iaflow-deploy/SKILL.md).
