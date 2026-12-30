package main

import (
	"fmt"
	"testing"
	"time"
)

func cycleEvents() []dashEvent {
	events := []dashEvent{
		{Type: "cycle.started", Branch: "work", Phase: "building", Planned: 3},
		{Type: "validation.recorded", Verdict: "NO GO", Evidence: "review.md"},
		{Type: "decision.requested", DecisionID: "choice", Question: "Next step?", Options: []string{"test", "stop"}, Recommendation: "test"},
		{Type: "decision.recorded", DecisionID: "choice", CausationID: "e3", Option: "test", NextCycle: "002"},
		{Type: "launch.failed", Message: "runner unavailable"},
		{Type: "cycle.started", Phase: "reviewing"},
	}
	for i := range events {
		e := &events[i]
		e.RunID, e.Story, e.Cycle, e.Revision = "demo", "A", "001", "abc1234"
		e.Version, e.Sequence, e.EventID = 1, i+1, fmt.Sprintf("e%d", i+1)
		e.Timestamp = time.Unix(int64(i), 0)
	}
	events[5].Cycle, events[5].Revision = "002", "def5678"
	return events
}

func TestReplayDashboardDecisionAndRetry(t *testing.T) {
	events := cycleEvents()
	for i, session := range []string{"running", "running", "waiting", "pending launch", "launch failed", "running"} {
		stories, err := replayDashboard(events[:i+1])
		if err != nil {
			t.Fatal(err)
		}
		s := stories[0]
		if s.Session != session || (s.Decision != nil) != (i == 2) || (s.NextCycle != "") != (i == 3 || i == 4) || len(s.History) != i+1 {
			t.Fatalf("step %d: %+v", i, s)
		}
		if i >= 1 && (s.Verdict != "NO GO" || s.VerdictCycle != "001" || s.VerdictRevision != "abc1234" || s.VerdictEvidence != "review.md" || (i == 5 && s.Evidence != "")) {
			t.Fatalf("lost verdict: %+v", s)
		}
		if i == 5 && (s.Phase != "reviewing" || s.Cycle != "002" || s.Branch != "work" || s.Planned != 0) {
			t.Fatalf("wrong cycle: %+v", s)
		}
	}
}

func TestReplayDashboardRejectInvalid(t *testing.T) {
	for name, edit := range map[string]func([]dashEvent){
		"missing start":  func(e []dashEvent) { e[0].Type = "session.resumed" },
		"gap":            func(e []dashEvent) { e[1].Sequence++ },
		"duplicate":      func(e []dashEvent) { e[3].EventID = "e2" },
		"wrong cycle":    func(e []dashEvent) { e[3].Cycle = "002" },
		"wrong request":  func(e []dashEvent) { e[3].CausationID = "e2" },
		"wrong decision": func(e []dashEvent) { e[3].DecisionID = "old" },
		"wrong revision": func(e []dashEvent) { e[3].Revision = "new" },
		"wrong option":   func(e []dashEvent) { e[3].Option = "publish" },
		"another answer": func(e []dashEvent) {
			e[4].Type = "decision.recorded"
			e[4].DecisionID = "choice"
			e[4].CausationID = "e3"
			e[4].Option = "stop"
		},
		"unknown":       func(e []dashEvent) { e[4].Type = "release" },
		"wrong launch":  func(e []dashEvent) { e[5].Cycle = "003" },
		"reuse cycle":   func(e []dashEvent) { e[3].NextCycle = "001" },
		"bad verdict":   func(e []dashEvent) { e[1].Verdict = "passed process" },
		"task overflow": func(e []dashEvent) { e[1].Type = "task.updated"; e[1].Completed = 4; e[1].Planned = 3 },
	} {
		t.Run(name, func(t *testing.T) {
			e := cycleEvents()
			edit(e)
			if _, err := replayDashboard(e); err == nil {
				t.Fatal("invalid transition accepted")
			}
		})
	}
}

func TestReplayDashboardIsolation(t *testing.T) {
	a := cycleEvents()
	b := cycleEvents()[0]
	b.RunID = "another"
	c := b
	c.Story = "B"
	c.EventID = "b"
	c.Sequence = 2
	d := c
	d.Type = "delivery.updated"
	d.CI = "passed"
	d.Integration = "merged"
	d.Deployment = "failed"
	d.Sequence = 3
	d.EventID = "delivery"
	s, err := replayDashboard([]dashEvent{a[0], b, c, a[1], d})
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 3 || s[0].Verdict != "NO GO" || s[1].Verdict != "unknown" || s[2].CI != "unknown" || s[2].LastCI == nil || s[2].LastCI.CI != "passed" || s[2].Integration != "merged" || s[2].Deployment != "failed" || s[2].Verdict != "unknown" || s[1].Deployment != "unknown" {
		t.Fatalf("mixed states: %+v", s)
	}
}

func TestReplayDashboardRevisionChange(t *testing.T) {
	events := cycleEvents()
	answer := events[3]
	events[3] = dashEvent{Version: 1, Type: "revision.changed", RunID: "demo", Story: "A", EventID: "e4", Sequence: 4, Timestamp: time.Unix(4, 0), Cycle: "001", Revision: "new"}
	stories, err := replayDashboard(events[:4])
	if err != nil {
		t.Fatal(err)
	}
	s := stories[0]
	if s.Session != "running" || s.Decision != nil || s.Revision != "new" || s.Evidence != "" || s.VerdictEvidence != "review.md" || s.VerdictRevision != "abc1234" {
		t.Fatalf("revision failed: %+v", s)
	}
	answer.Sequence, answer.EventID, answer.Revision = 5, "e5", "new"
	if _, err := replayDashboard(append(events[:4], answer)); err == nil {
		t.Fatal("obsolete response accepted after revision change")
	}
}

func TestReplayDashboardInterruptedDecision(t *testing.T) {
	events := cycleEvents()[:3]
	for i, typ := range []string{"session.failed", "session.resumed", "decision.recorded", "phase.changed", "task.updated", "session.completed", "delivery.updated"} {
		e := dashEvent{Version: 1, Type: typ, RunID: "demo", Story: "A", EventID: fmt.Sprintf("a%d", i), Sequence: 4 + i, Timestamp: time.Unix(int64(4+i), 0), Cycle: "001", Revision: "abc1234"}
		switch typ {
		case "decision.recorded":
			e.DecisionID = "choice"
			e.CausationID = "e3"
			e.Option = "test"
		case "phase.changed":
			e.Phase = "review"
		case "task.updated":
			e.Planned = 3
			e.Completed = 3
		case "delivery.updated":
			e.CI = "passed"
		}
		events = append(events, e)
		stories, err := replayDashboard(events)
		if err != nil {
			t.Fatal(err)
		}
		s := stories[0]
		if (i < 2) != (s.Decision != nil) || (i == 1 && s.Session != "waiting") || (i >= 5 && (s.Session != "completed" || s.Completed != 3 || s.Verdict != "NO GO")) {
			t.Fatalf("state after %s: %+v", typ, s)
		}
	}
}
