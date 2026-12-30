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
| decision.requested | decisionId, question, options, optional recommendation and evidence |
| decision.recorded | Same decisionId, causationId equal to request eventId, selected option and optional nextCycle |
| launch.failed | Keep pending nextCycle and record message until cycle.started confirms launch |
| session.stopped / session.failed / session.resumed / session.completed | Explicit lifecycle transitions |
| delivery.updated | Independent pullRequest, ci, targetBranch, integration, mergeCommit, release, environment and deployment observations |
| report.available | Relative evidence reference |

Copying an option is only a convenience. Record the human reply in the conversation before emitting a response. These observations grant no approval. Keep separate publication, integration and deployment gates. Custom adapters can use the same commands without migrating any skills.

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
including the build and target SHA. Use one stable eventId per attempt.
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

Present the report and ask decision.requested for the next eligible action,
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
