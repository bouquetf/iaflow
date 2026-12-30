package main

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParallelReview(t *testing.T) {
	var events []dashEvent
	step := func(e dashEvent, status string) dashStory {
		t.Helper()
		e.Version, e.Sequence, e.Timestamp = 1, len(events)+1, time.Now()
		e.EventID, e.RunID, e.Story, e.Cycle = strconv.Itoa(e.Sequence), "run", "040", "001"
		if e.Revision == "" {
			e.Revision = "abc"
		}
		events = append(events, e)
		ss, err := replayDashboard(events)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if ss[0].Review != nil {
			got = ss[0].Review.Status
		}
		if got != status {
			t.Fatalf("step %d got %q want %q", e.Sequence, got, status)
		}
		return ss[0]
	}
	step(dashEvent{Type: "cycle.started"}, "")
	step(dashEvent{Type: "delivery.updated", PullRequest: "84", CI: "running"}, "")
	step(dashEvent{Type: "delivery.updated", CI: "SUCCESS", TargetBranch: "main"}, "requested")
	step(dashEvent{Type: "session.stopped"}, "requested")
	step(dashEvent{Type: "session.resumed"}, "requested")
	step(dashEvent{Type: "phase.changed", CausationID: "3", Phase: "review.started"}, "running")
	step(dashEvent{Type: "report.available", CausationID: "old", Evidence: "old", Message: "old", Verdict: "GO"}, "running")
	s := step(dashEvent{Type: "report.available", CausationID: "3", Evidence: "report", Message: "missing proof", Verdict: "NO GO"}, "reported")
	if s.Decision != nil || s.Review.Summary != "missing proof" || s.Integration != "unknown" {
		t.Fatal(s)
	}
	step(dashEvent{Type: "delivery.updated", Deployment: "blocked"}, "reported")
	step(dashEvent{Type: "delivery.updated", TargetBranch: "other"}, "")
	failed := step(dashEvent{Type: "delivery.updated", CI: "FAILURE"}, "requested")
	if len(failed.Review.Checks) != 3 || failed.Review.Checks[0] != "ci-not-successful" {
		t.Fatal(failed.Review)
	}
	step(dashEvent{Type: "delivery.updated", CI: "pending"}, "")
	step(dashEvent{Type: "delivery.updated", CI: "SUCCESS"}, "requested")
	step(dashEvent{Type: "revision.changed", Revision: "xyz"}, "")
}

func TestReviewDoesNotSurviveAHandledLegacyDecision(t *testing.T) {
	events := cycleEvents()[:4]
	events[1].Type = "delivery.updated"
	events[1].PullRequest = "81"
	events[1].CI = "FAILURE"
	stories, err := replayDashboard(events)
	if err != nil {
		t.Fatal(err)
	}
	if stories[0].Review != nil {
		t.Fatal("already handled review surfaced again")
	}
}

func TestReviewNotificationAndSafeReport(t *testing.T) {
	page, err := renderDashboard(dashSnapshot{Stories: []dashStory{{Review: &dashReview{Status: "reported", Summary: "</script><img src=x>"}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"reviewPanel(attention,s)", "e.eventId===story.Review.Trigger", "r.Summary", "Review to start", "Rapport de revue"} {
		if !strings.Contains(string(page), text) {
			t.Fatal(text)
		}
	}
	if strings.Contains(string(page), "</script><img src=x>") {
		t.Fatal("unsafe review")
	}
}

func TestSupersededReportCannotAuthorizeNextAttempt(t *testing.T) {
	events := cycleEvents()[:2]
	events[1].Type = "delivery.updated"
	events[1].CI, events[1].PullRequest = "SUCCESS", "84"
	add := func(e dashEvent) error {
		e.Version, e.Sequence, e.Timestamp = 1, len(events)+1, time.Now()
		e.RunID, e.Story, e.Cycle, e.Revision = "demo", "A", "001", "abc1234"
		events = append(events, e)
		_, err := replayDashboard(events)
		return err
	}
	for _, e := range []dashEvent{
		{Type: "phase.changed", EventID: "analysis", Phase: "review.started", CausationID: "e2"},
		{Type: "report.available", EventID: "report", CausationID: "e2", Verdict: "GO", Message: "verified", Evidence: "review.md"},
		{Type: "decision.requested", EventID: "request", CausationID: "report", Question: "Proceed?", Options: []string{"yes", "no"}, DecisionID: "choose"},
		{Type: "delivery.updated", EventID: "retry", CI: "running"},
	} {
		if err := add(e); err != nil {
			t.Fatal(err)
		}
	}
	stories, err := replayDashboard(events)
	if err != nil || stories[0].Evidence != "" || stories[0].Decision != nil || stories[0].Review != nil {
		t.Fatal("stale evidence or pending action", err)
	}
	if err := add(dashEvent{Type: "decision.recorded", EventID: "reply", CausationID: "request", DecisionID: "choose", Option: "yes"}); err == nil {
		t.Fatal("accepted superseded reply")
	}
}

func TestLateReviewTransitions(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	event := func(id, kind string) dashEvent {
		return dashEvent{Version: 1, EventID: id, RunID: "run", Story: "A", Cycle: "001", Revision: strings.Repeat("a", 40), Type: kind}
	}
	must(t, d.record(event("start", "cycle.started")))
	must(t, d.record(event("done", "session.completed")))
	ci := event("build", "delivery.updated")
	ci.PullRequest, ci.TargetBranch, ci.CI = "42", "main", "SUCCESS"
	must(t, d.record(ci))
	launch := event("launch", "phase.changed")
	launch.Phase, launch.CausationID = "review.started", "other"
	if d.record(launch) == nil {
		t.Fatal("unrelated event reopened completed cycle")
	}
	launch.CausationID = ci.EventID
	must(t, d.record(launch))
	report := event("report", "report.available")
	report.Verdict, report.CausationID, report.Evidence, report.Message = "GO", "build", "proof.md", "checked"
	must(t, d.record(report))
	ci.EventID = "retry"
	must(t, d.record(ci))
	q := event("late", "decision.requested")
	q.CausationID, q.DecisionID, q.Question, q.Options = "report", "choice", "Proceed?", []string{"yes", "no"}
	if d.record(q) == nil {
		t.Fatal("delayed request accepted after retry")
	}
	q.CausationID = ""
	must(t, d.record(q))
	ci.EventID = "newer"
	must(t, d.record(ci))
	reply := event("answer", "decision.recorded")
	reply.CausationID, reply.DecisionID, reply.Option = q.EventID, q.DecisionID, "no"
	must(t, d.record(reply))
	snap, err := d.snapshot(time.Now())
	must(t, err)
	if r := snap.Stories[0].Review; r == nil || r.Trigger != "newer" {
		t.Fatal("unrelated reply cleared new review")
	}
}
