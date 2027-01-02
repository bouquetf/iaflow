# Mission closure and progress reconciliation

Planned on 2027-01-02. Use the dashboard run `mission-closure`.
The next available core workflow slot goes to D09. Deliver each story
with its regression tests, adapter guidance and documentation. Release
0.11.0 is a proposed target, subject to normal release review. No release
or production migration is scheduled by this plan.

| Order | Owner | Story | Start condition |
| --- | --- | --- | --- |
| P0, first | CLI maintainer | [D09](#d09) · Check mission outcomes at closure | Existing dashboard event journal. Start now. |
| P1, second | Workflow maintainer | [D10](#d10) · Derive progress from scoped tasks | D09 integrated |
| P1, third | Dashboard maintainer | [D11](#d11) · Explain and reconcile tracking gaps | D10 integrated |

Start adapter fixtures and historical examples alongside D09. Serialize
changes to the event reducer, journal, CLI and bundled workflow. Rebase
on current main and review pending dashboard display changes before editing.
Keep the contract independent of any project layout, CI vendor or language.
A consumer can adopt D09 before D11. Publish capability detection and
compatibility instructions for each slice.

## D09

As a coordinator, I want the CLI to check the final outcome in one write
so that ending a session cannot silently mark unfinished work as complete.

- Declare the mission type, scope and expected result at launch. Cover
  analysis, planning, implementation, validation, review, delivery,
  deployment, maintenance and coordination. Separate session end, mission
  outcome, story closure and verified delivery.
- Provide a checked completion operation (proposed `iaflow dashboard complete`).
  Apply the same checks to raw records and both sides of an atomic
  `dashboard followup` under the new contract. Bind the
  source run, story, cycle, revision, event ID and expected last event.
  Validate and append under the journal lock. Accept a matching retry once,
  reject conflicting duplicates or stale writers without partial effects.
- Require a mission result on every new closure under this contract.
  Keep the existing `outcome` field for the intended business benefit.
  Support completed, partial, suspended, transferred, cancelled, failed and
  superseded. Require a consistent final balance or an explicit task-free
  result with evidence. For open work require remaining scope, owner and
  resumption condition. Check exact destinations for transfers and
  replacements. Explain refusals and how to resume.
- Replay 0.10.0 journals without changing their bytes. Preserve field
  presence in new records. The legacy writer omitted zero counts, so a
  closure without either count cannot distinguish an explicit 0/0 from
  missing data. Retain prior observations and flag ambiguous or conflicting
  balances for review. Never infer task-free completion from missing fields.
  Honor unambiguous final counts and keep partial closures readable.
  Negotiate writer compatibility before rollout and document fallback
  for older readers.
- Update the bundled coordinator instructions, examples and CLI help.
  These operations confer no decision, receipt or delivery authority.

Acceptance tests cover a local 0/1 to 1/1 closure, three legacy explicit
balances, a legacy planned-only record, indistinguishable omitted and 0/0
legacy closures, an explicit new 0/0, a follow-up that fails atomically,
an unjustified completion, a justified 1/2 wait,
a missing destination, a pending decision and a concurrent revision change.
Compare replay, JSON and the report. Require zero false completions and
one effect per accepted request.

- NFR: NFR-DASH-001 NFR-DASH-003

## D10

As a mission owner, I want progress to follow identified tasks so that
changing a candidate or planning a follow-up preserves the right work.

- Give tasks stable IDs and distinguish pending, running, done, blocked,
  deferred, transferred and cancelled. Preserve the existing `decision`
  state and human waits. Derive counts from the full journal inventory
  when available. Keep private plan metadata display-only. Report dispositions
  separately. Reject duplicate IDs, unexplained removal, inconsistent
  totals and circular transfers. Keep counted-only legacy records readable.
- Compare scope on correction, rebase, replacement PR and new attempt.
  Reopen affected tasks, retain justified unaffected progress and require
  an explicit disposition for removed work. Track documentary closure as
  its own mission. Never carry CI success or approvals to a new candidate.
- Test an unchanged scope, a correction after a rebase, a replacement PR,
  a new CI attempt and a planning-only integration. Replay the same history
  twice and compare task IDs, totals and visible waits. Verify that three
  done, one deferred and one blocked never display as five done.

- NFR: NFR-DASH-001 NFR-DASH-003

## D11

As an operator, I want an explanation and a safe preview of each proposed
correction so that past tracking gaps do not obscure current decisions.

- Provide a read-only reconciliation operation (proposed `iaflow dashboard
  reconcile`). Diagnose on start, resume, candidate change, terminal CI,
  integration, before closure and before handoff. Distinguish deterministic
  fixes, agent investigation and actual human choices. Give each unresolved
  case an owner, evidence and next step. Do not start jobs from diagnostics.
- Require separate authority to apply a preview. Append traceable corrections
  against unchanged checkpoints only. Support compensation, retries and
  interruption without rewriting history. Never use free text or a merge
  alone to infer task completion. Keep closed stories archived.
- Show mission outcome, integration, remaining scope and dependency separately
  in HTML, JSON and reports. Count closures, justified partial outcomes,
  unresolved gaps and recurrence for a stated period and denominator.
  Preserve the action filters and links between sessions.
- Test a completed planning PR with implementation pending, a verified merge
  with stale counts, a transfer, an unresolved decision and a stale preview.
  Compare journal hashes after preview, replay a correction twice and verify
  one effect. Check parity, keyboard access and layout at 360 and 1280 CSS
  pixels. Changing a filter must never hide an outstanding decision globally.

- NFR: NFR-DASH-001 NFR-DASH-002 NFR-DASH-003

## Verification and release

Apply the [dashboard checks](../dashboard-requirements.md) with isolated
synthetic journals, including four concurrent worktrees. Run focused tests,
the Go suite and browser regressions for affected journeys. Review the
actual diff and update the [adapter contract](../dashboard.md) and
[workflow guide](../workflow.md) with each implementation. Keep evidence
private. Test fallback before enabling new writes. If compatibility fails,
stop new writes and retain a compatible reader with the original journal.
