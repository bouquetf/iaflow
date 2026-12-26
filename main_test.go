package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func project(t *testing.T) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(t.TempDir())
	must(t, err)
	t.Cleanup(func() { r.Close() })
	return r
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func catalog(t *testing.T) snapshot { s, e := readCatalog(); must(t, e); return s }
func check(t *testing.T, r *os.Root, name, want string) {
	t.Helper()
	got, e := read(r, name)
	must(t, e)
	if want == "" && got == nil {
		return
	}
	if got == nil || *got != want {
		t.Fatalf("unexpected contents of %s: %v", name, got)
	}
}

func TestLifecycle(t *testing.T) {
	r := project(t)
	call := func(args ...string) error { return run(r, args, catalog(t)) }
	must(t, call("init", "--dry-run"))
	check(t, r, lockPath, "")
	must(t, call("init"))
	if call("init") == nil {
		t.Fatal("second init succeeded")
	}
	must(t, call("doctor"))
	must(t, r.WriteFile("AGENTS.md", []byte("custom"), 0644))
	must(t, call("update"))
	check(t, r, "AGENTS.md", "custom")
	must(t, r.Remove("AGENTS.md"))
	if call("doctor") == nil {
		t.Fatal("missing file ignored")
	}
	must(t, call("update"))
	check(t, r, "AGENTS.md", "")
}

func TestExistingInstructions(t *testing.T) {
	r := project(t)
	must(t, r.WriteFile("AGENTS.md", []byte("local"), 0644))
	if run(r, []string{"init"}, catalog(t)) == nil {
		t.Fatal("overwriting existing file")
	}
	check(t, r, lockPath, "")
	check(t, r, names(catalog(t).Files)[0], "")
	must(t, run(r, []string{"init", "--skip-agents-md"}, catalog(t)))
	must(t, run(r, []string{"update"}, catalog(t)))
	check(t, r, "AGENTS.md", "local")
	s, e := load(r)
	must(t, e)
	if _, ok := s.Files["AGENTS.md"]; ok {
		t.Fatal("tracked excluded instructions")
	}
}

func TestThreeWay(t *testing.T) {
	r := project(t)
	old := catalog(t)
	old.Files["AGENTS.md"] = "start\na\nb\nc\nend\n"
	must(t, syncFiles(r, snapshot{}, old, false))
	local := "custom\na\nb\nc\nend\n"
	must(t, r.WriteFile("AGENTS.md", []byte(local), 0644))
	next := catalog(t)
	next.Version = "0.2.0"
	first := names(next.Files)[0]
	delete(next.Files, first)
	next.Files["AGENTS.md"] = "other\na\nb\nc\nend\n"
	if syncFiles(r, old, next, false) == nil {
		t.Fatal("expected conflict")
	}
	check(t, r, first, old.Files[first])
	check(t, r, "AGENTS.md", local)
	next.Files["AGENTS.md"] = "start\na\nb\nc\nnew\n"
	must(t, syncFiles(r, old, next, true))
	check(t, r, "AGENTS.md", local)
	must(t, syncFiles(r, old, next, false))
	check(t, r, "AGENTS.md", "custom\na\nb\nc\nnew\n")
	check(t, r, first, "")
	installed, e := load(r)
	must(t, e)
	if installed.Files["AGENTS.md"] != next.Files["AGENTS.md"] {
		t.Fatal("local edits leaked into base")
	}
}

func TestStaleBase(t *testing.T) {
	r := project(t)
	base := catalog(t)
	must(t, syncFiles(r, snapshot{}, base, false))
	stale := catalog(t)
	stale.Version = "older"
	next := catalog(t)
	next.Files["AGENTS.md"] = "replacement"
	if syncFiles(r, stale, next, false) == nil {
		t.Fatal("accepted stale base")
	}
	check(t, r, "AGENTS.md", base.Files["AGENTS.md"])
	if syncFiles(r, snapshot{}, next, false) == nil {
		t.Fatal("accepted concurrent initialization")
	}
}

func TestRollback(t *testing.T) {
	r := project(t)
	must(t, r.WriteFile("AGENTS.md.iaflow-tmp", []byte("busy"), 0644))
	s := catalog(t)
	if syncFiles(r, snapshot{}, s, false) == nil {
		t.Fatal("expected write error")
	}
	for name := range s.Files {
		check(t, r, name, "")
	}
	check(t, r, lockPath, "")
}

func TestInvalidPaths(t *testing.T) {
	r := project(t)
	for _, name := range []string{"../AGENTS.md", ".git/config", ".env", "src/a.go", "C:/AGENTS.md"} {
		if patch(&bytes.Buffer{}, r, catalog(t), []string{name}) == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	must(t, r.MkdirAll(".iaflow", 0755))
	must(t, r.WriteFile(lockPath, []byte(`{"schema":1,"version":"1","files":{"../a":"x"}}`), 0644))
	if _, e := load(r); e == nil {
		t.Fatal("accepted invalid lock")
	}
}

func TestLink(t *testing.T) {
	r := project(t)
	if err := os.Symlink(t.TempDir(), filepath.Join(r.Name(), ".agents")); err != nil {
		t.Skip(err)
	}
	for _, cmd := range []string{"init", "scan", "adopt", "compare"} {
		if run(r, []string{cmd}, catalog(t)) == nil {
			t.Fatalf("%s accepted symlink", cmd)
		}
	}
}

func TestContribution(t *testing.T) {
	r := project(t)
	s := catalog(t)
	must(t, syncFiles(r, snapshot{}, s, false))
	must(t, r.WriteFile("AGENTS.md", []byte("private"), 0644))
	name := names(s.Files)[0]
	change := s.Files[name] + "New idea.\n"
	must(t, r.WriteFile(name, []byte(change), 0644))
	var b bytes.Buffer
	must(t, patch(&b, r, s, []string{name}))
	if strings.Contains(b.String(), "private") || !strings.Contains(b.String(), "+New idea.") {
		t.Fatal(b.String())
	}
	target := project(t)
	dest := filepath.Join("catalog", name)
	must(t, target.MkdirAll(filepath.Dir(dest), 0755))
	must(t, target.WriteFile(dest, []byte(s.Files[name]), 0644))
	cmd := exec.Command("git", "apply", "-")
	cmd.Dir = target.Name()
	cmd.Stdin = &b
	if data, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(data))
	}
	check(t, target, dest, change)
}
