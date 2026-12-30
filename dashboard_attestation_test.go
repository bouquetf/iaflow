package main

import (
	"strings"
	"testing"
	"time"
)

func TestFinalizationRequiresVerifiedCI(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	event := func(id, kind string) dashEvent {
		return dashEvent{Version: 1, EventID: id, RunID: "run", Story: "A", Cycle: "001", Revision: strings.Repeat("a", 40), Type: kind}
	}
	must(t, d.record(event("start", "cycle.started")))
	validation := event("check", "validation.recorded")
	validation.Verdict = "GO"
	must(t, d.record(validation))
	ci := event("build", "delivery.updated")
	ci.PullRequest, ci.TargetBranch, ci.CI = "42", "main", "SUCCESS"
	must(t, d.record(ci))
	report := event("review", "report.available")
	report.Verdict, report.Phase, report.CausationID, report.Base = "NO GO", attestationPhase, "build", strings.Repeat("b", 40)
	report.Message, report.Evidence = "Missing independent receipt", "review.md"
	must(t, d.record(report))
	q := d.handoff(report)
	checkDraft := func(pending bool) {
		t.Helper()
		var out strings.Builder
		must(t, d.report(nil, &out))
		_, draft, ok := strings.Cut(out.String(), "### Pull request draft")
		if !ok || strings.Contains(draft, q.Question) != pending || strings.Contains(draft, "approved") {
			t.Fatal(out.String())
		}
		for _, want := range []string{"Recorded validation \"GO\"", "NO GO", "review.md", "Missing independent receipt", "Blocked"} {
			if !strings.Contains(draft, want) {
				t.Fatalf("missing %s in %s", want, draft)
			}
		}
	}
	checkDraft(true)
	reply := event("reply", "decision.recorded")
	reply.DecisionID, reply.CausationID, reply.Option = q.DecisionID, q.EventID, q.Options[0]
	must(t, d.record(reply))
	checkDraft(false)
	report.EventID, report.Phase, report.Verdict = "final", finalizePhase, "GO"
	report.Message, report.Evidence = "Receipt checked", "verified.md"
	if d.record(report) == nil {
		t.Fatal("new finalization accepted with no tested base")
	}
	// A v1 writer could already have stored the same finalization.
	must(t, dashAppend(d.dir, report, func([]dashEvent) error { return nil }))
	pending := d.handoff(report)
	must(t, dashAppend(d.dir, *pending, func([]dashEvent) error { return nil }))
	reply.EventID, reply.DecisionID, reply.CausationID, reply.Option = "late", pending.DecisionID, pending.EventID, pending.Options[0]
	if d.record(reply) == nil {
		t.Fatal("accepted a fresh response to an unverified historical finalization")
	}
	snap, err := d.snapshot(time.Now())
	must(t, err)
	if s := snap.Stories[0]; s.Decision != nil || s.CI != "unknown" || s.CIFreshness != "unverified" || s.Review == nil || s.Review.ReportID != "final" {
		t.Fatal(s)
	}
}

func TestAttestationHandoff(t *testing.T) {
	for _, lang := range []string{"en", "fr"} {
		t.Run(lang, func(t *testing.T) {
			d := dashboard{dir: t.TempDir(), language: lang}
			event := func(id, kind string) dashEvent {
				return dashEvent{Version: 1, EventID: id, RunID: "run", Story: "A", Cycle: "001", Revision: strings.Repeat("a", 40), Type: kind}
			}
			must(t, d.record(event("start", "cycle.started")))
			ci := event("build", "delivery.updated")
			ci.PullRequest, ci.TargetBranch, ci.CI, ci.Base = "42", "main", "SUCCESS", strings.Repeat("b", 40)
			must(t, d.record(ci))
			report := event("review", "report.available")
			report.Verdict, report.Phase, report.CausationID, report.Base = "NO GO", "review.attestation", "build", ci.Base
			report.DecisionGroup = "receipt-channel"
			report.Message, report.Evidence = "Build 8 checked, independent receipt missing", "review.md"
			for _, change := range []func(*dashEvent){
				func(e *dashEvent) { e.CausationID = "other" }, func(e *dashEvent) { e.Base = strings.Repeat("c", 40) },
				func(e *dashEvent) { e.Message = "" }, func(e *dashEvent) { e.Verdict = "GO" },
			} {
				bad := report
				change(&bad)
				if d.record(bad) == nil {
					t.Fatal("invalid handoff accepted")
				}
			}
			must(t, d.record(report))
			must(t, d.record(report))
			snapshot := func() dashStory { snap, err := d.snapshot(time.Now()); must(t, err); return snap.Stories[0] }
			snap, err := d.snapshot(time.Now())
			must(t, err)
			if len(snap.Alerts) != 0 {
				t.Fatal("duplicate alert for linked report")
			}
			s := snap.Stories[0]
			q := s.Decision
			if q == nil || q.DecisionGroup != report.DecisionGroup || s.Session != "waiting" || len(s.History) != 4 || q.CausationID != "review" || q.Evidence != report.Evidence || q.Base != ci.Base || len(q.Options) < 2 || s.Verdict == "GO" {
				t.Fatal(s)
			}
			if (lang == "fr") != strings.Contains(q.Question, "attestation indépendante") {
				t.Fatal(q.Question)
			}
			reply := event("reply", "decision.recorded")
			reply.DecisionID, reply.CausationID, reply.Option = q.DecisionID, q.EventID, q.Options[0]
			invalid := reply
			invalid.NextCycle = "002"
			if d.record(invalid) == nil {
				t.Fatal("review answer authorized a launch")
			}
			if lang == "fr" {
				retry := ci
				retry.EventID = "retry"
				must(t, d.record(retry))
				if snapshot().Decision != nil || d.record(reply) == nil {
					t.Fatal("stale answer accepted")
				}
			} else {
				must(t, d.record(reply))
				must(t, d.record(report))
				s = snapshot()
				if s.Decision != nil || s.Integration != "unknown" || s.Deployment != "unknown" || s.Verdict == "GO" {
					t.Fatal("reply implied authorization or duplicate question")
				}
				final := report
				final.DecisionGroup = ""
				final.EventID, final.Phase, final.Evidence = "verified", "review.finalize", "verified.md"
				if d.record(final) == nil {
					t.Fatal("negative verdict offered for closure")
				}
				final.Verdict = "GO"
				must(t, d.record(final))
				q = snapshot().Decision
				if q == nil || q.CausationID != "verified" || q.Options[0] != "Close the review only" {
					t.Fatal(q)
				}
				if d.record(report) != nil || snapshot().Decision.EventID != q.EventID {
					t.Fatal("old report displaced final question")
				}
				moved := event("moved", "delivery.updated")
				moved.TargetBranch, moved.Base = "main", strings.Repeat("c", 40)
				must(t, d.record(moved))
				if snapshot().Decision != nil || snapshot().Review != nil {
					t.Fatal("target movement left a stale decision")
				}
				final.EventID = "stale"
				if d.record(final) == nil {
					t.Fatal("old build reused on new target")
				}
			}
		})
	}
}
