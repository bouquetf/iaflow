package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDashboardCommands(t *testing.T) {
	r := project(t)
	dir, err := dashDir(r)
	must(t, err)
	runDash := func(data string, args ...string) error { return dashboardCommand(r, args, strings.NewReader(data)) }
	must(t, runDash("", "status", "--json"))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("read-only command initialized storage")
	}
	const start = `{"version":1,"eventId":"first","runId":"test","cycle":"001","story":"A","revision":"123","type":"cycle.started"}`
	for _, bad := range []string{start + start, "{}", strings.Replace(start, "version", "typo", 1)} {
		if runDash(bad, "record") == nil {
			t.Fatal("accepted invalid input")
		}
	}
	must(t, runDash(start, "record"))
	must(t, runDash(start, "record"))
	must(t, runDash("", "rebuild"))
	events, _, err := dashRead(dir)
	must(t, err)
	if len(events) != 1 {
		t.Fatal("duplicate replay")
	}
	for _, file := range []string{"index.html", "snapshot.js"} {
		b, err := os.ReadFile(filepath.Join(dir, file))
		must(t, err)
		if !strings.Contains(string(b), "first") {
			t.Fatal("missing event in " + file)
		}
	}
	d := dashboard{dir: dir, dashboardConfig: dashboardConfig{Health: 300, Idle: 15, Refresh: 5}}
	now := events[0].Timestamp
	check := func(at time.Time, want string) {
		s, err := d.snapshot(at)
		must(t, err)
		if s.Stories[0].Session != want {
			t.Fatalf("expected %s, got %+v", want, s)
		}
	}
	check(now, "running")
	check(now.Add(15*time.Minute), "idle")
	tick := func(token string, at time.Time, claim, want bool) {
		ok, err := d.tick(token, at, claim)
		must(t, err)
		if ok != want {
			t.Fatal("wrong lease state")
		}
	}
	tick("one", now, true, true)
	tick("two", now, true, false)
	tick("two", now.Add(11*time.Minute), true, true)
	tick("one", now, false, false)
	must(t, d.release("one"))
	tick("two", now, false, true)
	must(t, runDash("", "stop"))
	tick("two", now, false, false)
	check(now, "running")
	report := events[0]
	report.Type, report.EventID, report.Sequence, report.Evidence = "report.available", "report", 0, "docs/check.md"
	must(t, d.record(report))
	report.Type, report.EventID, report.Evidence = "session.completed", "finish", ""
	must(t, d.record(report))
	result, err := d.snapshot(now)
	must(t, err)
	if len(result.Alerts) != 1 || !strings.Contains(result.Alerts[0], "docs/check.md") {
		t.Fatal("report alert lost on completion")
	}
}

func TestDashboardConfig(t *testing.T) {
	r := project(t)
	must(t, r.MkdirAll(".iaflow", 0700))
	config := "project:\n  name: test\n  language: en\n  default_branch: main\ndeployment:\n  approval: required\n  trigger: after-merge\n"
	for _, extra := range []string{"", "dashboard:\n  enabled: true\n  refreshSeconds: 2\n", "dashboard:\n  enabled: false\n"} {
		must(t, r.WriteFile(projectPath, []byte(config+extra), 0600))
		_, err := projectSettings(r, false)
		must(t, err)
	}
	must(t, dashboardCommand(r, nil, nil))
	dir, err := dashDir(r)
	must(t, err)
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("disabled dashboard wrote files")
	}
	for _, bad := range []string{"refreshSeconds: -1", "bogus: true"} {
		must(t, r.WriteFile(projectPath, []byte(config+"dashboard:\n  "+bad), 0600))
		if _, err := projectSettings(r, false); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
}
