# Worktree preflight

Run from the root of each worktree with the intended trusted IAFlow binary.
The default is a read-only preview. Before checking dependencies, the
coordinator must refresh the remote-tracking ref and verify the expected
target SHA. Stop if that refresh fails or the reported SHA differs.
Preflight never fetches, changes branches, stages files or grants approval.

```sh
iaflow preflight --json
iaflow preflight --dry-run --base refs/remotes/origin/master --proof stories/42/accepted.md
iaflow preflight --json --commit "$INTEGRATED_SHA" --proof stories/42/accepted.md
```

## D1 — Workflow compatibility

A valid installed lock, its tracked files and valid project bindings (when
configured) are required. Stable numeric major.minor.patch versions are
compared component by component. A newer lock, conflicting edits, missing
files or different catalog contents under the same release block migration.

For an older lock, inspect the preview and repeat the same command with
`--apply` instead of `--dry-run` only when authorized. Apply uses the same
reconciliation, three-way merge, concurrent change checks and rollback as
`update`. It respects excluded AGENTS.md files, selected components and
local extensions. Review the resulting diff and rerun preflight. Existing
customizations can remain. Readiness does not certify their behavior.

## D2 — Integration evidence

Supply a full lowercase commit SHA for ancestry or a dependency-specific
repository-relative path for file presence. Use a unique acceptance record
when a squash or replay changed the original SHA. Each repeated `--commit`
and `--proof` must pass on one pinned commit. The default ref for evidence
is `refs/remotes/origin/master`. Other explicit `refs/remotes/origin/BRANCH`
values are supported. Without evidence options only D1 runs.

Use Git with `--no-lazy-fetch` support. Missing refs, indeterminate ancestry
and unavailable trees fail closed. Paths use forward slashes and exact case.
Only regular Git file entries count. A local completion marker, directory
or symbolic link cannot satisfy the check. File presence cannot establish
the meaning of its contents. The coordinator selects the evidence, checks
freshness and repeats the checks if the target changes.

## Automation

With `--json`, standard output contains one object. Keep stderr separate.
Read `status`, `installed`, `bundled`, and, when available, `base`, `baseSha`,
`plan` and `error`. A successful apply reports the resulting installed version.

| Status | Exit | Action |
| --- | --- | --- |
| ready | 0 | Continue within the existing mandate. |
| update-required | 1 | Review the preview before applying. |
| blocked | 1 | Resolve the reported problem and retry. |

Stop on any other failure or unreadable output.
