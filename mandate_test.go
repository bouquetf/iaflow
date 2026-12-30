package main

import (
	"bytes"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestMandateBoundaries(t *testing.T) {
	for _, c := range []struct{ path, risk, action, state, check string }{
		{"docs/guide.md", "documentation", "document", "continue", "links"},
		{"src/app.go", "documentation", "test", "pause", "regression"},
		{"src/app.go", "fix", "test", "continue", "reproduce"},
		{"src/app.go", "feature", "implement", "continue", "affected-journeys"},
		{"src/openapi.json", "structural", "test", "continue", "full-suite"},
		{"src/db/changes.sql", "feature", "review", "pause", "independent-evidence"},
		{"src2/app.go", "fix", "test", "pause", "project-gates"},
		{"src/app.go", "feature", "push", "pause", "integration"},
		{"src/app.go", "fix", "open-pr", "continue", "regression"},
		{"src/app.go", "fix", "finalize", "pause", "focused-tests"},
		{"src/app.go", "fix", "merge", "pause", "regression"},
		{"src/app.go", "fix", "deploy", "pause", "regression"},
	} {
		in := mandateInput{Outcome: "Recover", Scope: []string{"src", "docs"}, Changed: []string{c.path}, Risk: c.risk, Next: c.action, Budget: 20, Mandatory: []string{"policy"}, Publication: []string{"open-pr"}}
		p, err := evaluateMandate(in)
		if err != nil || p.State != c.state || !slices.Contains(p.Checks, c.check) || !slices.Contains(p.Checks, "policy") {
			t.Fatalf("%v: %+v %v", c, p, err)
		}
	}
}
func TestMandateRecheck(t *testing.T) {
	in := mandateInput{Outcome: "Deliver", Scope: []string{"ci"}, Changed: []string{"ci/check.py"}, Risk: "critical", Next: "correct", Budget: 30, AttestationRequired: true}
	for _, service := range []string{"", "FAIL", "BLOCKED", "MATCH", "READY"} {
		in.Service = service
		p, err := evaluateMandate(in)
		if err != nil || (p.State == "continue") != (service == "READY") {
			t.Fatal(p, err)
		}
	}
	in.Corrections = 1
	in.Elapsed = 30
	in.Blockers = []string{"prerequisite"}
	p, err := evaluateMandate(in)
	if err != nil || p.State != "pause" || len(p.Reasons) != 3 {
		t.Fatal(p, err)
	}
	in.Changed = []string{"../outside"}
	if _, err = evaluateMandate(in); err == nil {
		t.Fatal("unsafe path")
	}
}
func TestMandateCLI(t *testing.T) {
	good := `{"outcome":"X","scope":["src"],"changed":[],"risk":"feature","next":"plan","budgetMinutes":10}`
	for _, bad := range []string{good + good, strings.Replace(good, "budgetMinutes", "budget", 1), strings.Replace(good, "plan", "authorize", 1), strings.Replace(good, "[]", "null", 1)} {
		if mandateCommand(nil, strings.NewReader(bad), &bytes.Buffer{}) == nil {
			t.Fatal(bad)
		}
	}
	var buf bytes.Buffer
	if mandateCommand(nil, strings.NewReader(good), &buf) != nil || !strings.Contains(buf.String(), "continue") {
		t.Fatal(buf.String())
	}
}

func TestMandateInventory(t *testing.T) {
	t.Chdir(t.TempDir())
	gitRun := func(args ...string) string {
		b, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(b))
		}
		return strings.TrimSpace(string(b))
	}
	file := func(name string) {
		if err := os.WriteFile(name, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	gitRun("init", "-q")
	file("old.md")
	gitRun("add", "old.md")
	gitRun("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	base := gitRun("rev-parse", "HEAD")
	gitRun("mv", "old.md", "new.md")
	file("secret.go")
	paths, err := mandateDiff(base)
	if err != nil || len(paths) != 3 || !slices.Contains(paths, "old.md") || !slices.Contains(paths, "secret.go") || !slices.Contains(paths, "new.md") {
		t.Fatal(paths, err)
	}
	if _, err := mandateDiff("HEAD"); err == nil {
		t.Fatal("unbound base")
	}
	raw := `{"outcome":"Docs","scope":["old.md","new.md"],"changed":[],"risk":"documentation","next":"push","publication":["push"],"budgetMinutes":10}`
	var out bytes.Buffer
	if mandateCommand([]string{"--base", base}, strings.NewReader(raw), &out) == nil || !strings.Contains(out.String(), "risk-increased") || !strings.Contains(out.String(), "outside-scope") {
		t.Fatal(out.String())
	}

	gitRun("add", "secret.go")
	if err := os.Remove("secret.go"); err != nil {
		t.Fatal(err)
	}
	assertHidden := func() {
		t.Helper()
		out.Reset()
		if mandateCommand([]string{"--base", base}, strings.NewReader(raw), &out) == nil || !strings.Contains(out.String(), "outside-scope: secret.go") {
			t.Fatal(out.String())
		}
	}
	assertHidden()
	gitRun("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	assertHidden()
	file("secret.go")
	if gitRun("status", "--porcelain") != "" {
		t.Fatal("expected a clean checkout")
	}
	assertHidden()
	if mandateCommand(nil, strings.NewReader(raw), &out) == nil {
		t.Fatal("publication without live inventory")
	}
}

func TestCumulativeMandateChecks(t *testing.T) {
	for _, risk := range riskLevels {
		in := mandateInput{Outcome: "Check", Scope: []string{"src"}, Changed: []string{"src/main.go"}, Risk: risk, Next: "test", Budget: 30}
		p, err := evaluateMandate(in)
		if err != nil {
			t.Fatal(err)
		}
		for _, required := range []string{"reproduce", "focused-tests", "regression", "project-gates", "independent-review"} {
			if !slices.Contains(p.Checks, required) {
				t.Fatal(risk, p.Checks)
			}
		}
	}
}
