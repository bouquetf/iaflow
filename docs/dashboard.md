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
