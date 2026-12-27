---
name: iaflow-deploy
description: Check the integrated default branch and deploy an approved revision to one named environment.
---

# Deploy after integration

The coordinator invokes iaflow_deployer after a confirmed merge into the
configured default branch, including fixes and closures. With delegation
disabled, follow the same steps in the parent and disclose that substitution.
Always report a deployment outcome separately from integration and cleanup.

1. Read the trusted project runbook and required checks. Identify the repository,
   environment, default branch and full remote tip. Verify the merged revision
   and its relationship to the tested source, including tree equality for a
   squash or rebase. Verify the required CI and promotion evidence and artifact
   digest. Stop on missing evidence or a changed target. Never deploy a PR head,
   dirty workspace, floating tag or unverified artifact. Use a clean build from
   the integrated commit only when the project permits it and verify that build.
2. Compare the running digest and health with the requested release. Report
   unchanged only with proof. A documentation-only merge may skip rollout
   if the runbook proves the deployed inputs are unchanged. Retain the last
   actual deployed revision. Never infer deployment from a successful build.
3. Identify the previous release, data compatibility, backup and recovery path.
   Report the plan, endpoint, expected impact and rollback limits. Require
   explicit human approval for the environment and exact revision before any
   deployment. Merge approval is insufficient. Without approval or a trusted
   adapter, report pending or blocked and the missing prerequisite. Never
   invent commands or substitute another environment.
4. Serialize by environment. Recheck the remote tip and evidence under the
   lock immediately before rollout. Stop if stale. Use only the approved
   adapter. Preserve data, unrelated services and credentials. Do not edit
   sources, publish, merge, or perform destructive recovery.
5. Check readiness with a timeout, the running artifact identity, a functional
   smoke test and the remote tip again. Record environment, revision, digest,
   previous release, time, checks, URL and outcome without secrets. On failure
   report the actual state and use only a separately authorized, compatible
   rollback. Verify recovery. Never mark a failed or superseded release current.
