package main

import (
	"strings"
	"testing"
	"time"
)

func TestCoverageDecisionIsScopedToCurrentAttempt(t *testing.T) {
	for _, lang := range []string{"fr", "en"} {
		d := dashboard{dir: t.TempDir(), language: lang}
		makeEvent := func(id, kind string) dashEvent {
			return dashEvent{Version: 1, EventID: id, RunID: "trial", Story: "sample", Cycle: "001", Revision: strings.Repeat("a", 40), Type: kind}
		}
		must(t, d.record(makeEvent("start", "cycle.started")))
		ci := makeEvent("ci", "delivery.updated")
		ci.Base, ci.PullRequest, ci.TargetBranch, ci.CI = strings.Repeat("b", 40), "42", "main", "SUCCESS"
		must(t, d.record(ci))
		report := makeEvent("scope", "report.available")
		report.Verdict, report.CausationID, report.Base, report.Phase = "NO GO", "ci", ci.Base, "review.coverage"
		report.Evidence, report.Message = "review.md", "C1 covered, C2 missing, C3 deferred to another story"
		for _, edit := range []func(*dashEvent){
			func(e *dashEvent) { e.Base = strings.Repeat("c", 40) },
			func(e *dashEvent) { e.CausationID = "old" },
			func(e *dashEvent) { e.Evidence = "" },
			func(e *dashEvent) { e.Verdict = "unknown" },
		} {
			bad := report
			edit(&bad)
			if d.record(bad) == nil {
				t.Fatal("accepted invalid report")
			}
		}
		must(t, d.record(report))
		must(t, d.record(report))
		snap, err := d.snapshot(time.Now())
		must(t, err)
		s := snap.Stories[0]
		q := s.Decision
		if q == nil || q.Phase != "review.coverage" || q.CausationID != "scope" || len(q.Options) != 3 || q.Base != ci.Base || len(s.History) != 4 || s.Review.Verdict != "NO GO" {
			t.Fatal(s)
		}
		if (lang == "fr") != strings.Contains(q.Question, "couverture") {
			t.Fatal(q.Question)
		}
		ci.EventID = "rerun"
		must(t, d.record(ci))
		snap, err = d.snapshot(time.Now())
		must(t, err)
		if snap.Stories[0].Decision != nil {
			t.Fatal("stale coverage question")
		}
	}
}

func TestCoverageFailureCannotApproveOrStartAnotherCycle(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	event := func(id, kind string) dashEvent {
		return dashEvent{Version: 1, EventID: id, RunID: "trial", Story: "sample", Cycle: "001", Revision: strings.Repeat("a", 40), Type: kind}
	}
	must(t, d.record(event("start", "cycle.started")))
	ci := event("ci", "delivery.updated")
	ci.Base, ci.PullRequest, ci.TargetBranch, ci.CI = strings.Repeat("b", 40), "42", "main", "FAILURE"
	must(t, d.record(ci))
	report := event("scope", "report.available")
	report.Verdict, report.CausationID, report.Base, report.Phase = "GO", "ci", ci.Base, "review.coverage"
	report.Evidence, report.Message = "review.md", "C1 missing, CI failed"
	if d.record(report) == nil {
		t.Fatal("GO accepted after failure")
	}
	report.Verdict = "NO GO"
	must(t, d.record(report))
	snap, err := d.snapshot(time.Now())
	must(t, err)
	q := snap.Stories[0].Decision
	reply := event("answer", "decision.recorded")
	reply.CausationID, reply.DecisionID, reply.Option, reply.NextCycle = q.EventID, q.DecisionID, q.Options[0], "002"
	if d.record(reply) == nil {
		t.Fatal("scope decision authorized a launch")
	}
	reply.NextCycle = ""
	must(t, d.record(reply))
	snap, err = d.snapshot(time.Now())
	must(t, err)
	s := snap.Stories[0]
	if s.CI != "FAILURE" || s.NextCycle != "" || s.Decision != nil || s.Integration != "unknown" {
		t.Fatal(s)
	}
}
