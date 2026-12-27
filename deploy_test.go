package main

import (
	"strings"
	"testing"
)

func TestDeploymentUpgrade(t *testing.T) {
	r := project(t)
	old := catalog(t)
	const skill = ".agents/skills/iaflow-deploy/SKILL.md"
	const agent = ".codex/agents/iaflow_deployer.toml"
	delete(old.Files, skill)
	delete(old.Files, agent)
	old.Files["AGENTS.md"] = strings.Split(old.Files["AGENTS.md"], "After integration")[0]
	must(t, syncFiles(r, snapshot{}, old, false))
	must(t, run(r, []string{"update", "--dry-run"}, catalog(t)))
	check(t, r, skill, "")
	check(t, r, agent, "")
	must(t, run(r, []string{"update"}, catalog(t)))
	must(t, run(r, []string{"doctor"}, catalog(t)))
	for path, required := range map[string][]string{
		"AGENTS.md": {"iaflow_deployer", "iaflow-deploy"},
		agent:       {"iaflow-deploy", "explicit human approval"},
		skill:       {"Merge approval is insufficient", "Stop if stale", "readiness", "rollback"},
	} {
		body := catalog(t).Files[path]
		check(t, r, path, body)
		for _, phrase := range required {
			if !strings.Contains(body, phrase) {
				t.Errorf("%s missing %q", path, phrase)
			}
		}
	}
}

func TestAdoptedDeploymentOptIn(t *testing.T) {
	r := project(t)
	putComponent(t, r, localPlan, "local")
	call := func(args ...string) error { return run(r, args, catalog(t)) }
	must(t, call("adopt"))
	must(t, call("update"))
	const skill = ".agents/skills/iaflow-deploy/SKILL.md"
	const agent = ".codex/agents/iaflow_deployer.toml"
	check(t, r, skill, "")
	check(t, r, agent, "")
	must(t, call("migrate", "--dry-run", skill, agent))
	check(t, r, agent, "")
	must(t, call("migrate", "--apply", skill, agent))
	check(t, r, agent, catalog(t).Files[agent])
	check(t, r, skill, catalog(t).Files[skill])
	check(t, r, localPlan, "local")
	must(t, call("doctor"))
}
