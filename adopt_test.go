package main

import (
	"bytes"
	"os"
	"path"
	"strings"
	"testing"
)

const localPlan = ".agents/skills/story-plan-fr/SKILL.md"
const bundledPlan = ".agents/skills/iaflow-plan/SKILL.md"

func putComponent(t *testing.T, r *os.Root, name, text string) {
	t.Helper()
	must(t, r.MkdirAll(path.Dir(name), 0755))
	must(t, r.WriteFile(name, []byte(text), 0644))
}

func TestAdoptWithoutLock(t *testing.T) {
	r := project(t)
	call := func(args ...string) error { return run(r, args, catalog(t)) }
	putComponent(t, r, localPlan, "private planning notes\r\n")
	putComponent(t, r, "AGENTS.md", "private instructions")
	putComponent(t, r, ".codex/agents/custom.toml", "custom agent")
	putComponent(t, r, "tools/workflow.py", "pass")
	for _, args := range [][]string{{"scan"}, {"compare"}, {"adopt", "--dry-run"}} {
		must(t, call(args...))
		check(t, r, lockPath, "")
	}
	if candidate(localPlan) != "iaflow-plan" {
		t.Fatal("missing review hint")
	}
	must(t, call("adopt"))
	base, e := load(r)
	must(t, e)
	if base.Schema != 2 || len(base.Files) != 0 || len(base.Extensions) != 2 || base.Extensions[localPlan] != fingerprint("private planning notes\n") {
		t.Fatal(base)
	}
	lock, e := read(r, lockPath)
	must(t, e)
	if strings.Contains(*lock, "private") {
		t.Fatal("local text in lock")
	}
	must(t, call("update"))
	check(t, r, bundledPlan, "")
	check(t, r, "AGENTS.md", "private instructions")
	must(t, call("adopt"))
	check(t, r, lockPath, *lock)
	putComponent(t, r, localPlan, "new notes")
	must(t, call("adopt"))
	check(t, r, lockPath, *lock)
	var patchData bytes.Buffer
	must(t, patch(&patchData, r, base, []string{localPlan}))
	if !strings.Contains(patchData.String(), "+new notes") || strings.Contains(patchData.String(), "custom agent") {
		t.Fatal("incorrect patch selection")
	}
	must(t, r.Remove(localPlan))
	if call("doctor") == nil {
		t.Fatal("missing extension accepted")
	}
}

func TestAdoptLegacyLock(t *testing.T) {
	r := project(t)
	old := catalog(t)
	old.Version = "0.1.1"
	delete(old.Files, "AGENTS.md")
	delete(old.Files, ".agents/skills/iaflow-deploy/SKILL.md")
	delete(old.Files, ".codex/agents/iaflow_deployer.toml")
	delete(old.Files, ".agents/skills/iaflow-pr-review/SKILL.md")
	delete(old.Files, ".codex/agents/iaflow_pr_reviewer.toml")
	delete(old.Files, ".codex/agents/iaflow_alignment_verifier.toml")
	must(t, syncFiles(r, snapshot{}, old, false))
	putComponent(t, r, bundledPlan, "custom")
	putComponent(t, r, localPlan, "local")
	must(t, run(r, []string{"adopt"}, catalog(t)))
	base, e := load(r)
	must(t, e)
	if base.Version != old.Version || len(base.Files) != 5 || base.Files[bundledPlan] != old.Files[bundledPlan] {
		t.Fatal("legacy baseline changed")
	}
	must(t, run(r, []string{"update"}, catalog(t)))
	check(t, r, bundledPlan, "custom")
	check(t, r, localPlan, "local")
	check(t, r, "AGENTS.md", "")
}

func TestAdoptionConflicts(t *testing.T) {
	r := project(t)
	call := func(args ...string) error { return run(r, args, catalog(t)) }
	putComponent(t, r, bundledPlan, "custom")
	putComponent(t, r, localPlan, "local")
	for _, args := range [][]string{{"adopt"}, {"adopt", "../AGENTS.md"}, {"adopt", ".codex/agents/absent.toml"}, {"adopt", "--apply"}} {
		if call(args...) == nil {
			t.Fatal(args)
		}
		check(t, r, lockPath, "")
	}
	must(t, call("adopt", bundledPlan))
	base, e := load(r)
	must(t, e)
	if len(base.Extensions) != 0 || base.Files[bundledPlan] != catalog(t).Files[bundledPlan] {
		t.Fatal("explicit selection failed")
	}
	check(t, r, bundledPlan, "custom")
}

func TestMigrationRequiresSelection(t *testing.T) {
	r := project(t)
	putComponent(t, r, localPlan, "local")
	putComponent(t, r, "AGENTS.md", "keep")
	call := func(args ...string) error { return run(r, args, catalog(t)) }
	must(t, call("adopt"))
	before, e := read(r, lockPath)
	must(t, e)
	for _, args := range [][]string{{"migrate", bundledPlan}, {"migrate", "--apply"}, {"migrate", "--apply", localPlan}, {"migrate", "--apply", bundledPlan, "AGENTS.md"}, {"migrate", "--apply", "--dry-run", bundledPlan}} {
		if call(args...) == nil {
			t.Fatal(args)
		}
	}
	must(t, call("migrate", "--dry-run", bundledPlan))
	check(t, r, bundledPlan, "")
	check(t, r, lockPath, *before)
	must(t, call("migrate", "--apply", bundledPlan))
	check(t, r, bundledPlan, catalog(t).Files[bundledPlan])
	check(t, r, localPlan, "local")
	check(t, r, "AGENTS.md", "keep")
	check(t, r, ".codex/agents/iaflow_builder.toml", "")
}

func TestExtensionValidation(t *testing.T) {
	s := catalog(t)
	s.Extensions = map[string]string{localPlan: fingerprint("local")}
	if s.validate() == nil {
		t.Fatal("legacy schema allowed extensions")
	}
	s.Schema = 2
	must(t, s.validate())
	for _, name := range []string{"../bad", bundledPlan, "AGENTS.md"} {
		s.Extensions = map[string]string{name: fingerprint("text")}
		if s.validate() == nil {
			t.Fatal(name)
		}
	}
	s.Extensions = map[string]string{localPlan: "bad"}
	if s.validate() == nil {
		t.Fatal("invalid digest")
	}
}
