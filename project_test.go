package main

import (
	"os"
	"strings"
	"testing"
)

const exampleProject = `project:
  name: demo
  default_branch: trunk
  language: en
conventions:
  runbook: docs/run.md
skills:
  deploy: local-delivery
  verify: local-delivery
deployment:
  enabled: true
  trigger: after-merge
  approval: required
  environment: staging
  checks: [readiness]
  requires: [scripts/deliver.sh]
`

func configuredProject(t *testing.T) *os.Root {
	t.Helper()
	r := project(t)
	must(t, run(r, []string{"init"}, catalog(t)))
	putComponent(t, r, projectPath, exampleProject)
	putComponent(t, r, "docs/run.md", "Local instructions")
	putComponent(t, r, "scripts/deliver.sh", "exit 1")
	putComponent(t, r, skillEntry("local-delivery"), "---\nname: local-delivery\n---\nFollow project instructions.\n")
	return r
}

func TestConfigureOptionalAndExclusive(t *testing.T) {
	r := project(t)
	call := func(args ...string) error { return run(r, args, catalog(t)) }
	must(t, call("init"))
	must(t, call("doctor"))
	if call("plan", "deploy") == nil {
		t.Fatal("missing configuration accepted")
	}
	must(t, call("configure", "--dry-run"))
	check(t, r, projectPath, "")
	must(t, call("configure"))
	must(t, call("doctor"))
	if call("configure") == nil || call("plan", "deploy") == nil {
		t.Fatal("overwrite or disabled deployment accepted")
	}
}

func TestProjectPlanAndUpdate(t *testing.T) {
	r := configuredProject(t)
	for _, args := range [][]string{{"doctor"}, {"capabilities"}, {"plan", "verify"}, {"plan", "deploy"}, {"plan", "deploy", "--json"}} {
		must(t, run(r, args, catalog(t)))
	}
	if run(r, []string{"plan", "unknown"}, catalog(t)) == nil {
		t.Fatal("missing capability accepted")
	}
	next := catalog(t)
	next.Files[bundledPlan] += "\nUpdated defaults.\n"
	must(t, run(r, []string{"update"}, next))
	check(t, r, projectPath, exampleProject)
	check(t, r, skillEntry("local-delivery"), "---\nname: local-delivery\n---\nFollow project instructions.\n")
	check(t, r, bundledPlan, next.Files[bundledPlan])
}

func TestInvalidProjectBlocked(t *testing.T) {
	r := configuredProject(t)
	for _, tc := range [][2]string{
		{"docs/run.md", "../secret"}, {"docs/run.md", "C:/secret"}, {"docs/run.md", "/etc/passwd"},
		{"scripts/deliver.sh", "absent"}, {"approval: required", "approval: automatic"},
		{"trigger: after-merge", "trigger: on-push"}, {"deploy: local-delivery", "deploy: iaflow-deploy"},
		{"deploy: local-delivery", "deploy: ../../escape"}, {"verify: local-delivery", "verify: missing"},
		{"checks: [readiness]", "checks: []"}, {"enabled: true", "enabled: true\n  enabled: false"},
		{"default_branch: trunk", "default_branch: -other"}, {"project:", "unknown:"},
		{"name: demo", "name: demo\n  arbitrary: true"}, {"checks: [readiness]", "checks: [a, a]"},
	} {
		putComponent(t, r, projectPath, strings.Replace(exampleProject, tc[0], tc[1], 1))
		for _, cmd := range [][]string{{"doctor"}, {"plan", "deploy"}} {
			if run(r, cmd, catalog(t)) == nil {
				t.Errorf("%v accepted %s", cmd, tc[1])
			}
		}
	}
	putComponent(t, r, projectPath, exampleProject+"---\nsecond: true\n")
	if run(r, []string{"doctor"}, catalog(t)) == nil {
		t.Fatal("second document accepted")
	}
	putComponent(t, r, projectPath, exampleProject)
	putComponent(t, r, skillEntry("local-delivery"), "---\nname: wrong\n---\n")
	if run(r, []string{"doctor"}, catalog(t)) == nil {
		t.Fatal("mismatched skill accepted")
	}
}

func TestDisabledAndManualPlans(t *testing.T) {
	r := configuredProject(t)
	for _, suffix := range [][]string{nil, {"--json"}} {
		args := append([]string{"plan", "deploy"}, suffix...)
		putComponent(t, r, projectPath, strings.Replace(exampleProject, "enabled: true", "enabled: false", 1))
		if run(r, args, catalog(t)) == nil {
			t.Error("accepted disabled deployment")
		}
		putComponent(t, r, projectPath, strings.Replace(exampleProject, "after-merge", "manual", 1))
		must(t, run(r, args, catalog(t)))
	}
}
