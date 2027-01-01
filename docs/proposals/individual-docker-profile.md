# Individual development with a Docker collector

Status: proposed, inactive. The reference installation used IAFlow 0.9.0. No change to the current project schema or promotion authority.

## Problem

A developer may be the only human decision maker and also administer the workstation. Separate containers can enforce access restrictions between workloads while the administrator retains control over the engine. A successful synthetic exercise cannot demonstrate separate administration. Repeating builds when a required collector is missing wastes CI capacity.

## Proposed contract

Keep strict verification as the default. Support an optional, versioned project profile for ordinary changes after explicit risk acceptance. Resolve policy from trusted configuration outside candidate control before admitting a build. Unknown versions, uncertain impact, explicit independence requirements and changes to controls or sensitive boundaries stay strict. A profile cannot approve its own introduction. Projects define the classification rules and required evidence.

The host captures observations using a trusted adapter. A dedicated unprivileged collector reads scoped input and writes only to a separate evidence store. Candidate jobs cannot alter that store. Neither the collector nor the reviewer receives Docker control, merge credentials or deployment authority. A fresh read-only AI reviewer compares actual test assertions with the story, specification and excluded work. The sole human reviews the findings before a separate merge decision.

Keep results distinguishable in the dashboard. Show policy version, scope, administrative limitation, evidence references, owner and resumption condition. Never translate a local result into a strict receipt. Reuse an existing common incident across PRs without sharing their evidence or decisions. Require a new attempt after policy changes. Reverting to strict mode invalidates local eligibility. No historical migration or retroactive admission.

## Acceptance checks

| Scenario | Expected observation | Negative check |
|---|---|---|
| Trusted local profile, ordinary diff, complete evidence | Request human report review | Reject a profile selected by the candidate |
| Missing collector or incomplete window | One actionable wait before another admission | No implicit retry or invented measurements |
| Sensitive or uncertain impact | Strict route | A local report cannot satisfy a receipt requirement |
| Evidence protection | Collector writes, reviewer reads, candidate writes denied | Shared writable paths or engine socket block local eligibility |
| Freshness | Bind repository, PR, both tips, attempt, installation, policy and evidence to the decision | A changed binding or revoked identity invalidates consent |
| Human control | A reviewed report may lead to a separate merge question | No automatic merge, deployment or issuance |

Use synthetic fixtures and project-owned adapters for tests. Keep host-specific probes and raw evidence outside IAFlow. Explicit activation, live qualification and publication are separate work.
