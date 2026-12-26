# IAFlow

IAFlow is a Go CLI that installs a Codex workflow in a repository, tracks local changes and helps you contribute improvements to the shared catalog. The binary includes three skills for planning, implementation and review, two agent profiles and an `AGENTS.md` file.

## Install

Download the binary for your platform from [GitHub Releases](https://github.com/bouquetf/iaflow/releases). Choose `darwin` for macOS. Compare the file's SHA-256 digest with the entry in `SHA256SUMS`, rename the binary to `iaflow` or `iaflow.exe`, and place it on your PATH. On Linux and macOS, run `chmod +x iaflow` to make it executable.

On Windows x64, run this PowerShell command in your downloads folder to calculate the digest.

```powershell
Get-FileHash .\iaflow-windows-amd64.exe -Algorithm SHA256
```

You can also build from a clone with Go 1.25 or later.

```sh
go build -trimpath -ldflags="-s -w" -o iaflow .
```

On Windows, use `-o iaflow.exe`. IAFlow has no external Go dependencies. Git is required to generate patches and merge concurrent changes.

## Set up a project

Create a dedicated branch and run these commands from the target project's root.

```sh
iaflow init --dry-run
iaflow init
iaflow doctor
git status --short
```

If the project already has an `AGENTS.md` file, use `iaflow init --skip-agents-md` and reference the skills in your existing instructions. IAFlow remembers this choice during updates. It can adopt identical files and stops before overwriting conflicting files.

Review and commit the files created under `.agents/skills/` and `.codex/agents/`, along with `.iaflow/workflow.lock` and, if applicable, `AGENTS.md`. The lock stores the original catalog text for offline comparisons. Anyone who clones the repository gets the instructions without having to install the CLI.

In Codex, try “Use iaflow-plan to plan a date filter, including edge cases and tests.” After implementing the change with `iaflow-build`, request a review with `iaflow-review`. The `iaflow_builder` and `iaflow_reviewer` profiles separate responsibilities when delegation is allowed. The CLI installs the instructions. Your assistant follows them under your project's rules.

## Improve the workflow

Edit a skill in your project and test it on a real task. Run `iaflow status` to compare managed files with the installed baseline. Use `iaflow doctor` to check the lock structure and identify missing files. Local edits are allowed. Run `iaflow diff` to inspect them.

To share only the selected skill, follow the [contribution guide](CONTRIBUTING.md). IAFlow does not upload changes automatically.

## Update the workflow

Save your changes in Git, replace the binary with the desired version and run the following commands.

```sh
iaflow version
iaflow update --dry-run
iaflow update
iaflow doctor
git diff
```

IAFlow uses the catalog bundled with the binary, even if it is older than the installed version. Local edits survive when the corresponding catalog file remains unchanged. When both sides change the same file, Git attempts a three-way merge. A conflict stops the entire update before any files are written.

To resolve a conflict, save your edits in Git, restore the original text from the lock, apply the update and reapply the relevant changes. Review automatic merges as well.

If a write fails, IAFlow attempts to restore the previous files. Avoid concurrent writes. An abrupt interruption can leave temporary files or a partial update. Use Git to restore the lock and managed files together. Use a local filesystem that supports hard links.

## Scope of version 0.1

The standalone catalog excludes IA Cockpit's Python scripts, Jenkins configuration and business rules. IAFlow does not run pipelines or publish contributions. Review the lock and instructions before trusting them in your project.

See the [changelog](CHANGELOG.md).
