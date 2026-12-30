package main

import (
	"strings"
	"testing"
	"time"
)

func TestDeliveryHeadsAfterCompletion(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	head, moved := strings.Repeat("a", 40), strings.Repeat("b", 40)
	record := func(e dashEvent) dashStory {
		t.Helper()
		e.Version, e.RunID, e.Story, e.Cycle, e.Revision = 1, "run", "A", "001", head
		must(t, d.record(e))
		snap, err := d.snapshot(time.Now())
		must(t, err)
		return snap.Stories[0]
	}
	record(dashEvent{Type: "cycle.started", EventID: "start"})
	record(dashEvent{Type: "session.completed", EventID: "end"})
	build := dashEvent{Type: "delivery.updated", EventID: "build", CI: "SUCCESS", Base: strings.Repeat("c", 40), PullRequest: "42"}
	if s := record(build); s.CI != "SUCCESS" || s.LocalSHA != "" || s.RemoteSHA != "" {
		t.Fatal("legacy CI lost or heads inferred")
	}
	s := record(dashEvent{Type: "delivery.updated", EventID: "local", LocalSHA: moved, RemoteSHA: head})
	if s.Session != "completed" || s.CI != "unknown" || s.CIFreshness != "stale" || s.CIAction != "reconcile-heads" || s.Review != nil || s.LastCI.EventID != "build" || s.RemoteSHA != head || s.LocalSHA != moved {
		t.Fatal(s)
	}
	s = record(dashEvent{Type: "delivery.updated", EventID: "back", LocalSHA: head})
	if s.CI != "unknown" || s.CIAction != "rerun-ci" {
		t.Fatal("old CI resurrected")
	}
	build.EventID, build.RemoteSHA = "remote", moved
	if s = record(build); s.CI != "unknown" || s.Review != nil || s.LastCI.EventID != "remote" {
		t.Fatal("simultaneous mismatch ignored")
	}
	build.EventID, build.RemoteSHA = "fresh", head
	if s = record(build); s.CI != "SUCCESS" || s.CIAction != "" || s.CIFreshness != "current" {
		t.Fatal("fresh CI not shown")
	}
	if s = record(dashEvent{Type: "delivery.updated", EventID: "lost", RemoteSHA: "unknown"}); s.CIAction != "verify-heads" || s.CI != "unknown" {
		t.Fatal("unknown head accepted")
	}
	var report strings.Builder
	must(t, d.report(nil, &report))
	if !strings.Contains(report.String(), "Active CI \"unknown\"") || !strings.Contains(report.String(), "Last CI \"stale\" / \"SUCCESS\"") {
		t.Fatal(report.String())
	}
}

func TestWaitRemainsVisible(t *testing.T) {
	for _, phase := range []string{"wait.external", "wait.dependency"} {
		d := dashboard{dir: t.TempDir(), dashboardConfig: dashboardConfig{Idle: 1}}
		e := cycleEvents()[0]
		must(t, d.record(e))
		e.Sequence = 0
		e.Type, e.EventID, e.Phase, e.Actor, e.Message = "phase.changed", "block", phase, "operations", "runner ready"
		must(t, d.record(e))
		snap, err := d.snapshot(time.Now())
		must(t, err)
		s := snap.Stories[0]
		if s.Wait == nil || s.Wait.Actor != "operations" || s.Wait.Message != "runner ready" || s.Decision != nil {
			t.Fatalf("missing wait or unexpected question: %+v", s)
		}
		if s.Session == "idle" || len(snap.Alerts) > 0 {
			t.Errorf("%s became idle", phase)
		}
		e.Type, e.EventID, e.Actor, e.Message = "task.updated", "parallel", "builder", "progress"
		must(t, d.record(e))
		snap, err = d.snapshot(time.Now())
		must(t, err)
		if w := snap.Stories[0].Wait; w == nil || w.Actor != "operations" {
			t.Fatal("parallel work overwrote the blocker")
		}
		e.Type, e.EventID, e.Phase = "phase.changed", "resume", "building"
		must(t, d.record(e))
		snap, err = d.snapshot(time.Now())
		must(t, err)
		if snap.Stories[0].Wait != nil || snap.Stories[0].Session != "idle" {
			t.Fatal("wait survived resumption")
		}
	}
}

func TestBaseMovementExpiresBuild(t *testing.T) {
	events := cycleEvents()[:3]
	events[1].Type, events[1].PullRequest, events[1].TargetBranch, events[1].CI, events[1].Base = "delivery.updated", "42", "main", "SUCCESS", strings.Repeat("b", 40)
	events[2].Type, events[2].TargetBranch, events[2].Base = "delivery.updated", "main", strings.Repeat("c", 40)
	stories, err := replayDashboard(events)
	must(t, err)
	if stories[0].CI != "unknown" || stories[0].Review != nil {
		t.Fatal("CI survived a target SHA change")
	}
}

func TestLastBuildIsHistoricalOnly(t *testing.T) {
	events := cycleEvents()
	for i := range events {
		events[i].Revision = strings.Repeat("a", 40)
	}
	events[2] = dashEvent{Version: 1, Type: "delivery.updated", CI: "SUCCESS", Base: strings.Repeat("b", 40), PullRequest: "42", TargetBranch: "main", Revision: events[0].Revision, RunID: "demo", Cycle: "001", Story: "A", EventID: "build", Sequence: 3, Timestamp: time.Now()}
	read := func(n int) dashStory {
		t.Helper()
		stories, err := replayDashboard(events[:n])
		must(t, err)
		return stories[0]
	}
	if s := read(3); s.CIFreshness != "current" || s.LastCI == nil || s.LastCI.EventID != "build" {
		t.Fatal(s)
	}
	events[2].Base = ""
	if s := read(3); s.CIFreshness != "unverified" || s.CI != "unknown" || s.LastCI.CI != "SUCCESS" {
		t.Fatal("legacy event with unknown target verified")
	}
	events[2].Base = strings.Repeat("b", 40)
	for _, change := range []dashEvent{
		{Type: "revision.changed", Revision: strings.Repeat("c", 40)},
		{Type: "delivery.updated", TargetBranch: "main", Base: strings.Repeat("c", 40)},
		{Type: "delivery.updated", TargetBranch: "other"},
		{Type: "delivery.updated", PullRequest: "43"},
		{Type: "delivery.updated", CI: "running"},
	} {
		e := events[3]
		if change.Revision == "" {
			change.Revision = e.Revision
		}
		change.Version, change.Sequence, change.Timestamp, change.EventID = e.Version, e.Sequence, e.Timestamp, e.EventID
		change.RunID, change.Cycle, change.Story = e.RunID, e.Cycle, e.Story
		events[3] = change
		s := read(4)
		if s.LastCI == nil || s.LastCI.Revision != events[0].Revision || s.CIFreshness != "stale" || s.CI == "SUCCESS" || s.Review != nil || s.VerdictAt == nil || !s.VerdictAt.Equal(events[1].Timestamp) {
			t.Fatalf("after %v: %+v", change, s)
		}
		events[3] = e
	}
}

func TestGroupedDecisionsRemainScoped(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	for _, story := range []string{"A", "B"} {
		for _, e := range cycleEvents()[:3] {
			e.Sequence, e.Story, e.EventID = 0, story, story+e.EventID
			if e.Type == "decision.requested" {
				e.DecisionGroup = "owners"
			}
			must(t, d.record(e))
		}
	}
	reply := cycleEvents()[3]
	reply.Sequence, reply.CausationID, reply.NextCycle = 0, "Be3", ""
	if d.record(reply) == nil {
		t.Fatal("reply crossed story boundary")
	}
	reply.CausationID = "Ae3"
	must(t, d.record(reply))
	snap, err := d.snapshot(time.Now())
	must(t, err)
	if snap.Stories[0].Decision != nil || snap.Stories[1].Decision == nil || snap.Stories[1].Decision.DecisionGroup != "owners" {
		t.Fatal("reply affected another story")
	}
	q := cycleEvents()[2]
	q.Sequence, q.EventID, q.DecisionGroup = 0, "new", " "
	if d.record(q) == nil {
		t.Fatal("blank group accepted")
	}
	q.DecisionGroup, q.Phase = "owners", finalizePhase
	if d.record(q) == nil {
		t.Fatal("grouped finalization accepted")
	}
}

func TestStoredReplyAfterBaseMovement(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	record := func(e dashEvent) dashEvent {
		e.RunID, e.Story, e.Cycle, e.Revision, e.Version = "demo", "A", "001", strings.Repeat("a", 40), 1
		must(t, d.record(e))
		return e
	}
	record(dashEvent{Type: "cycle.started", EventID: "start"})
	record(dashEvent{Type: "delivery.updated", EventID: "ci", CI: "SUCCESS", Base: strings.Repeat("b", 40), TargetBranch: "main", PullRequest: "1"})
	record(dashEvent{Type: "phase.changed", EventID: "review", Phase: "review.started", CausationID: "ci"})
	record(dashEvent{Type: "report.available", EventID: "report", CausationID: "ci", Evidence: "review.md", Verdict: "GO", Message: "verified"})
	request := record(dashEvent{Type: "decision.requested", EventID: "ask", CausationID: "report", DecisionID: "choice", Question: "Proceed?", Options: []string{"defer"}})
	record(dashEvent{Type: "delivery.updated", EventID: "move", TargetBranch: "main", Base: strings.Repeat("c", 40)})
	reply := dashEvent{Type: "decision.recorded", EventID: "answer", CausationID: "ask", DecisionID: "choice", Option: "defer",
		Version: 1, RunID: request.RunID, Story: request.Story, Cycle: request.Cycle, Revision: request.Revision}
	if d.record(reply) == nil {
		t.Fatal("new stale reply accepted")
	}
	// Simulate a v1 writer that did not expire an ordinary request on base movement.
	must(t, dashAppend(d.dir, reply, func([]dashEvent) error { return nil }))
	snap, err := d.snapshot(time.Now())
	must(t, err)
	s := snap.Stories[0]
	if s.CIFreshness != "stale" || s.Decision != nil || s.Review != nil || len(s.History) != 7 {
		t.Fatal(s)
	}
	record(dashEvent{Type: "phase.changed", EventID: "resume", Phase: "planning"})
}

func TestCompletedSessionWait(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	e := cycleEvents()[0]
	must(t, d.record(e))
	e.Sequence = 0
	e.Type, e.EventID, e.Phase = "phase.changed", "initial", "wait.external"
	must(t, d.record(e))
	e.Type, e.EventID, e.Phase = "session.completed", "done", ""
	must(t, d.record(e))
	check := func(phase string) {
		t.Helper()
		snap, err := d.snapshot(time.Now())
		must(t, err)
		s := snap.Stories[0]
		if s.Session != "completed" || s.Decision != nil || s.Review != nil || s.Integration != "unknown" {
			t.Fatal(s)
		}
		if phase == "" {
			if s.Wait != nil {
				t.Fatal("wait not cleared")
			}
		} else if s.Wait == nil || s.Wait.Phase != phase {
			t.Fatalf("missing wait %s", phase)
		}
	}
	check("wait.external")
	e.Type, e.Integration = "delivery.updated", "unknown"
	for _, phase := range []string{"wait.external", "wait.dependency"} {
		e.EventID, e.Phase, e.Actor, e.Message = phase, phase, "owner", "qualification"
		must(t, d.record(e))
		check(phase)
		e.EventID, e.Phase = phase+"-progress", ""
		must(t, d.record(e))
		check(phase)
		e.EventID, e.Phase = phase+"-cleared", "wait.cleared"
		must(t, d.record(e))
		check("")
	}
	e.Type, e.EventID, e.Phase = "phase.changed", "ordinary", "building"
	if d.record(e) == nil {
		t.Fatal("reopened completed session")
	}
}

func TestLegacyReviewAfterTargetChange(t *testing.T) {
	for _, scenario := range []string{"late start", "late request", "late finalization", "implicit target"} {
		t.Run(scenario, func(t *testing.T) {
			d := dashboard{dir: t.TempDir(), dashboardConfig: dashboardConfig{Idle: 15}}
			event := func(id, kind string) dashEvent {
				return dashEvent{Version: 1, RunID: "demo", Story: "A", Cycle: "001", Revision: strings.Repeat("a", 40), Type: kind, EventID: id}
			}
			store := func(e dashEvent) { must(t, dashAppend(d.dir, e, func([]dashEvent) error { return nil })) }
			store(event("start", "cycle.started"))
			if scenario == "late start" {
				store(event("end", "session.completed"))
			}
			ci := event("ci", "delivery.updated")
			ci.PullRequest, ci.TargetBranch, ci.Base, ci.CI = "42", "main", strings.Repeat("b", 40), "SUCCESS"
			if scenario == "late finalization" || scenario == "implicit target" {
				ci.Base = ""
			}
			store(ci)
			launch := event("launch", "phase.changed")
			launch.Phase, launch.CausationID = "review.started", "ci"
			report := event("report", "report.available")
			report.Base, report.CausationID, report.Verdict, report.Message, report.Evidence = strings.Repeat("b", 40), "ci", "GO", "checked", "proof"
			moved := event("moved", "delivery.updated")
			moved.TargetBranch, moved.Base = "main", strings.Repeat("c", 40)
			switch scenario {
			case "late start":
				store(moved)
				if d.record(launch) == nil {
					t.Fatal("stale launch accepted")
				}
				store(launch)
			case "late request":
				store(launch)
				store(report)
				store(moved)
				q := event("request", "decision.requested")
				q.CausationID, q.DecisionID, q.Question, q.Options = "report", "choice", "Proceed?", []string{"defer"}
				store(q)
				reply := event("reply", "decision.recorded")
				reply.CausationID, reply.DecisionID, reply.Option = "request", "choice", "defer"
				if d.record(reply) == nil {
					t.Fatal("reply accepted on obsolete report")
				}
				retry := ci
				retry.EventID, retry.Base = "retry", moved.Base
				must(t, d.record(retry))
				if d.record(reply) == nil {
					t.Fatal("stale reply accepted after retry")
				}
			case "late finalization", "implicit target":
				report.Phase, report.Verdict = attestationPhase, "NO GO"
				must(t, d.record(report))
				q := d.handoff(report)
				reply := event("reply", "decision.recorded")
				reply.CausationID, reply.DecisionID, reply.Option = q.EventID, q.DecisionID, q.Options[0]
				must(t, d.record(reply))
				final := report
				final.EventID, final.Phase, final.Base, final.Verdict = "final", finalizePhase, moved.Base, "GO"
				if d.record(final) == nil {
					t.Fatal("replaced a known review target without a new build")
				}
				if scenario != "implicit target" {
					store(moved)
				}
				if d.record(final) == nil {
					t.Fatal("reused old build for a different target")
				}
				store(final)
				finalQuestion := d.handoff(final)
				store(*finalQuestion)
				reply.EventID, reply.DecisionID, reply.CausationID, reply.Option = "final-answer", finalQuestion.DecisionID, finalQuestion.EventID, finalQuestion.Options[0]
				if d.record(reply) == nil {
					t.Fatal("accepted a response to a superseded finalization")
				}
			}
			snap, err := d.snapshot(time.Now())
			must(t, err)
			s := snap.Stories[0]
			if s.Decision != nil || s.Evidence != "" || s.Session != "running" || (s.Review != nil && s.Review.Trigger != "retry") {
				t.Fatalf("revived superseded action or evidence: %+v", s)
			}
			if scenario != "late request" && s.CIFreshness != "stale" {
				t.Fatal("old CI remains current")
			}
			must(t, d.record(event("progress", "task.updated")))
		})
	}
}

func TestStalledWorkflow(t *testing.T) {
	wait := dashStory{RunID: "r", Story: "064", Session: "completed", Wait: &dashEvent{Phase: "wait.external"}}
	dep := dashStory{RunID: "r", Story: "059", Session: "running", Wait: &dashEvent{Phase: "wait.dependency"}}
	for _, language := range []string{"fr", "en"} {
		alert := stalledWorkflow([]dashStory{wait, dep}, language)
		if !strings.Contains(alert, "r/064, r/059") {
			t.Fatal(alert)
		}
	}
	for _, stories := range [][]dashStory{
		nil, {{Session: "completed"}}, {wait, {Session: "running"}}, {dep, {Decision: &dashEvent{}}},
	} {
		if alert := stalledWorkflow(stories, "en"); alert != "" {
			t.Fatal(alert)
		}
	}
}
