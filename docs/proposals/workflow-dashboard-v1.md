# Local workflow dashboard v1

Status: local implementation in progress against IAFlow 0.5.2. See the [adapter contract](../dashboard.md) and [checks](../dashboard-requirements.md).

- NFR: NFR-DASH-001 NFR-DASH-002 NFR-DASH-003

## User outcome

When I start one or more stories, show me what is running, what changed, and which decision needs my attention. When I reply in the coordinating conversation, reflect that choice immediately, even if the next session has yet to start.

A pilot with four parallel worktrees exposed a gap. A completed cycle still appeared to need a decision after the next cycle had started. Reading agent prose also confused a question quoted in a report with a live request. The pilot used local extensions alongside the seven managed components. The shared solution must work without any particular project layout, agent client or CI provider.

## Default experience

Generate one local dashboard per repository at workflow start. Print its location and open it once on interactive desktops when configured. Headless runs print the location and support a JSON summary. Do not start a development session when someone opens a dashboard.

Show decisions first, then one card per story. Each card identifies the worktree, branch, base revision, cycle, current phase, role, elapsed time, latest update and completed versus planned tasks. Keep the last validation verdict separate from the current activity. Link the story, plan, evidence, known limitations and report when available. Show missing evidence explicitly. Avoid estimated percentages.

| Story | Current activity | Previous verdict | Human action |
| --- | --- | --- | --- |
| A | Reviewing cycle 2 | No go on cycle 1 | None |
| B | Waiting for a decision | Pass with reservations | Choose follow-up tests or delivery preparation |
| C | Decision recorded, waiting for launch | No go on cycle 1 | None |
| D | Session stopped unexpectedly | Unknown | Inspect the last checkpoint |

A decision card shows the question, options, recommendation, affected revision and evidence. Users may copy a suggested reply. The coordinator records the actual answer from the conversation. The dashboard is read-only. No action on the page authorizes publication, merge, deployment, rollback or deletion.

## Event and recovery contract

The coordinator writes structured events through the CLI. Bundled skills and project-specific adapters share the same interface. Keep project files such as plans, reports and task records as primary evidence. Never infer consent or a passing verdict from free text, a PID, or successful process exit.

```json
{
  "version": 1,
  "eventId": "event-27",
  "runId": "run-4",
  "story": "B",
  "cycle": "001",
  "sequence": 27,
  "timestamp": "2026-01-15T12:05:00Z",
  "type": "decision.recorded",
  "decisionId": "review-1",
  "revision": "abc1234",
  "causationId": "event-26",
  "option": "follow-up-tests",
  "nextCycle": "002"
}
```

- Store per-run JSONL history and rebuildable snapshots in private local state shared by linked worktrees, outside tracked files. Serialize concurrent writes. Deduplicate event IDs and reject stale decisions for another cycle or revision.
- Record phase changes, task outcomes, validation verdicts, decision requests and responses, cycle starts, stops and failures. A response closes only its matching request. Show a pending launch until a separate start event arrives. Preserve prior reports and display launch failures.
- Update the view on events, with a five-second display refresh and a five-minute health check by default. After 15 minutes without activity, flag the session for review. Inactivity alone is not failure.
- Notify locally once per new request, unexpected stop, failure, inactivity warning or available report. Reopening the dashboard must not repeat acknowledged alerts. If desktop notifications are unavailable, retain the alert in the dashboard and CLI.
- Rebuild after a restart without rerunning tasks. Surface incomplete records and stale state. Escape rendered content, restrict artifact links to approved roots, and exclude secrets, raw transcripts and personal paths from shared output.

## Proposed CLI and configuration

| Command | Behavior |
| --- | --- |
| `iaflow dashboard` | Open or locate the current dashboard |
| `iaflow dashboard status [--json]` | Return the same snapshot used by the view |
| `iaflow dashboard watch` | Start or join the repository monitor |
| `iaflow dashboard rebuild` | Reconcile events and available evidence |
| `iaflow dashboard stop` | Stop monitoring only |

Implement the renderer in Go with embedded assets, no external database, network dependency or mandatory background service. Prefer static HTML for v1. Respect the project's language and accessibility settings.

```yaml
dashboard:
  enabled: true
  autoStart: true
  autoOpen: true
  refreshSeconds: 5
  healthCheckSeconds: 300
  inactivityMinutes: 15
```

These settings are proposed. Extend the strict manifest decoder and test old manifests before emitting this optional section. Existing projects should be able to adopt the workflow without replacing customized skills. Allow opt-out and keep read-only planning free of side effects.

## Incremental delivery and acceptance

| Slice | Depends on | Acceptance check |
| --- | --- | --- |
| D01 · Local event history | None | Replay concurrent events from four worktrees, including duplicates and an interrupted write, without crossing story boundaries. |
| D02 · Accessible dashboard | D01 | Compare HTML and JSON for one and four stories. Verify keyboard navigation, narrow layouts, missing reports and escaped content. |
| D03 · Monitoring | D01 | Simulate idle, resumed and failed processes with a controlled clock. Stopping the monitor leaves all agents running. |
| D04 · Decisions and cycles | D01 | Record a reply before launch, fail a launch, then restart successfully. Reject an obsolete reply and preserve the original verdict. |
| D05 · Default workflow integration | D02, D03, D04 | Exercise bundled and extended workflows on new and existing projects, desktop and headless. Verify opt-out, restart and independent approval gates. |

Pilot with parallel stories before expanding scope. Collect examples of confusing states, missed decisions and unnecessary alerts. Defer remote access, multi-user roles, direct agent control, Git actions, cost analytics and IDE integrations until real usage demonstrates a need.

## Next priority after D08

[Mission closure and progress reconciliation](mission-closure.md) is the
next dashboard increment. Schedule D09 first for checked completion and
legacy replay, then D10 for task inventories and D11 for reconciliation.
Prepare consumer tests in parallel with D09.
