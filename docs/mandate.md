# Delivery mandates

Use the smallest outcome that can be reviewed and verified independently.
Record the actual instruction outside Git and derive one request from it.
At planning time, send the intended path inventory. At each change of scope,
before publication and on resume, refresh the base and inspect all worktree
changes. A clean dedicated worktree avoids mixing unrelated changes.

```sh
iaflow preflight --json
iaflow mandate < request.json
iaflow mandate --base FULL_BASE_COMMIT < request.json
```

```json
{"outcome":"Document the import workflow","scope":["docs/import"],"changed":["docs/import/guide.md"],"risk":"documentation","impacts":[],"mandatory":["project-link-check"],"budgetMinutes":30,"elapsedMinutes":5,"corrections":0,"next":"review","publication":[],"blockers":[]}
```

The base must be an immutable local commit. The live inventory augments
the request with separate base-to-HEAD, staged and unstaged differences and
untracked, non-ignored files. A reversion in one layer cannot hide changes
in another. Publication planning requires --base.
Rename sources and destinations both count. Do not ignore a dirty checkout.
A path covers itself and descendants, never siblings with a similar prefix.
Treat the JSON as coordinator data. Derive time, previous corrections,
permissions, impacts and blockers from the actual journal and instructions.
Record the returned reasons and checks in the current task receipt.

| Risk | Minimum focused checks |
| --- | --- |
| documentation | Consistency and links |
| fix | Reproduction, regression and focused tests |
| feature | Integration and affected journeys |
| structural | Contracts and full suite |
| critical | Isolated real environment and independent evidence |

Controls accumulate from fix through critical. Independent review, project
gates and every mandatory entry remain required. Paths only raise a floor.
Declare semantic impacts explicitly using behavior, ui, contract, architecture,
security, data, concurrency or ci. A threshold increase requires a new scope
decision. The planner does not decide whether any check has passed.

Set attestationRequired when mandated. Only a trusted external preflight
may supply service READY for the exact current scope. Missing or unavailable
service pauses the affected operation. READY is availability alone. A later
MATCH from a verifier is not a receipt, identity, approval or merge decision.
Keep the independent channel, exact candidate and human finalization separate.

The next action may be plan, implement, test, correct, review, document or
observe-ci. A single focused correction is allowed. Set corrections to the
number already used. Set publication only to explicitly authorized push
and/or open-pr actions. No configuration is an authorization. For finalize,
merge, delete-branch, deploy, release and external-access, stop for a separate
decision. Never run commands from the request. Continue unrelated work
when an external prerequisite affects only one scope.

The command writes JSON. A successful continue result means the requested
step remains inside the declared plan, subject to all real gates. A pause
returns nonzero with reasons. Malformed input, missing inventory or Git
failure also return nonzero. In every case the coordinator remains responsible
for authorization, checking base freshness and validating the reviewed SHA.
