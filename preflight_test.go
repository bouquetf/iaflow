package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func preflightCheck(t *testing.T, root *os.Root, next snapshot, status string, args ...string) preflightReport {
	t.Helper()
	var output bytes.Buffer
	err := preflight(root, append([]string{"--json"}, args...), next, &output)
	var report preflightReport
	must(t, json.Unmarshal(output.Bytes(), &report))
	if report.Status != status || (err == nil) != (status == "ready") || (report.Error == "") != (err == nil) {
		t.Fatalf("%v: %s (%v)", args, output.String(), err)
	}
	return report
}

func preflightCatalog(v string) snapshot {
	return snapshot{Schema: 1, Version: v, Files: map[string]string{"AGENTS.md": "original\n"}}
}

func TestPreflightMigration(t *testing.T) {
	r := project(t)
	old, next := preflightCatalog("0.9.9"), preflightCatalog("0.10.0")
	next.Files[skillEntry("added")] = "added"
	preflightCheck(t, r, next, "blocked", "--apply")
	check(t, r, lockPath, "")
	must(t, syncFiles(r, snapshot{}, old, false))
	must(t, r.WriteFile("AGENTS.md", []byte("custom"), 0644))
	lock, err := read(r, lockPath)
	must(t, err)
	preflightCheck(t, r, next, "blocked", "--dry-run", "--apply")
	preflightCheck(t, r, next, "blocked", "-apply")
	preflightCheck(t, r, next, "blocked", "--base", "", "--apply")
	report := preflightCheck(t, r, next, "update-required")
	if !strings.Contains(report.Plan, "create "+skillEntry("added")) {
		t.Fatal(report)
	}
	check(t, r, lockPath, *lock)
	check(t, r, skillEntry("added"), "")
	preflightCheck(t, r, next, "ready", "--apply")
	check(t, r, "AGENTS.md", "custom")
	check(t, r, skillEntry("added"), "added")
	installed, err := load(r)
	must(t, err)
	if installed.Version != next.Version {
		t.Fatal(installed)
	}
	preflightCheck(t, r, next, "ready", "--dry-run")
	preflightCheck(t, r, old, "blocked", "--apply")
	check(t, r, skillEntry("added"), "added")
	must(t, r.Remove("AGENTS.md"))
	preflightCheck(t, r, next, "blocked", "--apply")
	check(t, r, "AGENTS.md", "")
}

func TestPreflightBlockedUpdates(t *testing.T) {
	for _, v := range []string{"1.0.0", "2.0.0", "2.0.0-dev", "1.01.0"} {
		r := project(t)
		old, next := preflightCatalog(v), preflightCatalog("2.0.0")
		next.Files["AGENTS.md"] = "incoming\n"
		must(t, syncFiles(r, snapshot{}, old, false))
		lock, err := read(r, lockPath)
		must(t, err)
		must(t, r.WriteFile("AGENTS.md", []byte("local\n"), 0644))
		preflightCheck(t, r, next, "blocked", "--apply")
		check(t, r, "AGENTS.md", "local\n")
		check(t, r, lockPath, *lock)
	}
}

func TestPreflightSelectedComponents(t *testing.T) {
	r := project(t)
	old, next := preflightCatalog("0.1.0"), preflightCatalog("0.2.0")
	old.Schema = 2
	old.Extensions = map[string]string{skillEntry("custom"): fingerprint("local")}
	next.Files[skillEntry("custom")] = "new"
	must(t, syncFiles(r, snapshot{}, old, false))
	must(t, r.MkdirAll(".agents/skills/custom", 0755))
	must(t, r.WriteFile(skillEntry("custom"), []byte("project"), 0644))
	preflightCheck(t, r, next, "ready", "--apply")
	check(t, r, skillEntry("custom"), "project")
	installed, err := load(r)
	must(t, err)
	if installed.Schema != 2 || installed.Extensions[skillEntry("custom")] != fingerprint("local") {
		t.Fatal(installed)
	}
}

func TestPreflightRemoteEvidence(t *testing.T) {
	r := project(t)
	old, next := preflightCatalog("0.1.0"), preflightCatalog("0.2.0")
	must(t, syncFiles(r, snapshot{}, old, false))
	lock, err := read(r, lockPath)
	must(t, err)
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = r.Name()
		cmd.Stdin = strings.NewReader(input)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_COMMITTER_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.org", "GIT_COMMITTER_EMAIL=test@example.org")
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s (%v)", args, data, err)
		}
		return strings.TrimSpace(string(data))
	}
	git("", "init", "-q")
	preflightCheck(t, r, next, "blocked", "--proof", "done.md", "--apply")
	blob := git("record", "hash-object", "-w", "--stdin")
	tree := git("100644 blob "+blob+"\tdone.md\n100644 blob "+blob+"\trecord.md\n120000 blob "+blob+"\tlink.md\n", "mktree")
	parent := git("parent", "commit-tree", tree)
	tip := git("tip", "commit-tree", tree, "-p", parent)
	other := git("unrelated", "commit-tree", tree)
	git("", "update-ref", "refs/remotes/origin/master", tip)
	must(t, r.WriteFile("local-done.md", []byte("done"), 0644))
	for _, args := range [][]string{
		{"--base", "HEAD", "--proof", "done.md"}, {"--base", "refs/remotes/origin/master"},
		{"--commit", other}, {"--commit", tip[:8]}, {"--commit", blob}, {"--commit", "HEAD"},
		{"--proof", "done.md", "--proof", "local-done.md"}, {"--proof", "link.md"}, {"--proof", "../done.md"}, {"--proof", "*.md"},
	} {
		preflightCheck(t, r, next, "blocked", append(args, "--apply")...)
		check(t, r, lockPath, *lock)
	}
	report := preflightCheck(t, r, next, "ready", "--commit", parent, "--commit", tip, "--proof", "done.md", "--proof", "record.md", "--apply")
	if report.BaseSHA != tip {
		t.Fatal(report)
	}
}

func TestPreflightPreservesBoundSkill(t *testing.T) {
	r := project(t)
	old, next := preflightCatalog("0.8.0"), preflightCatalog("0.8.1")
	file := skillEntry("needed")
	old.Files[file] = "---\nname: needed\n---\nBuild.\n"
	must(t, syncFiles(r, snapshot{}, old, false))
	putComponent(t, r, projectPath, "project: {name: demo, default_branch: main, language: en}\nskills: {build: needed}\n")
	_, err := projectSettings(r, false)
	must(t, err)
	for _, after := range []string{"", "invalid"} {
		if after != "" {
			next.Files[file] = after
		}
		preflightCheck(t, r, next, "blocked", "--apply")
		check(t, r, file, old.Files[file])
		actual, err := load(r)
		must(t, err)
		if actual.Version != old.Version {
			t.Fatal("lock changed")
		}
	}
}

func TestInitCanSupplyMissingBinding(t *testing.T) {
	r := project(t)
	putComponent(t, r, projectPath, "project: {name: demo, default_branch: main, language: en}\nskills: {plan: iaflow-plan}\n")
	must(t, run(r, []string{"init"}, catalog(t)))
	_, err := projectSettings(r, false)
	must(t, err)
}
