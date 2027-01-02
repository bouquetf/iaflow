package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func missionStart() dashEvent {
	return dashEvent{Version: 1, Type: "cycle.started", RunID: "demo", EventID: "start", Story: "A", Cycle: "001", Revision: "head", Planned: 1,
		Mission: &dashMission{Type: "implementation", Scope: "one action", Expected: "one result"}}
}

func missionEnd(status string, done, total int) dashEvent {
	return dashEvent{Version: 1, Type: "session.completed", RunID: "demo", EventID: "end", Story: "A", Cycle: "001", Revision: "head", Evidence: "check.txt",
		Result: &dashResult{After: "start", Status: status, Completed: &done, Planned: &total}}
}

func TestMissionCheckedCommand(t *testing.T) {
	root := project(t)
	dir, err := dashDir(root)
	must(t, err)
	send := func(op string, e dashEvent) error {
		b, err := json.Marshal(e)
		must(t, err)
		return dashboardCommand(root, []string{op}, bytes.NewReader(b))
	}
	start := missionStart()
	end := missionEnd("completed", 1, 1)
	must(t, send("capabilities", start))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("capability probe created state")
	}
	if send("complete", start) == nil {
		t.Fatal("complete accepted a start")
	}
	must(t, send("record", start))
	for _, op := range []string{"record", "complete"} {
		for _, change := range []func(*dashEvent){
			func(e *dashEvent) { e.Result = nil },
			func(e *dashEvent) { e.Result.After = "stale" },
			func(e *dashEvent) { e.Revision = "old" },
			func(e *dashEvent) { e.Story = "wrong" },
			func(e *dashEvent) { e.Cycle = "002" },
			func(e *dashEvent) { e.RunID = "other" },
			func(e *dashEvent) { e.Evidence = " " },
			func(e *dashEvent) { e.Result.Planned = nil },
			func(e *dashEvent) { e.Result.Completed = nil },
			func(e *dashEvent) { *e.Result.Completed = 0 },
			func(e *dashEvent) { e.Result.Status = "partial" },
			func(e *dashEvent) { e.Result.Status = "invalid" },
			func(e *dashEvent) { e.Result.Remaining = "still open" },
		} {
			bad := missionEnd("completed", 1, 1)
			change(&bad)
			if send(op, bad) == nil {
				t.Fatalf("%s accepted %+v", op, bad)
			}
		}
	}
	must(t, send("complete", end))
	must(t, send("record", end))
	end.Evidence = "conflicting"
	if send("complete", end) == nil {
		t.Fatal("accepted conflicting retry")
	}
	events, _, err := dashRead(dir)
	must(t, err)
	if len(events) != 2 {
		t.Fatal("expected one effect")
	}
	d := dashboard{dir: dir}
	snap, err := d.snapshot(time.Now())
	must(t, err)
	s := snap.Stories[0]
	if s.Session != "completed" || s.Completed != 1 || s.Planned != 1 || s.Result.Status != "completed" || s.Integration != "unknown" || s.Verdict != "" && s.Verdict != "unknown" {
		t.Fatal(s)
	}
	data, err := json.Marshal(s)
	must(t, err)
	if !bytes.Contains(data, []byte(`"Result":{"status":"completed"`)) {
		t.Fatal(string(data))
	}
	var report strings.Builder
	must(t, d.report(nil, &report))
	if !strings.Contains(report.String(), "tasks 1 of 1") || !strings.Contains(report.String(), `Mission result "completed"`) {
		t.Fatal(report.String())
	}
}

func TestMissionZeroAndOpenResults(t *testing.T) {
	for _, status := range []string{"completed", "partial", "suspended", "cancelled", "failed", "superseded", "transferred"} {
		t.Run(status, func(t *testing.T) {
			d := dashboard{dir: t.TempDir()}
			start := missionStart()
			start.Planned = 2
			end := missionEnd(status, 1, 2)
			if status == "completed" {
				start.Planned = 0
				end = missionEnd(status, 0, 0)
			}
			must(t, d.record(start))
			if status != "cancelled" && d.record(end) == nil {
				t.Fatal("accepted missing taskFree or incomplete handoff")
			}
			r := end.Result
			switch status {
			case "completed":
				r.TaskFree = true
			case "cancelled":
			default:
				r.Owner, r.Remaining, r.Resume = "team", "second action", "tests available"
			}
			if status == "transferred" || status == "superseded" {
				next := missionStart()
				next.RunID, next.Story, next.EventID = "other", "B", "begin"
				r.Destination = &dashDestination{RunID: next.RunID, Story: next.Story, Cycle: next.Cycle, Revision: "wrong", Start: next.EventID}
				if d.record(end) == nil {
					t.Fatal("missing destination")
				}
				must(t, d.record(next))
				if d.record(end) == nil {
					t.Fatal("wrong revision")
				}
				r.Destination.Revision = next.Revision
			}
			must(t, d.record(end))
			events, _, err := dashRead(d.dir)
			must(t, err)
			stories, err := replayJournal(events, len(events))
			must(t, err)
			for _, s := range stories {
				if s.Story != "A" {
					continue
				}
				if s.Result.Status != status || s.Completed != *r.Completed || s.Planned != *r.Planned || s.Integration != "unknown" || s.Result.Completed == nil || s.Result.Planned == nil {
					t.Fatal(s)
				}
			}
		})
	}
}

func TestMissionWaitDecisionAndRevision(t *testing.T) {
	for _, kind := range []string{"decision.requested", "phase.changed", "revision.changed"} {
		d := dashboard{dir: t.TempDir()}
		start := missionStart()
		start.Planned = 2
		must(t, d.record(start))
		change := start
		change.Type, change.EventID, change.Mission = kind, "checkpoint", nil
		switch kind {
		case "decision.requested":
			change.Question, change.DecisionID, change.Options = "Proceed?", "Q", []string{"yes", "no"}
		case "phase.changed":
			change.Phase = "wait.external"
		case "revision.changed":
			change.Revision = "new"
		}
		must(t, d.record(change))
		end := missionEnd("completed", 2, 2)
		end.Result.After = "checkpoint"
		if d.record(end) == nil {
			t.Fatal("closed across " + kind)
		}
		if kind == "phase.changed" {
			partial := missionEnd("partial", 1, 2)
			partial.Result.After, partial.Result.Owner, partial.Result.Resume, partial.Result.Remaining = "checkpoint", "ops", "service ready", "verify"
			must(t, d.record(partial))
			snap, err := d.snapshot(time.Now())
			must(t, err)
			if snap.Stories[0].Wait == nil || snap.Stories[0].Completed != 1 {
				t.Fatal("lost wait")
			}
		}
	}
}

func TestMissionConcurrentRevision(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := missionStart()
	must(t, d.record(start))
	change := start
	change.Type, change.EventID, change.Revision, change.Mission = "revision.changed", "change", "next", nil
	results := make(chan error, 2)
	for _, event := range []dashEvent{change, missionEnd("completed", 1, 1)} {
		go func() { results <- d.record(event) }()
	}
	if (<-results == nil) == (<-results == nil) {
		t.Fatal("expected exactly one accepted writer")
	}
	events, _, err := dashRead(d.dir)
	must(t, err)
	if len(events) != 2 {
		t.Fatal(events)
	}
}

func TestMissionAtomicFollowup(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := missionStart()
	must(t, d.record(start))
	x := followupRequest{RunID: "demo", Story: "A", Cycle: "001", Revision: "head", After: "start", EventID: "move", NextStory: "B", NextCycle: "001", Evidence: "check", Actor: "lead", Message: "handoff"}
	send := func() error { b, err := json.Marshal(x); must(t, err); return d.followup(bytes.NewReader(b)) }
	if send() == nil {
		t.Fatal("legacy bypass")
	}
	x.Result = missionEnd("transferred", 0, 1).Result
	x.Result.Remaining, x.Result.Owner, x.Result.Resume = "one", "team", "begin"
	x.Result.Destination = &dashDestination{RunID: "demo", Story: "B", Cycle: "001", Revision: "head", Start: "move/followup"}
	x.NextMission = &dashMission{Type: "planning", Scope: "plan"}
	if send() == nil {
		t.Fatal("invalid destination")
	}
	events, _, err := dashRead(d.dir)
	must(t, err)
	if len(events) != 1 {
		t.Fatal("partial effects")
	}
	x.NextMission.Expected = "plan.md"
	must(t, send())
	must(t, send())
	x.NextMission.Expected = "changed"
	if send() == nil {
		t.Fatal("conflicting destination retry")
	}
	events, _, err = dashRead(d.dir)
	must(t, err)
	if len(events) != 3 || events[1].Result.Status != "transferred" || events[2].Mission.Expected != "plan.md" {
		t.Fatal(events)
	}
}

func TestMissionNoImplicitReset(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := missionStart()
	start.Completed, start.Planned = 1, 2
	must(t, d.record(start))
	e := start
	e.Mission, e.EventID, e.Type, e.Completed, e.Planned = nil, "empty", "task.updated", 0, 0
	if d.record(e) == nil {
		t.Fatal("empty task update discarded progress")
	}
	zero := missionEnd("completed", 0, 0)
	zero.Result.TaskFree = true
	if d.record(zero) == nil {
		t.Fatal("task-free close discarded progress")
	}
	e.EventID, e.Type, e.Question, e.DecisionID, e.Options = "ask", "decision.requested", "Proceed?", "choice", []string{"yes"}
	must(t, d.record(e))
	reply := dashEvent{Version: 1, RunID: "demo", Cycle: "001", Story: "A", Revision: "head", EventID: "answer", Type: "decision.recorded", CausationID: "ask", Option: "yes", DecisionID: "choice", NextCycle: "002"}
	if d.record(reply) == nil {
		t.Fatal("skipped result via nextCycle")
	}
	reply.NextCycle = ""
	must(t, d.record(reply))
	end := missionEnd("completed", 2, 2)
	end.Result.After = "answer"
	must(t, d.record(end))
	start.Cycle, start.EventID = "002", "next"
	must(t, d.record(start))
}

func TestMissionCurrentDestination(t *testing.T) {
	for _, change := range []string{"revision.changed", "session.completed", "session.stopped", "after-transfer"} {
		d := dashboard{dir: t.TempDir()}
		must(t, d.record(missionStart()))
		dest := missionStart()
		dest.RunID, dest.Story, dest.EventID = "another", "B", "begin"
		must(t, d.record(dest))
		transfer := missionEnd("transferred", 0, 1)
		transfer.Result.Destination = &dashDestination{RunID: dest.RunID, Story: dest.Story, Start: "begin", Cycle: "001", Revision: "head"}
		transfer.Result.Remaining, transfer.Result.Owner, transfer.Result.Resume = "task", "team", "begin"
		next := dest
		next.Mission, next.EventID, next.Type = nil, "later", change
		switch change {
		case "revision.changed":
			next.Revision = "new"
		case "session.completed":
			next.Planned = 0
			next.Result = missionEnd("completed", 1, 1).Result
			next.Result.After, next.Evidence = "begin", "done"
		case "after-transfer":
			must(t, d.record(transfer))
			next.Type, next.Revision = "revision.changed", "new"
		}
		must(t, d.record(next))
		if change == "after-transfer" {
			must(t, d.record(transfer))
			_, err := d.snapshot(time.Now())
			must(t, err)
		} else if d.record(transfer) == nil {
			t.Fatal("accepted stale destination", change)
		}
	}
}

func TestReportRetryAcrossLocales(t *testing.T) {
	d := dashboard{dir: t.TempDir(), language: "fr"}
	e := missionStart()
	e.Mission, e.Revision = nil, strings.Repeat("a", 40)
	must(t, d.record(e))
	e.Type, e.EventID, e.CI, e.Base, e.PullRequest, e.TargetBranch = "delivery.updated", "ci", "SUCCESS", strings.Repeat("b", 40), "9", "main"
	must(t, d.record(e))
	e.Type, e.EventID, e.CI, e.Phase, e.CausationID, e.Verdict = "report.available", "report", "", coveragePhase, "ci", "GO"
	e.Evidence, e.Message = "test", "ready"
	must(t, d.record(e))
	d.language = "en"
	must(t, d.record(e))
	events, _, err := dashRead(d.dir)
	must(t, err)
	if len(events) != 4 || !strings.Contains(events[3].Question, "couverture") {
		t.Fatal("rewrote prompt")
	}
}

func TestMissionLegacyReplay(t *testing.T) {
	for _, tc := range []struct {
		counts      string
		done, total int
		warn        bool
	}{
		{`,"completed":1,"planned":2`, 1, 2, false},
		{`,"completed":2,"planned":2`, 2, 2, false},
		{`,"completed":3,"planned":3`, 3, 3, true},
		{`,"planned":2`, 1, 2, true}, {"", 1, 2, true}, {`,"completed":0,"planned":0`, 1, 2, true},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, dashLogName("demo"))
		raw := fmt.Sprintf(`{"version":1,"sequence":1,"type":"cycle.started","runId":"demo","eventId":"first","story":"A","cycle":"001","revision":"rev","timestamp":"2026-01-01T10:00:00Z","completed":1,"planned":2}
{"version":1,"sequence":2,"type":"session.completed","runId":"demo","eventId":"last","story":"A","cycle":"001","revision":"rev","timestamp":"2026-01-01T11:00:00Z"%s}
`, tc.counts)
		must(t, os.WriteFile(path, []byte(raw), 0600))
		d := dashboard{dir: dir}
		for range 2 {
			snap, err := d.snapshot(time.Now())
			must(t, err)
			s := snap.Stories[0]
			if s.Result != nil || s.Completed != tc.done || s.Planned != tc.total || (s.BalanceWarning != "") != tc.warn {
				t.Fatal(tc, s)
			}
			var report strings.Builder
			must(t, d.report(nil, &report))
			if !strings.Contains(report.String(), fmt.Sprintf("tasks %d of %d", tc.done, tc.total)) || strings.Contains(report.String(), "Balance warning") != tc.warn {
				t.Fatal(report.String())
			}
		}
		b, err := os.ReadFile(path)
		must(t, err)
		if string(b) != raw {
			t.Fatal("rewrote legacy history")
		}
	}
}
