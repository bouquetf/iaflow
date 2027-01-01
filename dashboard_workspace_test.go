package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestDashboardWorkspace(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "primary")
	linked := filepath.Join(root, "linked")
	must(t, os.Mkdir(dir, 0700))
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	git("init", "-b", "main")
	git("config", "user.email", "test@example.org")
	git("config", "user.name", "Test")
	git("config", "commit.gpgSign", "false")
	git("commit", "--allow-empty", "-m", "base")
	common := filepath.Join(dir, ".git")
	if inspectWorkspace(common, "main").Checked {
		t.Fatal("missing tracking ref reported clean")
	}
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	git("switch", "-c", "feature")
	check := func(dirty int, branches ...string) {
		t.Helper()
		w := inspectWorkspace(common, "main")
		if !w.Checked || w.Uncommitted != dirty || !slices.Equal(w.Pending, branches) {
			t.Fatalf("workspace %+v, want %d dirty and %v pending", w, dirty, branches)
		}
	}
	check(0)
	write := func(dir, name, text string) { must(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0600)) }
	write(dir, "work", "first")
	check(1)
	git("add", "work")
	check(1)
	git("commit", "-m", "feature")
	check(0, "feature")
	git("worktree", "add", linked, "main")
	write(linked, "new file", "linked")
	write(dir, "work", "second")
	check(2, "feature")
	git("-C", linked, "add", "new file")
	git("-C", linked, "commit", "-m", "second change")
	git("-C", linked, "cherry-pick", "feature")
	git("update-ref", "refs/remotes/origin/main", "main")
	check(1)
	git("commit", "-am", "remaining changes")
	check(0, "feature")
	git("-C", linked, "cherry-pick", "feature")
	git("update-ref", "refs/remotes/origin/main", "main")
	check(0)
	git("-C", linked, "revert", "--no-edit", "HEAD")
	git("-C", linked, "revert", "--no-edit", "HEAD~2")
	git("update-ref", "refs/remotes/origin/main", "main")
	check(0, "feature")
	write(linked, "work", "unrelated replacement")
	git("-C", linked, "add", "work")
	git("-C", linked, "commit", "-m", "reuse reverted path")
	git("update-ref", "refs/remotes/origin/main", "main")
	check(0, "feature")
	git("switch", "--detach")
	git("commit", "--allow-empty", "-m", "detached")
	if w := inspectWorkspace(common, "main"); !w.Checked || len(w.Pending) != 2 {
		t.Fatalf("missed detached work: %+v", w)
	}
}
