package main

import "testing"

func TestRequirementMapping(t *testing.T) {
	r := project(t)
	args := []string{"check-nfr", "story.md", "task.md", "--spec", "spec.md"}
	const spec = "### NFR-A-001\n### NFR-B-002\n"
	const a = "- NFR: NFR-A-001"
	const none = "- NFR: NONE"
	for _, tc := range []struct {
		name, source, story, task string
		valid                     bool
	}{
		{"mapped", spec, a, a, true},
		{"empty", spec, none, none, true},
		{"missing source", "", a, a, false},
		{"duplicate source", spec + spec, a, a, false},
		{"uncovered", spec, a, none, false},
		{"outside", spec, none, a, false},
		{"missing declaration", spec, a, "", false},
		{"duplicate declaration", spec, a, a + "\n" + a, false},
		{"example", spec, a, "```md\n" + a + "\n```", false},
		{"invalid id", "### NFR-A", "- NFR: NFR-A", "- NFR: NFR-A", false},
		{"multiple", spec, a + " NFR-B-002", a + " NFR-B-002", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for file, data := range map[string]string{"story.md": tc.story, "task.md": tc.task, "spec.md": tc.source} {
				must(t, r.WriteFile(file, []byte(data), 0600))
			}
			if err := run(r, args, catalog(t)); (err == nil) != tc.valid {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
	for _, bad := range [][]string{args[:3], args[:4], {"check-nfr", "story.md", "story.md", "--spec", "spec.md"}, {"check-nfr", "story.md", "../task.md", "--spec", "spec.md"}} {
		if run(r, bad, catalog(t)) == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
}
