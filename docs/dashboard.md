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
