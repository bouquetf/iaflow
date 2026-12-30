# Contributing to IAFlow

## Linear history

Keep the history of `main` linear. Rebase topic branches onto the latest
`origin/main` before integration. Prefer **Rebase and merge** for pull
requests and use fast-forward only for local integration. Do not create
merge commits. Re-run checks on the rebased candidate.

Only rewrite published branches with explicit approval. Use an explicit
`--force-with-lease=<ref>:<expected-oid>` and stop if the remote tip
changes. Published release tags must stay on their original commits.

## Language policy

Use English for everything published to GitHub, including code, comments, tests, documentation, examples, agent instructions, commit messages, pull requests, issues and release notes. Check the staged changes and publication text before pushing or posting.

## Bring an improvement back from a project

Record the result of `iaflow status` and the real problem you solved. Select only the files needed to reproduce the improvement. The command accepts tracked paths and new skills or agent profiles using the same directory conventions.

```sh
iaflow contribute prepare .agents/skills/iaflow-review/SKILL.md > review.patch
```

The original `iaflow contribute PATH...` form remains available. A local extension appears as a complete new file. Generalize the content, translate it to English and review all context before sharing. Only the selected entry files are included. Check references to scripts and supporting resources separately.

Use a UTF-8 preserving shell. In Windows PowerShell use `cmd /c "iaflow contribute .agents/skills/iaflow-review/SKILL.md > review.patch"` to preserve Git patch bytes. Inspect all lines, including unchanged context, for secrets, internal paths and project-specific details. No automatic redaction is performed.

In a clean IAFlow clone, start a branch and apply the reviewed patch. If the catalog has changed, compare with the installed version and port your changes manually.

```sh
git switch -c improve-review
git apply --check ../review.patch
git apply ../review.patch
git diff -- catalog
```

Edit the authoritative templates under catalog. Keep project-specific settings out of shared guidance. Add a regression test for new behavior. Refresh the installed copy used by IAFlow itself.

```sh
go run . update --dry-run
go run . update
go run . doctor
go test ./...
go vet ./...
git diff --check
```

Include the catalog, generated files and lock together. Open a pull request describing the anonymized use case, expected result, tests, limitations and migration impact. Once released, run the new binary in the original project and verify that the local change is reconciled.

## Maintainers

The CLI and bundled catalog share one version in main.go. Update it before tagging a release, refresh the installed copy, update CHANGELOG.md and check the diff. The tag must match the version prefixed with v. Never replace an existing release tag.

The release workflow runs tests on Linux and Windows. It then builds all six binaries on Linux and publishes them with SHA256SUMS. The macOS builds for amd64 and arm64 are cross-compiled without native macOS tests.
