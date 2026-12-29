package main

import (
	"encoding/json"
	"os"
	"reflect"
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

func TestViewportValidation(t *testing.T) {
	r := configuredProject(t)
	const prefix = "validation:\n  viewports:\n    "
	manifest := exampleProject + prefix + "required: [1280, 1440, 412]\n    recommended: [768, 1920]\n    optional: [320]\n"
	putComponent(t, r, projectPath, manifest)
	must(t, run(r, []string{"doctor"}, catalog(t)))
	must(t, run(r, []string{"update"}, catalog(t)))
	check(t, r, projectPath, manifest)
	for _, bad := range []string{
		"required: [0]", "required: [-1]", "required: [412.5]", "required: [412.0]",
		"required: ['412']", "required: [null]", "required: 412", "required: [412, 412]",
		"required: [412]\n    optional: [412]", "recommended: [768]\n    optional: [768]",
		"optional: []", "mandatory: [412]", "optional: [320]\n    extra: [900]",
	} {
		putComponent(t, r, projectPath, exampleProject+prefix+bad+"\n")
		for _, cmd := range [][]string{{"doctor"}, {"capabilities"}, {"plan", "verify", "--json"}} {
			if err := run(r, cmd, catalog(t)); err == nil || !strings.Contains(err.Error(), projectPath) {
				t.Errorf("%v failed to reject %q with a manifest error: %v", cmd, bad, err)
			}
		}
	}
}

func TestViewportPlans(t *testing.T) {
	r := configuredProject(t)
	plan := func(key string, machine bool) string {
		t.Helper()
		c, err := projectSettings(r, false)
		must(t, err)
		var out strings.Builder
		must(t, c.writePlan(&out, key, machine))
		return out.String()
	}
	legacy := plan("verify", true)
	if strings.Contains(legacy, "validation") || strings.Contains(plan("", false), "viewports") {
		t.Fatal("unexpected default viewport policy")
	}
	deploy := plan("deploy", true)
	manifest := strings.Replace(exampleProject, "  verify:", "  test: local-delivery\n  verify:", 1)
	putComponent(t, r, projectPath, manifest+`validation:
  viewports:
    required: [1280, 1440, 412]
    recommended: [768, 1920]
    optional: [320]
`)
	for _, key := range []string{"", "test", "verify"} {
		out := plan(key, false)
		for _, want := range []string{"required: [1280 1440 412]", "recommended: [768 1920]", "optional: [320]"} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in %q", want, out)
			}
		}
	}
	var result struct {
		Capability string
		Skill      string
		Validation struct{ Viewports map[string][]int }
	}
	must(t, json.Unmarshal([]byte(plan("test", true)), &result))
	want := map[string][]int{"required": {1280, 1440, 412}, "recommended": {768, 1920}, "optional": {320}}
	if result.Capability != "test" || result.Skill != "local-delivery" || !reflect.DeepEqual(result.Validation.Viewports, want) {
		t.Fatalf("unexpected test plan: %+v", result)
	}
	if plan("deploy", true) != deploy || strings.Contains(plan("deploy", false), "viewports") {
		t.Fatal("viewport policy changed deployment plan")
	}
	putComponent(t, r, projectPath, exampleProject+"validation:\n  viewports:\n    optional: [360]\n")
	if out := plan("verify", true); !strings.Contains(out, `"viewports":{"optional":[360]}`) {
		t.Fatalf("unexpected partial policy: %s", out)
	}
}

func TestReconciliationPlan(t *testing.T) {
	r := configuredProject(t)
	for _, policy := range []string{"", "  reconciliation: {after-ci: true, ensure-running: true}\n", "  reconciliation: {after-merge: true, ensure-current: true}\n"} {
		putComponent(t, r, projectPath, strings.Replace(exampleProject, "trigger: after-merge", "trigger: manual", 1)+policy)
		c, err := projectSettings(r, false)
		must(t, err)
		for _, key := range []string{"", "deploy", "verify", "rollback"} {
			var out strings.Builder
			must(t, c.writePlan(&out, key, false))
			if strings.Contains(out.String(), "Read-only reconciliation") != (policy != "" && (key == "" || key == "deploy")) {
				t.Fatal(out.String())
			}
			if key == "" {
				continue
			}
			out.Reset()
			must(t, c.writePlan(&out, key, true))
			var plan map[string]any
			must(t, json.Unmarshal([]byte(out.String()), &plan))
			if plan["approval"] != "required" || plan["trigger"] != "manual" {
				t.Fatal(plan)
			}
			if key != "deploy" || policy == "" {
				if _, ok := plan["reconciliation"]; ok {
					t.Fatal(plan)
				}
				continue
			}
			want := map[string]any{}
			for _, flag := range []string{"after-ci", "after-merge", "ensure-running", "ensure-current"} {
				want[flag] = strings.Contains(policy, flag)
			}
			if !reflect.DeepEqual(plan["reconciliation"], want) {
				t.Fatal(plan)
			}
		}
	}
}

func TestInvalidReconciliation(t *testing.T) {
	r := configuredProject(t)
	for _, config := range []string{
		exampleProject + "  reconciliation: {}\n",
		exampleProject + "  reconciliation: {after-ci: true}\n",
		exampleProject + "  reconciliation: {ensure-current: true}\n",
		exampleProject + "  reconciliation: {after-ci: true, ensure-running: true, restart: true}\n",
		strings.Replace(exampleProject, "enabled: true", "enabled: false", 1) + "  reconciliation: {after-ci: true, ensure-running: true}\n",
	} {
		putComponent(t, r, projectPath, config)
		if _, err := projectSettings(r, false); err == nil {
			t.Fatal(config)
		}
	}
}
