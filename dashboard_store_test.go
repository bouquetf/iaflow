package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDashStoreParallel(t *testing.T) {
	root := project(t)
	dir, err := dashDir(root)
	must(t, err)
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("lookup created state")
	}
	results := make(chan error, 4)
	validate := func(events []dashEvent) error { return nil }
	for i := range 4 {
		go func() {
			id := fmt.Sprint(i)
			event := dashEvent{RunID: "../run", EventID: id, Story: id}
			results <- dashLocked(dir, func() error {
				if err := dashAppend(dir, event, validate); err != nil {
					return err
				}
				return dashAppend(dir, event, validate)
			})
		}()
	}
	for range 4 {
		must(t, <-results)
	}
	events, warnings, err := dashRead(dir)
	must(t, err)
	if len(events) != 4 || len(warnings) != 0 {
		t.Fatal(events, warnings)
	}
	for i, e := range events {
		if e.Sequence != i+1 || e.Story != e.EventID || e.Timestamp.IsZero() {
			t.Fatal(e)
		}
	}
	conflict := events[0]
	conflict.Story = "different"
	if dashLocked(dir, func() error { return dashAppend(dir, conflict, validate) }) == nil {
		t.Fatal("accepted conflicting duplicate")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	must(t, err)
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	f, err := os.OpenFile(paths[0], os.O_APPEND|os.O_WRONLY, 0600)
	must(t, err)
	_, err = f.WriteString("{")
	must(t, err)
	must(t, f.Close())
	events, warnings, err = dashRead(dir)
	must(t, err)
	if len(events) != 4 || len(warnings) != 1 {
		t.Fatal("lost complete events or missing warning")
	}
	next := dashEvent{RunID: "../run", EventID: "5", Story: "5"}
	reject := errors.New("invalid")
	if err := dashLocked(dir, func() error { return dashAppend(dir, next, func([]dashEvent) error { return reject }) }); !errors.Is(err, reject) {
		t.Fatal(err)
	}
	must(t, dashLocked(dir, func() error { return dashAppend(dir, next, validate) }))
	events, warnings, err = dashRead(dir)
	must(t, err)
	if len(events) != 5 || events[4].Sequence != 5 || len(warnings) != 1 {
		t.Fatal(events, warnings)
	}
}

func TestDashStoreCrash(t *testing.T) {
	if dir := os.Getenv("IAFLOW_TEST_DASH_CRASH_DIR"); dir != "" {
		must(t, dashLocked(dir, func() error { os.Exit(23); return nil }))
		return
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestDashStoreCrash$")
	cmd.Env = append(os.Environ(), "IAFLOW_TEST_DASH_CRASH_DIR="+dir)
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 23 {
		t.Fatal(err)
	}
	must(t, dashLocked(dir, func() error { return nil }))
}

func TestDashStoreSymlink(t *testing.T) {
	r := project(t)
	if err := os.Symlink(t.TempDir(), filepath.Join(r.Name(), ".iaflow")); err != nil {
		t.Skip(err)
	}
	if _, err := dashDir(r); err == nil {
		t.Fatal("accepted symlink in state path")
	}
}

func TestDashStoreLinkedWorktrees(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip(err)
	}
	root := project(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root.Name()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	git("init", "-q")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "test")
	want, err := dashDir(root)
	must(t, err)
	for range 3 {
		dir := filepath.Join(t.TempDir(), "linked")
		git("worktree", "add", "--detach", "-q", dir)
		linked, err := os.OpenRoot(dir)
		must(t, err)
		got, err := dashDir(linked)
		must(t, linked.Close())
		must(t, err)
		if got != want {
			t.Fatalf("shared state %s, expected %s", got, want)
		}
	}
}
