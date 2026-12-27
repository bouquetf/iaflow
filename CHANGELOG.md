# Changelog

## Unreleased

- Add optional local project conventions, capability bindings and read-only deployment plans. Validate project manifests in doctor.

- Add an approval-gated deployment skill and agent for verified default branch integrations.

## 0.3.0

- Add `iaflow check-nfr` to check non-functional requirement IDs across specifications, stories and tasks.
- Update the planning, build and review skills to trace requirements and verification evidence.
- Run `iaflow update` to refresh managed skills. Existing projects can adopt the Markdown convention gradually.

## 0.2.0

- Inventory existing workflows and show potential role overlaps for human review.
- Adopt existing components with a schema 2 lock, preserving project instructions and local extension content.
- Preview and apply selected catalog migrations without installing unrelated files.
- Prepare selected contributions with `iaflow contribute prepare`. Existing contribution commands remain compatible.

## 0.1.1

- Stop the update if another process changes the workflow lock during planning.

## 0.1.0

- Install planning, implementation and review skills offline with two Codex agent profiles.
- Preserve existing project instructions with `--skip-agents-md`.
- Compare local changes with the original catalog and export selected changes as Git patches.
- Preview updates and apply three-way merges. Stop before writing any files if a conflict occurs.
