# Local workflow dashboard

- NFR: NFR-DASH-001 NFR-DASH-002 NFR-DASH-003

From the repository root, record a coordinator event on standard input. The first event creates a private HTML dashboard and prints its path. Open that file in a browser. The page has no workflow controls. Browser notifications require an explicit opt-in and an open page. The CLI and page retain current alerts even when the browser cannot notify.

```sh
echo '{"version":1,"eventId":"e1","runId":"demo","story":"A","cycle":"001","revision":"abc1234","type":"cycle.started","phase":"planning","planned":3,"dependsOn":["B"]}' | iaflow dashboard record
iaflow dashboard status --json
iaflow dashboard watch
```

Use a stable installed binary for automatic monitoring. Run `watch` in a separate terminal for foreground monitoring. A second watcher exits if a live lease exists. `iaflow dashboard stop` releases only the monitor. Records still refresh the page. A stopped monitor shows as offline. After a crash allow two health intervals for lease expiry or use stop and restart. Inactivity means review needed, never automatic failure. Adapters explicitly report abnormal exits. No process inspection is performed.

`iaflow dashboard` and `iaflow dashboard rebuild` regenerate HTML and its adjacent snapshot from local history. `status` and `status --json` replay without writing. Keep the two generated files together. Reload the page after updating IAFlow itself. Linked worktrees share the Git common directory under iaflow/dashboard. Outside Git, exclude .iaflow/dashboard from any sharing. All outputs are local and include event contents. Use short labels and relative evidence references only. Never include secrets, absolute paths or transcripts. References are inert text.

## Story map

The map groups stories by run. Arrows point from prerequisites to dependents.
Each node also lists its prerequisites in text, including those hidden by a
filter. Select a node with a click or Enter to read the outcome, current
activity, task graph, delivery checks, metadata and timeline. Use the up
button to return to the selected node. The decisions and alerts shortcut
skips the map. Reports remain in their story and in CLI output.

To include planned work and enrich older stories, place an optional
`plan.json` next to the generated `index.html` and run `iaflow dashboard rebuild`.
Use a regular JSON file up to 1 MiB. For example, with the demo run above:

```json
[
  {"runId":"demo","story":"B","outcome":"Shoppers can save their basket"},
  {"runId":"demo","story":"A","dependsOn":["B"],"ticket":"SHOP-7",
   "outcome":"Returning shoppers can complete checkout without retyping an address",
   "tasks":[
     {"id":"model","label":"Store the address","status":"running"},
     {"id":"form","label":"Prefill checkout","status":"pending","dependsOn":["model"]}
   ]}
]
```

Each run and story pair must be unique. An invalid plan produces a warning
and leaves recorded work visible. A plan entry alone means not started
(or cancelled with `"cancelled":true`). A reference without a plan entry
or journal has undetermined status. Plan entries never launch sessions,
change decisions or authorize delivery. Remove the file and rebuild to drop
the overlay.

Upgrade readers and writers before using the optional v1 event fields
`outcome`, `ticket`, `tasks` and `commits`. Earlier clients can reject new input
or omit details. Existing journals require no migration. Use the same
field names in the plan or journal. For example, after the demo cycle starts:

```json
{"version":1,"eventId":"tasks-1","runId":"demo","story":"A","cycle":"001","revision":"abc1234","type":"task.updated","completed":1,"planned":2,"message":"Connecting the saved address to checkout","tasks":[{"id":"model","label":"Store the address","status":"done"},{"id":"form","label":"Prefill checkout","status":"running","dependsOn":["model"]}]}
```

- Latest recorded outcome and ticket override plan defaults. Use a short
  business benefit and an inert external ticket ID. There is no tracker sync.
- Supply a full task list with unique IDs, labels, optional dependencies on
  other IDs in the list and statuses `pending`, `running`, `blocked`, `decision`
  or `done`. The latest list in the current cycle replaces the plan default.
  Keep absolute counts in sync. Counts alone cannot identify individual tasks.
- `commits` accepts additional full lowercase Git SHA-1 IDs. The list includes
  recorded full cycle and candidate revisions and observed local heads.
  Include intermediate commits explicitly. Git resolves first lines locally
  without fetching. Missing objects or Git support leave subjects unavailable.
  The latest local commit requires a `localSha` observation. Commit messages
  appear in private snapshots. Keep them free of secrets.
- A pending decision takes precedence over waits. For `wait.dependency`
  put the currently blocking story IDs in the wait event's `dependsOn`.
  Otherwise a single known dependency is shown as the blocker. Include the
  service and resumption condition in `message` for `wait.external`.
- Use a `phase.changed` with `phase` set to `story.cancelled` for an explicit
  cancellation. A stopped session alone stays undetermined.

### Workflow completion

The workflow stays open until **all** stories are complete or cancelled
and the Git checks succeed. Finishing a session, passing local tests or
committing on a topic branch does not finish the workflow. Keep the
integration task open. When a human decision is required, record the
question on the current revision. After integration verify the default
branch, record delivery and recheck all worktrees before reporting completion.

The banner uses the full story set even when a filter hides open stories.
It checks each source independently of the **Local work complete** and
**Continued elsewhere** labels. These sessions appear in history but keep
the workflow open unless their own records establish completion or
cancellation. Finishing the destination alone cannot close its source.
It shows the last observed target, uncommitted file count and branches with
outstanding changes. The CLI exposes the Git observation under `Workspace`
in `dashboard status --json`. A successful scan (`Checked`) can still
report unfinished work.

- Git status covers the index, tracked edits and non-ignored untracked
  files across registered worktrees. No file names or worktree paths are
  included in the observation.
- Local branches and detached worktree tips are compared with the
  remote-tracking default branch. Git patch equivalence accounts for
  rebased commits. Without a matching verified merged PR whose merge
  is still on the target, changed paths must also have identical content
  on the target. Later edits can conservatively keep a rebased topic open.
  The banner also checks for open or draft pull requests targeting the
  default branch in the GitHub cache. A stale monitor, refresh failure,
  missing target, timeout or failed scan keeps the
  workflow open. Never discard changes to clear this warning.
- An absent optional plan or delivery cache is normal. If an existing
  file is unreadable or invalid, the workflow stays open. The banner
  names the affected files and `dashboard status --json` lists them in
  `UnavailableSources`. Repair `plan.json` or regenerate `delivery.json`
  with `iaflow dashboard sync github`. The next successful refresh clears
  the warning and checks the restored stories and pull requests again.
  An open or draft PR must name its target branch. Sync rejects an
  incomplete response before replacing the previous cache. An existing
  cache with a missing or blank target is marked unavailable. When an
  older writer sends such a snapshot directly, the banner identifies
  the affected PR and keeps the workflow open until the target is known.
- These checks are offline. They describe the last local snapshot and
  cannot establish the live server state. Refresh remote refs before
  integration and use `iaflow dashboard rebuild` to refresh immediately
  between monitor checks. A dashboard observation grants no permissions.

### Reading story states

The four counters filter the diagram by agent actions, human decisions,
external waits and dependency waits. Select a counter again to clear it.
Counts are per session and story, including when several questions share
a panel. Agent actions include checks, local readiness for integration,
requested reviews and CI actions. Running work alone needs no intervention.
History includes closed, cancelled, local and transferred sessions. Read the
reason on a node or its card. The session, recorded integration, CI and
deployment remain separate observations. A display label never closes a
story or authorizes a merge.

- Decisions and explicit waits take priority. A running session shows
  work in progress. A completed session with a next cycle, conflicting
  heads, unfinished tasks, a current negative verdict or a CI issue needs
  clarification even when a transfer or integration is confirmed.
- **Completed** requires integration evidence. The view accepts a recorded
  verified integration or a local Git match described below. Legacy stories
  without an integration observation, PR or target may use an exact linked
  PR marked verified in the cached GitHub snapshot.
- **Ready for integration** requires a completed session, all counted tasks
  complete, a positive verdict on that cycle and revision, no recorded CI
  issue and no confirmed merge. Local readiness can include reservations.
  Publication, remote CI and human approval remain separate.
- **Needs checking** groups the following filters. **Session ended** shows
  the final task count when all counted tasks are complete but readiness or
  integration is unconfirmed. **Tracking mismatch** shows the recorded count
  or unfinished IDs. Reconcile the task log before repeating any work.
- **Check revisions**, **NO GO verdict**, **Check CI** and **Check integration**
  identify the first applicable check. A recorded merge alone still requires
  verification on the target branch. **Undetermined** covers missing context
  such as a dependency without history or a session without task counts or
  integration evidence. All these entries remain open.

  Some older journals stored successful Linux and Windows job summaries
  or a main and tag summary as free text. The view skips **Check CI** for
  six exact legacy strings only when Git independently confirms an ancestor
  or identical tree and there is no CI action, last result or freshness
  marker. Other free text still requires inspection. The original text
  stays visible on the card. It cannot establish CI success, integration
  or readiness, and the journal remains unchanged.

- **Integration confirmed** requires the recorded target, PR number (with or
  without a leading hash), full candidate and merge IDs to match a verified
  merged PR in the cached snapshot. The merge must be reachable on the local
  remote-tracking branch. A conflicting task count still requires attention.
- **Continued elsewhere** links to the destination of a dashboard followup
  pair or an explicit plan link. Automatic detection checks the previous
  source event, consecutive sequence numbers, matching timestamps, revision
  and event IDs, and a fresh destination. The link stays on the source card
  when a conflict requires attention. Links never transfer approvals, checks
  or completion.
- **Local work complete** requires an explicit local designation and all
  counted tasks complete, with no recorded remote head, PR, target branch,
  merge, CI result, release, environment or deployment. A comparison SHA
  alone does not establish a delivery target. A missing PR or a free-text
  message is insufficient.

For historical records, add optional tracking metadata to the matching
entries in the private dashboard plan. Bind `after` to the last event ID
of the completed source session. For transfers, identify the exact destination
run, story and cycle start event. Never infer a transfer from a story number.
For example, these are two independent plan entries:

```json
[
  {"runId":"prep","story":"A","tracking":{"after":"prep-end","local":true}},
  {"runId":"old","story":"B","tracking":{"after":"handoff","runId":"new","story":"B","start":"new-start"}}
]
```

Rebuild after editing the plan. A newer source event invalidates the label.
Unresolved or circular links are ignored. The source keeps its own status.
Remove the tracking field to revert. The journal and dispatcher are unchanged.

The offline Git check inspects up to 5,000 commits reachable from the local
`origin/<default branch>` ref using the project setting or cached GitHub
default. It never fetches. The card identifies the observed tip. A missing
ref, ambiguous abbreviation, timeout or shallow history can leave the result
unconfirmed. The session start alone and the cycle base cannot establish
delivery. A changed candidate or recorded merge can match an ancestor.
An older open PR needs a matching merged PR in the cache. For a merge
replaced by linear history the recorded merge and cached PR must agree,
the PR head must be present and both complete Git trees must match.

For manually compared components combined into one commit, a local plan
entry can include `component` with `cycle`, full `source` and `commit` IDs
and an inline `evidence` description of the comparison. This only applies
to a matching run, story, cycle and candidate with unknown integration.
The commits must share a parent. The source must only add files and the
combined commit must retain them. If their contents changed, review each
diff and provide `reviewedChanges` mapping each changed source path to its
Git numstat totals, for example `{"view.html":"41/5"}` for 41 insertions
and 5 deletions. The counts check consistency with that manual comparison.
They cannot establish semantic equivalence. Remove the entry and rebuild
to drop the local attribution without changing historical events.


## Configuration

Existing manifests work unchanged. The coordinator can record events without a manifest. Automatic launch requires explicit configuration. Add this optional top-level section to .iaflow/project.yaml with IAFlow versions that support it.

```yaml
dashboard:
  enabled: true
  autoStart: true
  autoOpen: true
  refreshSeconds: 5
  healthCheckSeconds: 300
  inactivityMinutes: 15
  notifications: true
```

Zero intervals use the defaults shown. Set enabled to false to opt out. Stop an existing watcher before changing settings. Use consistent settings across worktrees. Leave out this section when rolling back to an older strict reader. Opening the page never starts an agent. The first start per run can launch a monitor and open the file on interactive desktops. CI and redirected output suppress opening.

## Checked missions

Run `iaflow dashboard capabilities` on every writer, reader and monitor
sharing the journal. Require `checkedMissionV1` to be true on all of them.
A missing command, disabled dashboard or unsupported client means use
legacy cycles only. Version 0.10.0 cannot enforce this contract. After
opting in keep a compatible reader, stop incompatible writers and retain
the original journal. Never downgrade a checked closure to a legacy retry.

Send each object on stdin. Start a new v1 cycle with `iaflow dashboard
record`. The optional `mission` object opts this cycle into checked closure.
Choose analysis, planning, implementation, validation, review, delivery,
deployment, maintenance or coordination. The business `outcome` remains
separate from the mission's expected result.

```json
{"version":1,"type":"cycle.started","runId":"guide","story":"plan","cycle":"001","revision":"rev1","eventId":"launch","planned":1,"mission":{"type":"planning","scope":"Checkout","expected":"Reviewable plan"}}
```

End with `iaflow dashboard complete` or send the same event to `record`.
Use an evidence reference and the latest event ID for this run and story
from `dashboard status --json` as `result.after`.

```json
{"version":1,"type":"session.completed","runId":"guide","story":"plan","cycle":"001","revision":"rev1","eventId":"finish","evidence":"plan.md","result":{"status":"completed","after":"launch","completed":1,"planned":1}}
```

The final counts belong inside `result`, with both integers present.
Use `taskFree:true` with explicit 0/0 and evidence for work without tasks.
Reconcile changes in scope with `task.updated` first. Checked task updates
require a positive planned total. Completed missions
require all tasks done and waits cleared. Resolve human questions before
closing. For checked missions answer without `nextCycle`, record the
result, then start any authorized successor cycle.
For partial, suspended, failed, transferred or superseded results
provide `remaining`, `owner` and `resume`. Use cancelled to end a cancelled
mission. None of these statuses grants approval or proves integration.

For a transfer or replacement, include `result.destination` with the exact
`runId`, `story`, `cycle`, `revision` and `start` event ID of another checked
mission that is still active at that cycle and revision. If it later moves,
the original destination remains in history. To launch a fresh successor atomically, send the following to
`iaflow dashboard followup` **instead of** the completion example.

```json
{"runId":"guide","story":"plan","cycle":"001","revision":"rev1","eventId":"move","after":"launch","actor":"lead","evidence":"draft.md","message":"Continue checkout planning","nextStory":"plan2","nextCycle":"001","nextMission":{"type":"planning","scope":"Checkout","expected":"Final plan"},"result":{"status":"transferred","after":"launch","completed":0,"planned":1,"remaining":"Finish draft","owner":"lead","resume":"Draft available","destination":{"runId":"guide","story":"plan2","cycle":"001","revision":"rev1","start":"move/followup"}}}
```

Validation and append share the journal lock. Repeating an identical
request has one effect. A conflicting retry or stale checkpoint fails.
Refresh the story before issuing a corrected event. Inspect `Mission`,
`Result` and `BalanceWarning` in JSON or the scoped report. A successful
mission does not close a story or authorize a merge.

Legacy cycles remain readable without rewriting history. Explicit nonzero
final counts update the balance, with conflicting totals or regressions
flagged for review. A planned-only record keeps prior progress and supplies
a plan when none was known. Legacy writers omitted zeros, so an absent
balance cannot establish task-free work. The previous observations remain
visible with a warning.

## Scoped task inventory

Check for both `taskInventoryV1` and `checkedMissionV1` in the capabilities
of every writer, reader and monitor. When unsupported, keep using the
previous protocol. Never downgrade an existing inventory cycle or let an
incompatible client write to its journal. The feature needs no migration.
Counts and display-only task lists on older cycles keep their old meaning.

Opt in with a nonempty `inventory.tasks` on a checked `cycle.started`.
Send each example as a separate `dashboard record` input.

```json
{"version":1,"type":"cycle.started","runId":"guide","story":"build","cycle":"001","revision":"r1","eventId":"begin","mission":{"type":"implementation","scope":"Checkout","expected":"Working checkout"},"inventory":{"tasks":[{"id":"spec","label":"Design","status":"done"},{"id":"code","label":"Build","status":"running","dependsOn":["spec"]}]}}
```

Send a complete snapshot on every `task.updated`. Omit top-level counts
or supply matching integers. Never mix the legacy `tasks` field with an
inventory. The current snapshot is in `Inventory.tasks` in status JSON.
The denominator includes every ID. Only `done` contributes to the numerator.
The checked final result must agree with these counts. The plan is for
display only and never supplies or replaces the inventory.

Use unique, stable IDs and labels per cycle. Dependencies name other IDs
in the snapshot. Use pending, running, done, blocked or decision for active
work. Keep removed tasks visible with a reason and a disposition of
deferred, cancelled or transferred. These are counted separately in
`Dispositions`. For a transfer add `"transfer":{"story":"other","cycle":"002","id":"code"}`
pointing to an existing task in this run. Circular transfers are rejected.
Record human questions with the normal decision protocol. Task state
alone never answers them.

Compare scope on revision changes, replacement PRs, changes of target
and new CI attempts. After a terminal result, a new CI observation with a
fresh event ID starts another attempt. Retry with the original ID to
avoid starting one. Include the full compared inventory on the boundary
event. A retained done task needs unchanged dependencies and a reason.

```json
{"version":1,"type":"revision.changed","runId":"guide","story":"build","cycle":"001","revision":"r2","eventId":"rebase","inventory":{"tasks":[{"id":"spec","label":"Design","status":"done","reason":"Same acceptance criteria"},{"id":"code","label":"Build","status":"pending","dependsOn":["spec"]}]}}
```

Without a comparison, active tasks reopen as pending and dispositions
remain visible. Closed results stay in history. If a new review reopens
the session, compare the inventory on `phase.changed` with `review.started`.
Bind candidate-specific questions to the current target with `base`.
Replacing the candidate invalidates those questions. Progress never
restores approvals or CI. Use distinct missions for implementation,
planning and documentary closure.

## Reconciling journal gaps

Run `iaflow dashboard reconcile` from the project root. This read-only
preview replays recorded events and corrections without starting jobs,
consulting private plans, syncing GitHub or rebuilding the dashboard.
It returns JSON with `Stories`, `Warnings` and `Reconciliation`. Each open
gap has a code, class, owner, evidence reference and next step. Investigate
missing evidence and unresolved reviews. Keep human decisions on the
original question. A deterministic discrepancy still needs authorization.

For a dependency, `Evidence` points to the active wait that names it or
to the cycle start that declared it. For a legacy balance under investigation,
it points to the latest closure, progress update or initial count. A proposed
balance cites its task list. Unrelated activity advances the proposal's
`after` checkpoint without replacing the evidence.

The period runs from the first to the last recorded story timestamp.
`Stories` counts distinct run and story pairs. `Closures` counts all
`session.completed` events, including planning missions. `Partial` counts
checked partial results among those closures. `Gaps` counts current
unresolved cases across those stories. `Recurrences` counts each legacy
closure with absent, incomplete or conflicting counts after the first
such closure for the same pair. Replaying or compensating a correction
leaves these historical counts intact. Report filters scope the details
while the totals cover the whole journal.

Inspect `Reconciliation.Proposals` alongside the source history.

- A `balance` can display a complete legacy list when the closing counts
  are absent and the retained count is short. The latest applicable list
  must account for every planned task as done. A later list, candidate
  change or reopened review can invalidate that evidence. A merge or a
  message alone cannot establish progress.
- A `link` identifies a missing prerequisite by its unique matching
  story in another run with a completed session and verified integration.
  Confirm its identity with the owner. The link leaves the wait in place.
- A proposal containing `undo` compensates an active correction. Obtain
  fresh authority for that exact proposal.

Before any writes, verify `reconciliationV1` with `iaflow dashboard
capabilities` on every client sharing the journal, including monitors.
Older readers ignore corrections. With mixed clients keep the original
workflow and limit reconciliation to previews with a compatible reader.

Once separately authorized, copy one complete proposal into `correction`
and submit one JSON object on stdin to `iaflow dashboard reconcile --apply`.
This example uses synthetic identifiers.

```json
{"eventId":"fix-1","actor":"operator","authority":"approval-42","correction":{"kind":"balance","runId":"guide","story":"build","cycle":"001","revision":"r1","after":"end","source":"list","completed":2,"planned":2}}
```

The operator verifies permission outside IAFlow. The authority field
records a reference only. Keep the three outer strings nonempty and at
most 256 bytes each. The request limit is 64 KiB. IAFlow reserves room
for compensation. Under the dashboard lock, it checks the current story
checkpoint, the previous correction and any provider checkpoint. On a
stale request, preview again and seek a new decision. Retry a lost
acknowledgement with the identical request and ID. A conflicting ID fails.

Corrections append to private `corrections.jsonl` beside the run logs.
They change the displayed counts or links only while the evidence still
matches. They never rewrite source events, reopen archives, answer a
question or certify delivery. Keep both journals together. If interrupted,
check warnings and preserve damaged files for recovery. A broken correction
log blocks preview, reports and further corrections. Status and HTML show
the original observations and decisions with a warning.

## Adapter contract

Send one JSON object per command (up to 64 KiB). All events require version 1, eventId, runId, story, cycle, revision and type. Omit sequence and timestamp for local assignment. Sequence starts at 1 per run. Retry the identical object with its original ID. A conflicting duplicate, obsolete revision or sequence gap fails before commit. If rendering fails after commit, rebuild or retry. A partial trailing line is reported and saved separately on the next write. Complete invalid lines stop replay. Logs and snapshots grow with history.

| Type | Payload and effect |
| --- | --- |
| cycle.started | New cycle with optional branch, base, worktree label, phase, actor, dependsOn, completed and planned |
| phase.changed / task.updated | phase or absolute completed and planned counts |
| revision.changed | New revision invalidates pending requests and current evidence |
| validation.recorded | verdict (GO, NO GO, PASS WITH RESERVATIONS) and optional evidence |
| decision.requested | decisionId, question, options, optional recommendation, evidence and decisionGroup |
| decision.recorded | Same decisionId, causationId equal to request eventId, selected option and optional nextCycle |
| launch.failed | Keep pending nextCycle and record message until cycle.started confirms launch |
| session.stopped / session.failed / session.resumed / session.completed | Explicit lifecycle transitions |
| delivery.updated | Independent pullRequest, ci, targetBranch, integration, mergeCommit, release, environment and deployment observations |
| report.available | Relative evidence reference |

Copying an option is only a convenience. Record the human reply in the conversation before emitting a response. These observations grant no approval. Keep separate publication, integration and deployment gates. Custom adapters can use the same commands without migrating any skills.

### Waiting and shared coordination

Use a phase to report a prerequisite that needs no human choice. Supply the
owner in actor and the specific resumption signal in message. Record a
dependency as wait.dependency and a missing external observation or service
as wait.external. Keep the underlying finding in one place. For example,
after the start event above, send the following event once.

```json
{"version":1,"eventId":"blocked","runId":"demo","story":"A","cycle":"001","revision":"abc1234","type":"phase.changed","phase":"wait.dependency","actor":"integration team","message":"Resume when B is integrated","evidence":"checks/dependency.md"}
```

The snapshot retains Wait through other task updates and inactivity.
A new phase or cycle clears it. Completing a session leaves prerequisites
visible. To set or clear a wait on a completed session, use delivery.updated
with phase wait.external, wait.dependency or wait.cleared. Repeat an unchanged
delivery observation for v1 readers, for example integration set to unknown
only if it is already unknown. Never repeat ci or invent a delivery state.
This leaves the session completed. An explicit interruption remains visible. A pending human question has its own Decision and must be
answered separately. Completing a session says nothing about story closure.

Use an optional nonblank decisionGroup on decision.requested or an atomic
review.attestation report for a shared coordination issue. For instance,
set it to "reviewer-channel" across related requests. Use a fresh identifier
for a new issue. Only pending requests in the same run with matching group,
phase, question and ordered options share one heading and browser alert.
Each retains its own context, copy buttons and answer. Replies still require
the exact story, cycle, revision, request ID and decision ID. Never group
a final approval. Grouped review.finalize events are rejected. Existing v1
logs need no migration. Omit the field for older strict command readers.

### Candidate and CI history

Record CI on the exact revision it tested, with the full target SHA in
base. On a new local commit, send revision.changed even if the remote PR
has not moved. Never attribute a delayed build to a different revision.
Use delivery.updated with targetBranch and base to signal a change of target SHA. The
GitHub panel shows the remote head from the last explicit sync separately.

The story card and `dashboard status` distinguish the candidate (`revision`),
local commit (`localSha`), published head (`remoteSha`) and last tested
commit (`LastCI.revision`). To observe either head, send a v1
`delivery.updated` with the **existing** revision, even after
`session.completed`. For example, after a local change on a completed run:

```json
{"version":1,"runId":"demo","story":"A","cycle":"001","eventId":"heads-2","type":"delivery.updated","revision":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","localSha":"cccccccccccccccccccccccccccccccccccccccc","remoteSha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
```

Use a full 40-character lowercase Git SHA or `unknown` to withdraw an
observation. Omission retains a previous observation for that candidate.
A new cycle or candidate clears both heads. A different PR clears the
previous PR head. Do not repeat `ci` when only reporting the tips.
A divergent or explicitly unknown head invalidates active CI. Restoring
the heads requires fresh CI to show success again. Follow `CIAction` in
the snapshot or the instructions in the card. These observations do not
reopen the session or modify Git. Upgrade all readers and writers before
sending the new fields. Older clients may reject the event or ignore the
mismatch. Existing v1 journals replay without migration. Absent heads
remain unknown and do not by themselves invalidate a legacy build.

LastCI preserves the latest terminal event. CIFreshness is current for
full recorded source and target SHAs until the cycle, candidate, PR,
target or attempt changes. A change marks it stale and clears active CI
or replaces it with the new attempt. Incomplete tested SHA evidence is unverified.
In both cases active terminal CI shows as unknown while the last attempt
remains visible with its tested base, time and evidence.
This compares recorded observations only. Check both live tips before any
decision. VerdictAt dates the last validation, including a previous NO GO.

## Generate a local Markdown report

```sh
iaflow dashboard report --run demo --story A
```

The command reads the existing journal and writes Markdown to stdout.
Both filters are optional and match exact identifiers. Omit both to include
every run and story. A malformed filter or no match fails without a report.
Use both filters and inspect evidence references and messages before sharing.
There is no automatic redaction, network access or publication.

Each story summary includes the current session, progress and pending work.
Task receipts reflect individual `task.updated` observations, including
absolute counts, actor, message and evidence if supplied. Include a task
identifier in the message when individual work must be identifiable.
These entries do not certify task completion or independent review.
The validation summary retains each recorded verdict with its cycle and
revision. The pull request draft includes only task messages and validation
from the current cycle and candidate, plus delivery observations and the
last CI attempt with freshness. Both the summary and the draft distinguish
review status, verdict, evidence, pending questions and the next cycle.
A reply dismisses the prompt without overriding a recorded review block.
New review finalizations require a build with verified source and target
SHAs. Historical reports remain readable and missing receipts can still
be reported with a NO GO verdict. Missing evidence stays explicit. A draft
does not authorize publication, merge or deployment.

## Delivery lifecycle (D08)

Run `iaflow dashboard sync github` in a public GitHub repository with an HTTPS or SSH origin. This explicit command makes anonymous read-only API requests and stores the last successful snapshot in delivery.json next to the dashboard. No token, push, merge, release or deployment is required. A failed request returns an error and leaves the previous snapshot available. Check the GitHub timestamp before relying on it. The local heartbeat does not refresh GitHub.

The panel covers up to 20 recently updated PRs, 20 releases and 100 tags. A PR can be merged into a topic branch. Integration is verified only when local Git history proves the merge commit is an ancestor of the observed default branch tip. A release label on a PR identifies the earliest stable publication in the sample with verified ancestry after the merge. Missing history, a shallow clone or a missing tag may leave either result unconfirmed. Tags alone never imply publication. PR links on stories require a matching source branch and head SHA (full or locally unambiguous prefix of at least seven characters).

For offline, private or other providers, append delivery.updated events even after session.completed. Include the same run, story, cycle and revision. Use a stable PR reference and send related observations together when changing a PR, target, merge, release or environment. Changed targets clear dependent observations to avoid reporting stale success.

```json
{"version":1,"eventId":"e2","runId":"demo","story":"A","cycle":"001","revision":"abc1234","type":"delivery.updated","pullRequest":"#42","targetBranch":"main","ci":"passed","integration":"merged","mergeCommit":"def5678","release":"v1.2.0 published","environment":"staging","deployment":"pending"}
```

## Parallel review after CI

On each terminal CI result for a pull request, record delivery.updated with
the PR, target branch, CI result, evidence reference and a short summary
including the build and target SHA. Set revision to the tested commit and
base to the target SHA. Use one stable eventId per attempt.
Do not repeat the CI field on unrelated updates. A new attempt, revision
or target needs fresh evidence. Never reuse approval.

In the same turn, invite the user to inspect the diff and evidence and
start authorized automated analysis without waiting for a reply. Include
the missing checks and known risks. Use an independent reviewer when
required and authorized. If unavailable, report the reason and the safe
next options. Do not stop a session just because CI finished.

Use the CI eventId as causationId for both events below:
- After actual launch, record phase.changed with phase review.started.
- Record report.available with evidence, verdict and a message summarizing
  findings, limits, human observations (or pending), and a recommended next step.
  Use GO, NO GO or PASS WITH RESERVATIONS. Missing mandatory evidence blocks GO.

Present the report as soon as available. Route authorized bounded corrections
back to the builder and repeat the affected review. At a human decision
boundary, ask decision.requested in the same turn for the next eligible action,
with causationId set to the report eventId, evidence, explicit options and
a recommendation. For independent attestation use the atomic handoff below
instead of sending a second request. A new CI attempt invalidates a linked pending decision.
Human comments are
not approval. Only record an actual reply to the matching question.
If interrupted, reconcile dashboard status --json and existing jobs before
resuming. Handle requested reviews, recover running reviews and present
reported results without duplicate work. Use session.resumed for a stopped
session. Never infer approval from a report, a notification or silence.

## Human handoff for independent attestation

When successful PR CI still lacks a mandatory independent receipt, finish the
authorized checks and invite human inspection in parallel. Do not leave an
idle report or repeat the same experiment. Present the evidence, exact PR,
build, source and target revisions, limitations and the missing authority.
For a shared blocker, ask once on the priority PR and link the other cases.
When separate requests are required, use the same explicit decisionGroup on
related review.attestation reports if supported. Keep each answer, receipt
and verification tied to its own attempt and revisions. Never group final
approvals or copy a reply across stories. Omit decisionGroup on older clients.
Recheck every target after each integration.

Use a v1 report.available with phase review.attestation, verdict NO GO,
the full source SHA in revision, full target SHA in base, and causationId
equal to the current terminal delivery.updated eventId. Include a stable
eventId, a redacted evidence reference and a nonempty message naming the
attempt. Use base on delivery.updated for the target SHA when available.
The dashboard records a linked decision.requested in the same write.
Check dashboard status --json and relay the exact question and options to
the human in this turn. Never request it twice. On older clients, if the
report exists without a question, explicitly request the decision using
the report eventId as causationId. If disabled, ask in conversation.

Only record the actual reply. Ask an authorized independent reviewer to
verify originals and return a scoped receipt through a separate trusted
channel. Keep credentials and receipt contents out of the dashboard.
Verify the reviewer, authority, evidence, attempt, validity and both live
revisions before checking promotion without side effects. A conversational
reply cannot be the receipt. Missing, rejected, expired or changed evidence
blocks progression. Show the reason and the next eligible action. After
verification, send a new report.available with phase review.finalize, the
same current CI event and full revisions, a fresh eventId, redacted proof
of the verified receipt and promotion check, and GO or PASS WITH RESERVATIONS.
This requests a separate human decision to close only the review. Apply
the same conversational and legacy fallback rules. A dashboard entry is
a record of checks, never their execution or a substitute for proof.
Never infer merge, publication, activation or deployment permission.

Qualify a new service in isolation under a distinct identity. Test durable
replay protection, revocation, tamper detection and recovery. Obtain explicit
scope and access before any real-data observation. Compare read-only results
with independent decisions, resolve discrepancies and ask for human approval
before enabling issuance. Keep the existing path available for rollback.

### Example of a blocked review

The independent reader is a separate read-only profile named
`iaflow_pr_reviewer`. Its `iaflow-pr-review` skill works without a provider
plugin. Give it the exact range and checks. The coordinator stores the
returned Markdown in an ignored directory and presents the report, change
walkthrough and topic notes before requesting a human decision.
A reading pack does not grant the author or reviewer approval rights.

After a successful delivery event named build-26 for this PR, send the following
event to `iaflow dashboard record` on standard input. The report and its
question use the existing v1 log format. The question ID and event ID are the
report ID followed by `/human`. Replaying an identical report is idempotent.

```json
{"version":1,"runId":"demo","story":"A","cycle":"001","revision":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","base":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","type":"report.available","phase":"review.attestation","eventId":"report-26","causationId":"build-26","verdict":"NO GO","message":"Build 26 checked. Independent receipt missing.","evidence":"reports/26.md"}
```

Record a new delivery event when the target SHA changes, even on the same
branch. Use the actual CI state and the new base. The dashboard cannot see
remote changes by itself. A click only copies a reply. This command neither
contacts the operator nor grants trust to an identity.

When terminal PR CI arrives after session completion, explicitly record
`phase.changed` with `phase=review.started` and the current CI event ID as
`causationId` after launching the reviewer. Only that matching transition
reopens the completed session. A pending question from before CI cannot
resolve this review. A delayed request linked to a superseded CI report is
rejected on admission without invalidating previously recorded v1 history.

See [event-driven observation](dispatch.md) for the optional isolated dispatcher.

## Separate follow-up work after delivery

Verify the earlier integration and create the new story in the project plan.
If the old tracking session is still running, send one object on stdin to
`iaflow dashboard followup`. For example:

```json
{"runId":"delivery","eventId":"split-027-075","story":"027","cycle":"001","revision":"current-head","after":"latest-event-id","nextStory":"075","nextCycle":"001","actor":"Coordination","evidence":"docs/stories/075/story.md","message":"Track the additional certification separately"}
```

The same journal write completes the source session and starts the next
story in the run on the same revision. The source must have no unanswered
decision or pending cycle. The destination must be unused in this run.
An identical retry is idempotent. A stale checkpoint requires reinspection.
The command neither archives a story nor edits GitHub. Attach current
delivery facts separately, retain prior evidence as history and reassign
only the affected dependencies. A completed source needs only a fresh
`cycle.started` on the new story. Older clients can replay both v1 events.

## Local measurement progress

An optional operator-owned `local-progress.json` beside the dashboard journal
binds one sample file to Run, Story, Revision, Cycle and Event (the latest event).
Set File to an absolute path, Due to the campaign deadline in Unix milliseconds
and MaxAgeSeconds to the maximum expected sample age (1 to 3600). The sample
file must be a regular JSON file containing a result object with count, last,
due and done. Use Unix milliseconds for last and due. Publish atomically.
Only the matching running story can display a newer timestamp. A wait, a
decision or another event takes precedence. Expired samples require inspection.
A completed measurement needs a follow-up check. This display does not append
events, authorize work, grant approval or complete a story.
