package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportShowsNextCycle(t *testing.T) {
	stories, err := replayDashboard(cycleEvents()[:4])
	must(t, err)
	var out strings.Builder
	stories[0].writeReport(&out)
	if !strings.Contains(out.String(), "Next cycle \"002\"") || strings.Contains(out.String(), "Pending question") {
		t.Fatal(out.String())
	}
}

func TestReportReconciliationScope(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	events := cycleEvents()
	start, question := events[0], events[2]
	start.DependsOn = []string{"planning"}
	question.Sequence = 2
	other := missionStart()
	other.Story, other.Sequence, other.Timestamp = "planning", 3, events[3].Timestamp
	end := missionEnd("partial", 0, 1)
	end.Story, end.Sequence, end.Timestamp = other.Story, 4, events[4].Timestamp
	end.Result.Remaining, end.Result.Owner, end.Result.Resume = "private task", "private owner", "private signal"
	for _, e := range []dashEvent{start, question, other, end} {
		must(t, dashAppend(d.dir, e, func([]dashEvent) error { return nil }))
	}
	var out strings.Builder
	must(t, d.report([]string{"--run", "demo", "--story", "A"}, &out))
	for _, want := range []string{
		"Reconciliation across all journal stories",
		"1970-01-01T00:00:00Z to 1970-01-01T00:00:04Z", "Stories 2 / session closures 1 / justified partial outcomes 1",
		"Current unresolved gaps 1 / legacy balance recurrences 0", `Pending question "e3" / "Next step?"`, `Dependency "planning"`,
		`Gap "decision" / class "human" / owner "requester" / evidence "e3"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "private ") || strings.Contains(out.String(), end.Evidence) || strings.Count(out.String(), "## Story summary") != 1 {
		t.Fatal("filter exposed another story", out.String())
	}
	out.Reset()
	must(t, os.WriteFile(filepath.Join(d.dir, "corrections.jsonl"), []byte("{"), 0600))
	if err := d.report(nil, &out); err == nil || out.Len() != 0 {
		t.Fatal("reported a balance despite an interrupted correction", err, out.String())
	}
}

func TestReportReconciliationDetails(t *testing.T) {
	s := dashStory{
		Integration: "verified", Completed: 1, Planned: 2,
		DependsOn: []string{"plan"},
		Wait:      &dashEvent{Phase: "wait.dependency", Actor: "QA", Message: "Await tests", DependsOn: []string{"plan", "tests"}},
		LinkedDependencies: map[string]dashLink{
			"plan": {RunID: "previous", Story: "plan", Cycle: "001", Revision: "abc"},
		},
		Corrections: []string{"link-1"},
		Gaps:        []dashGap{{Code: "missing", Class: "investigation", Owner: "QA", Evidence: "event\n# Unsafe", Next: "Check source", Dependency: "tests"}},
	}
	var out strings.Builder
	s.writeReport(&out)
	for _, want := range []string{
		`tasks 1 of 2 / integration "verified"`, `Waiting "wait.dependency" / owner "QA" / resume "Await tests"`,
		`Dependency "plan" / run "previous" / story "plan" / cycle "001" / revision "abc"`,
		`Dependency "tests"`, `Active correction "link-1"`,
		`Gap "missing" / class "investigation" / owner "QA" / evidence "event\n# Unsafe" / next "Check source" / dependency "tests"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	if strings.Count(out.String(), `Dependency "plan"`) != 1 || strings.Contains(out.String(), "\n# Unsafe") || strings.Contains(out.String(), "tasks 2 of 2") {
		t.Fatal(out.String())
	}
}

func TestReportMissionBalance(t *testing.T) {
	one, two := 1, 2
	r := &dashResult{
		Status: "transferred", After: "progress", Completed: &one, Planned: &two,
		Remaining: "Inspect cart", Owner: "Ops", Resume: "CI passes",
		Destination: &dashDestination{RunID: "next", Story: "B", Cycle: "002", Revision: "abc", Start: "start"},
	}
	s := dashStory{
		Mission: &dashMission{Type: "planning", Scope: "Cart\n# Unsafe", Expected: "Plan v2"},
		Cycle:   "001", Revision: "def", Session: "completed", Result: r, Completed: one, Planned: two, Integration: "verified",
		History: []dashEvent{
			{Type: "session.completed", Result: r, Cycle: "001", Revision: "def", Evidence: "plan.md"},
			{Type: "delivery.updated", Evidence: "later.md"},
		},
	}
	var out strings.Builder
	s.writeReport(&out)
	for _, want := range []string{
		`Session "completed"`, "tasks 1 of 2", `integration "verified"`, `Mission "planning" / scope "Cart\n# Unsafe" / expected "Plan v2"`,
		`Mission result "transferred" / after "progress" / evidence "plan.md"`,
		`Remaining "Inspect cart" / owner "Ops" / resume "CI passes"`,
		`Destination "next" / story "B" / cycle "002" / revision "abc" / start "start"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	zero := 0
	s.Result = &dashResult{Status: "completed", After: "start", TaskFree: true, Completed: &zero, Planned: &zero}
	s.Completed, s.Planned, s.History[0].Result = 0, 0, s.Result
	out.Reset()
	s.writeReport(&out)
	if !strings.Contains(out.String(), "tasks 0 of 0 (task-free)") {
		t.Fatal(out.String())
	}
	s.Result, s.Mission, s.History, s.BalanceWarning = nil, nil, nil, "Ambiguous legacy closure"
	out.Reset()
	s.writeReport(&out)
	if !strings.Contains(out.String(), "tasks unknown") || !strings.Contains(out.String(), s.BalanceWarning) || strings.Contains(out.String(), "task-free") {
		t.Fatal(out.String())
	}
}

func TestReportScopedTasks(t *testing.T) {
	inventory := &dashInventory{Tasks: []dashInventoryTask{
		{ID: "design", Label: "Plan", Status: "done"},
		{ID: "code", Label: "Build", Status: "done"},
		{ID: "test", Label: "Tests", Status: "done"},
		{ID: "review", Label: "Check\n# Header", Status: "deferred", Reason: "Await CI"},
		{ID: "deploy", Label: "Publish", Status: "blocked"},
	}}
	s := dashStory{
		Inventory: inventory, Dispositions: map[string]int{"deferred": 1}, Completed: 3, Planned: 5,
		Wait:    &dashEvent{Phase: "wait.external", Actor: "QA", Message: "Check status"},
		History: []dashEvent{{Type: "task.updated", Inventory: inventory}},
	}
	var out strings.Builder
	s.writeReport(&out)
	for _, want := range []string{
		"tasks 3 of 5", "Progress 3 of 5", `Waiting "wait.external"`, "Dispositions / deferred 1",
		`Task "review" / "Check\n# Header" / deferred / reason "Await CI"`, `Task "deploy" / "Publish" / blocked`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "\n# Header") || strings.Contains(out.String(), "5 of 5") {
		t.Fatal(out.String())
	}
	s.Inventory = &dashInventory{Tasks: []dashInventoryTask{
		{ID: "a", Label: "Check", Status: "transferred", Reason: "New owner", Transfer: &dashTaskTarget{Story: "QA", Cycle: "002", ID: "b"}},
		{ID: "c", Label: "Release", Status: "cancelled", Reason: "Scope changed"},
		{ID: "d", Label: "Owner", Status: "decision"},
	}}
	s.Completed, s.Planned = 0, 3
	s.Dispositions = map[string]int{"transferred": 1, "cancelled": 1}
	s.Wait, s.Decision = nil, &dashEvent{EventID: "ask", Question: "Next?"}
	out.Reset()
	s.writeReport(&out)
	for _, want := range []string{
		"tasks 0 of 3", "Progress 3 of 5", "Dispositions / transferred 1 / cancelled 1",
		`transferred / reason "New owner" / destination "QA" / cycle "002" / task "b"`, `Pending question "ask" / "Next?"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
}

func TestDashboardReport(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	events := cycleEvents()
	task := events[0]
	task.Type, task.EventID, task.Sequence = "task.updated", "progress", 3
	task.Completed, task.Actor, task.Message = 1, "builder", "Fix\n# Injected header"
	other := events[0]
	other.Story, other.EventID, other.Sequence = "secret-story", "private", 4
	another := events[0]
	another.RunID = "secret-run"
	for _, e := range []dashEvent{events[0], events[1], task, other, another} {
		must(t, dashAppend(d.dir, e, func([]dashEvent) error { return nil }))
	}
	var out strings.Builder
	must(t, d.report([]string{"--story", "A", "--run", "demo"}, &out))
	for _, want := range []string{"Story summary", "Task receipts", "Progress 1 of 3", "builder", "Validation summary", "NO GO", "review.md", "Pull request draft", "abc1234", "e2"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	for _, unwanted := range []string{"secret-", "\n# Injected", "approved"} {
		if strings.Contains(out.String(), unwanted) {
			t.Fatal(out.String())
		}
	}
	next := events[0]
	next.Sequence, next.EventID, next.Type, next.Revision = 5, "new", "revision.changed", "def5678"
	must(t, dashAppend(d.dir, next, func([]dashEvent) error { return nil }))
	out.Reset()
	must(t, d.report([]string{"--run", "demo", "--story", "A"}, &out))
	history, draft, ok := strings.Cut(out.String(), "### Pull request draft")
	if !ok || !strings.Contains(history, "NO GO") || strings.Contains(draft, "NO GO") || strings.Contains(draft, "Injected") || !strings.Contains(draft, "No validation recorded") {
		t.Fatal(out.String())
	}
	out.Reset()
	must(t, d.report([]string{"--run", "secret-run"}, &out))
	if strings.Contains(out.String(), "GO") || !strings.Contains(out.String(), "No matching events recorded.") {
		t.Fatal(out.String())
	}
	for _, args := range [][]string{{"--story", "missing"}, {"--run", ""}, {"--run"}, {"--other", "x"}, {"--run", "demo", "--run", "secret-run"}} {
		out.Reset()
		if d.report(args, &out) == nil || out.Len() != 0 {
			t.Fatalf("unsafe filter %q", args)
		}
	}
}
