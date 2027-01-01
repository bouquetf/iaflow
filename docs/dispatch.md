# Event-driven observation

Run `iaflow dispatch EVENTS STATE PLAN ABSOLUTE_WORKER [ARG...]` separately from
the dashboard. Use an operator-controlled plan and adapter. The dashboard does
not execute commands. Keep the journal read-only, state private and persistent,
and the executable outside candidate control. The worker inherits the dispatch
process environment. Run in an isolated container without credentials, network,
Docker socket, or permission to write the journal. Never treat a journal event,
worker result or review as permission to publish, integrate, deploy or attest.

## Plan

```json
{
  "Parallel": 2,
  "TimeoutSeconds": 60,
  "Rules": [{
    "ID": "inspect",
    "Run": "demo",
    "Story": "A",
    "Cycle": "001",
    "Revision": "abc1234",
    "After": "question-event",
    "Trigger": "decision.recorded",
    "Decision": "choice",
    "Option": "test"
  }]
}
```

EVENTS is the dashboard directory containing run journals. STATE must be
a separate directory for this project. PLAN is a trusted JSON file read between batches. Replace it atomically.
Use stable unique rule IDs. Pin every rule to a run, story, cycle and revision.
After is a required event ID in that story, excluded from matching. It is
a catch-up boundary, so inspect it before enabling a plan. Provide an
updated plan when the approved scope changes. Keep the state directory.

- `ready` consumes a pinned backlog entry even without a new signal. Only for
  this trigger, After is inclusive and must belong to the same cycle and
  revision. A stopped, waiting or completed story cannot start ready work.
  New jobs are checked immediately after each batch, without another event.
  A completed checkpoint is not a request to repeat the work. Use a fresh
  checkpoint only for a newly authorized scope.
- `decision.recorded` requires the exact Decision ID and Option.
- `ci.terminal` requires Base and the current terminal CI event, including failures.
- `integration.merged` requires Base, merged integration and a merge commit.
- `phase.changed` requires the current Phase.
- `task.updated`, `report.available` and `session.completed` select their own events.
- `reconcile` observes the latest event, including waiting and interrupted
  sessions. Use it for read-only routing only. CI and report inspection can
  proceed alongside a pending human decision. Other work waits for the answer.
- Optional Requires names an earlier rule whose current job must have succeeded.

The dispatcher replays committed records every two seconds between batches.
Concurrent work is limited to one job per run/story and 1–8 jobs in total.
Workers finish or time out before the next batch. Each rule coalesces events to
its latest matching signal. Use the journal for a complete audit. A chat answer,
Jenkins result or GitHub change must first be recorded in the dashboard.
No external API is polled by this command.

## Adapter and recovery

The worker receives one JSON object on stdin with Rule, Run, Story, Cycle,
Revision, Event, Trigger and Key. It receives no command from the journal.
Use a fixed allowlist of tasks, look up evidence by scope, and recheck current
state before responding. Store results outside stdout. Exit zero on completion.
The worker timeout is 1–3600 seconds. Use a single process or a supervised
container for jobs with children.

Inspect STATE/dispatch.json for records, waiting reasons and Activity.
Working batches list Active rule IDs. After a batch the state becomes
rechecking, then working or a reconciled state. Every run named by a rule
is monitored. An unfinished story, even without its own matching rule, creates
an entry in Actions and STATE/actions.html. The state is decision when a human
question is pending, otherwise action_required for coordinator follow-up.
Continue eligible work in other stories. Waiting is reserved for pending rules
without open stories. Idle requires both lists to be empty. This does not
establish delivery outside the monitored runs.

At exhaustion, schedule eligible work in the trusted plan. If none is eligible,
surface the root prerequisite and ask only for a missing decision in the
dashboard. Verify the question is visible. Never turn an unanswered alert into
permission or run a completed job just to show activity. The exclusive
state lock serializes dispatchers. A job key includes the rule ID, scope and
event ID. A start is saved before launching. Repeated polls and restarts do
not repeat a completed or failed key. A remaining started record after a crash
requires manual reconciliation. Verify any effects before explicitly approving
a replacement rule with a fresh ID. Do not remove the ledger to retry.
Stop the dispatcher to disable execution. The ordinary dashboard remains usable.
No remote agent or model connection is provisioned by this command.

## Live backlog

Set `"Backlog": true` in the operator plan. Place an array in a sibling
`backlog.json` in the same trusted directory. Publish it by atomic replacement.
The dispatcher reads it on each scan, including when the journal is unchanged.
For example, for an already monitored scope:

```json
[{"ID":"inspect-input","Run":"example","Story":"029","Revision":"head","Cycle":"001","After":"checkpoint","DuringDependency":true},
 {"ID":"compare","Run":"example","Story":"029","Revision":"head","Cycle":"001","After":"checkpoint","Requires":"inspect-input","DuringDependency":true}]
```

These are ready rules. Keep IDs unique and prerequisites earlier in the plan
or array. Keep completed prerequisites in the array. Only register known worker
operations. Review the dependency exception individually for each task. It
permits independent work during an explicit dependency wait on a running story.
It does not bypass a pending human decision or an external wait. Missing or
invalid input sets `BacklogError` and leaves the base plan active. Correct the
input in place, preserving the ledger. An action reminder alone starts no work.

## Independent CI observation

A trusted plan may use `Trigger` set to `ci.observation`. Pin `CIEvent` to the
terminal delivery event, plus `PullRequest`, `Base`, `Revision`, `Cycle`, `Run`,
`Story` and an earlier `After` checkpoint. Only a current SUCCESS with matching
local and remote tips on an unmerged story running or waiting for human review starts the read-only adapter.
A pending human question stays open. Use a separate Compose project with
no network, no Docker socket, an immutable reader, read-only evidence and a
private state directory. Recheck live references outside the adapter. A done
record means the observation ran. Its report may still be incomplete.
Never treat it as an attestation, waiver, activation or merge decision.

## Chain trusted checks

An optional ordered `Continue` list extends a ready rule in the loaded plan
or backlog. For example, `{"ID":"check-result","Requires":"first","Input":"result.json"}`
inherits the parent's run, story, cycle, revision and checkpoint. The parent
must precede its child and finish successfully. Without Input, the child only
needs that prerequisite and an eligible session. A pending question or wait
on the story prevents new ready work. Other independent stories can proceed.

Publish nonempty regular JSON files atomically under `inputs` beside the plan.
Only a simple filename is accepted. Presence triggers the worker, which must
validate content and provenance. Replacing a file does not retry completed
work. Inspect interrupted records before any retry. Keep the plan and inputs
read-only for the worker. A drained queue still requires checking open actions.

## Separate offline validation from delivery waits

Treat implementation, offline validation, certification and delivery as distinct
stages. Prefer simulated clocks and short, bounded integration runs when the
criterion is a timeout boundary. Keep optional long observations off the
delivery path unless an explicit requirement needs elapsed time.

A trusted ready rule or backlog entry may pin both OfflineAt and After to the
same active wait event ID. The wait must be wait.external or wait.dependency on
the exact run, story, cycle and revision. Use the actor Promotion for a delivery
wait to clarify the dashboard action. Only configure this exception for an
allowlisted, read-only worker. A human decision, a cleared or superseded wait,
a stopped session or a changed revision blocks execution. Ordinary continuations
do not inherit the exception. An offline result cannot clear a wait or approve
a receipt, merge or deployment. Reconcile open stages after every result.

## Scope before scheduling

Use a trusted project classifier for each exact base and head. Keep package
qualification separate from reviewing an unchanged archive or story text.
The project must explicitly define eligible documents, verify archive content
and file modes, and reject unknown paths. Default to full qualification.
An advisory result cannot grant approval or change a prior attempt. Preserve
CI and human gates and re-evaluate after a target change. Do not wait on a
delivery receipt to run unrelated local work.
