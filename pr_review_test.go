package main

import (
	"strings"
	"testing"
)

func TestIndependentReaderInstallation(t *testing.T) {
	r := project(t)
	c := catalog(t)
	must(t, run(r, []string{"init"}, c))
	for path, required := range map[string][]string{
		".codex/agents/iaflow_alignment_verifier.toml": {"name = \"iaflow_alignment_verifier\"", "sandbox_mode = \"read-only\"", "specification", "negative assertions", "never a promotion receipt"},
		".codex/agents/iaflow_pr_reviewer.toml":        {"name = \"iaflow_pr_reviewer\"", "sandbox_mode = \"read-only\"", "iaflow-pr-review"},
		".agents/skills/iaflow-pr-review/SKILL.md":     {"review.md", "explain-diff.md", "topics/<slug>.md", "Human handoff", "never an attestation"},
		".agents/skills/iaflow-review/SKILL.md":        {"iaflow_pr_reviewer", "iaflow-pr-review", "iaflow_alignment_verifier"},
		"AGENTS.md":                                    {"iaflow_pr_reviewer"},
	} {
		content := c.Files[path]
		check(t, r, path, content)
		for _, item := range required {
			if !strings.Contains(content, item) {
				t.Errorf("%s missing %s", path, item)
			}
		}
	}
}
