package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func readPreview(t *testing.T, d dashboard) dashSnapshot {
	t.Helper()
	var b bytes.Buffer
	must(t, d.previewReconciliation(&b))
	var preview dashSnapshot
	must(t, json.Unmarshal(b.Bytes(), &preview))
	if preview.Reconciliation == nil {
		t.Fatal("missing reconciliation summary")
	}
	return preview
}

func submitOverlay(d dashboard, id string, c dashCorrection) error {
	data, err := json.Marshal(dashCorrectionRecord{EventID: id, Actor: "operator", Authority: "external-reference", Correction: c})
	if err != nil {
		return err
	}
	return d.applyCorrection(bytes.NewReader(data))
}

func sourceHash(t *testing.T, d dashboard, run string) [32]byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(d.dir, dashLogName(run)))
	must(t, err)
	return sha256.Sum256(b)
}

func legacyGap(t *testing.T, d dashboard, hasList bool) {
	t.Helper()
	start := inventoryEvent("cycle.started", "begin")
	start.Planned = 2
	must(t, d.record(start))
	update := inventoryEvent("task.updated", "list")
	update.Completed, update.Planned = 1, 2
	if hasList {
		update.Tasks = []dashTask{{ID: "a", Label: "Plan", Status: "done"}, {ID: "b", Label: "Work", Status: "done"}}
	}
	must(t, d.record(update))
	finish := inventoryEvent("session.completed", "end")
	finish.Message = "all work complete"
	must(t, d.record(finish))
	merge := inventoryEvent("delivery.updated", "merged")
	merge.Integration = "verified"
	must(t, d.record(merge))
}

func TestReconciliationPreviewAndCompensation(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	legacyGap(t, d, true)
	original := sourceHash(t, d, "demo")
	first := readPreview(t, d)
	m := first.Reconciliation
	if !reflect.DeepEqual(first, readPreview(t, d)) || m.Stories != 1 || m.Closures != 1 || m.Gaps != 1 || len(m.Proposals) != 1 || first.Stories[0].Gaps[0].Class != "deterministic" || m.From.IsZero() || m.From.After(m.To) {
		t.Fatalf("unexpected preview %+v", m)
	}
	if original != sourceHash(t, d, "demo") {
		t.Fatal("preview mutated source")
	}
	path := filepath.Join(d.dir, "corrections.jsonl")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("preview created correction journal")
	}
	c := m.Proposals[0]
	if c.Kind != "balance" || c.Source != "list" || c.After != "merged" || c.Completed != 2 || c.Planned != 2 {
		t.Fatal(c)
	}
	fake := c
	fake.Completed = 1
	if submitOverlay(d, "forged", fake) == nil {
		t.Fatal("applied a modified preview")
	}
	must(t, submitOverlay(d, "apply", c))
	once, err := os.ReadFile(path)
	must(t, err)
	must(t, submitOverlay(d, "apply", c))
	twice, err := os.ReadFile(path)
	must(t, err)
	if !bytes.Equal(once, twice) || submitOverlay(d, "another", c) == nil {
		t.Fatal("duplicate effect or obsolete checkpoint")
	}
	now := readPreview(t, d)
	s := now.Stories[0]
	if s.Completed != 2 || s.Session != "completed" || s.Integration != "verified" || s.Result != nil || s.Decision != nil || now.Reconciliation.Gaps != 0 || len(s.Corrections) != 1 || s.Corrections[0] != "apply" || s.History[1].Completed != 1 {
		t.Fatal("unsafe correction")
	}
	snap, err := d.snapshot(time.Now())
	must(t, err)
	if snap.Stories[0].Completed != 2 || !reflect.DeepEqual(snap.Reconciliation, now.Reconciliation) {
		t.Fatal("status and preview disagree")
	}
	var report bytes.Buffer
	must(t, d.report(nil, &report))
	if !bytes.Contains(report.Bytes(), []byte("tasks 2 of 2")) || !bytes.Contains(report.Bytes(), []byte("apply")) {
		t.Fatal(report.String())
	}
	undo := now.Reconciliation.Proposals[0]
	if undo.Undo != "apply" || undo.Previous != "apply" {
		t.Fatal(undo)
	}
	must(t, submitOverlay(d, "undo", undo))
	must(t, submitOverlay(d, "undo", undo))
	must(t, submitOverlay(d, "apply", c))
	restored := readPreview(t, d)
	if restored.Stories[0].Completed != 1 || restored.Reconciliation.Gaps != 1 || len(restored.Stories[0].Corrections) != 0 || original != sourceHash(t, d, "demo") {
		t.Fatal("compensation failed")
	}
	records, err := d.readCorrections()
	must(t, err)
	if len(records) != 2 {
		t.Fatal("expected exactly two journal records")
	}
}

func TestReconciliationNeverInfersFromDelivery(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	legacyGap(t, d, false)
	p := readPreview(t, d)
	if len(p.Reconciliation.Proposals) != 0 || p.Stories[0].Completed != 1 || p.Stories[0].Gaps[0].Class != "investigation" {
		t.Fatal("merged PR inferred task completion")
	}
	if gap := p.Stories[0].Gaps[0]; gap.Evidence != "end" {
		t.Fatalf("delivery replaced the closing balance evidence: %+v", gap)
	}
	start := inventoryEvent("cycle.started", "again")
	start.Cycle = "002"
	must(t, d.record(start))
	start.Type, start.EventID = "session.completed", "stop"
	must(t, d.record(start))
	p = readPreview(t, d)
	if p.Reconciliation.Closures != 2 || p.Reconciliation.Recurrences != 1 || p.Reconciliation.Stories != 1 || p.Stories[0].Gaps[0].Evidence != "stop" {
		t.Fatal(p.Reconciliation)
	}
}

func TestReconciliationActiveGapEvidence(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := inventoryEvent("cycle.started", "begin")
	start.DependsOn, start.Planned = []string{"plan"}, 2
	must(t, d.record(start))
	wait := inventoryEvent("phase.changed", "blocked")
	wait.Phase, wait.Actor, wait.Message = "wait.dependency", "team", "Await build"
	wait.DependsOn = []string{"build"}
	must(t, d.record(wait))
	observe := func(id, balance string) {
		t.Helper()
		delivery := inventoryEvent("delivery.updated", id)
		delivery.Integration = "verified"
		must(t, d.record(delivery))
		got := map[string]string{}
		for _, gap := range readPreview(t, d).Stories[0].Gaps {
			got[gap.Code+"/"+gap.Dependency] = gap.Evidence
		}
		want := map[string]string{"balance/": balance, "dependency/plan": "begin", "dependency/build": "blocked"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("gap sources got %v, want %v", got, want)
		}
	}
	observe("delivery", "begin")
	progress := inventoryEvent("task.updated", "progress")
	progress.Completed, progress.Planned = 1, 2
	must(t, d.record(progress))
	observe("later", "progress")
}

func TestReconciliationCIEvidence(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	head := strings.Repeat("a", 40)
	record := func(e dashEvent) {
		e.Revision = head
		must(t, d.record(e))
	}
	check := func(action, evidence string) {
		t.Helper()
		update := inventoryEvent("task.updated", action+"-"+evidence)
		update.Planned = 2
		record(update)
		s := readPreview(t, d).Stories[0]
		if s.History[len(s.History)-1].EventID != update.EventID {
			t.Fatal("lost the latest checkpoint")
		}
		for _, gap := range s.Gaps {
			if gap.Code == "ci" {
				if gap.Next != action || gap.Evidence != evidence {
					t.Fatalf("want %s from %s, got %+v", action, evidence, gap)
				}
				return
			}
		}
		t.Fatal("missing CI diagnostic")
	}
	record(inventoryEvent("cycle.started", "start"))
	ci := inventoryEvent("delivery.updated", "no-base")
	ci.PullRequest, ci.CI = "1", "success"
	record(ci)
	check("verify-base-and-revision", ci.EventID)
	ci.EventID, ci.CI = "retry", "failure"
	record(ci)
	check("verify-base-and-revision", ci.EventID)
	change := inventoryEvent("delivery.updated", "replace")
	change.PullRequest = "2"
	record(change)
	check("rerun-ci", ci.EventID)
	lost := inventoryEvent("delivery.updated", "missing-remote")
	lost.RemoteSHA = "unknown"
	record(lost)
	local := inventoryEvent("delivery.updated", "local")
	local.LocalSHA = head
	record(local)
	check("verify-heads", lost.EventID)
	remote := inventoryEvent("delivery.updated", "remote")
	remote.RemoteSHA = strings.Repeat("b", 40)
	record(remote)
	check("reconcile-heads", remote.EventID)
}

func TestReconciliationEvidenceBoundaries(t *testing.T) {
	for _, kind := range []string{"tasks", "target", "review"} {
		t.Run(kind, func(t *testing.T) {
			d := dashboard{dir: t.TempDir()}
			legacyGap(t, d, true)
			forged := readPreview(t, d).Reconciliation.Proposals[0]
			next := inventoryEvent("delivery.updated", "later")
			switch kind {
			case "tasks":
				next.Integration = "verified"
				next.Tasks = []dashTask{{ID: "a", Label: "Plan", Status: "done"}, {ID: "b", Label: "Work", Status: "blocked"}}
			case "target":
				next.TargetBranch = "other"
			case "review":
				ci := inventoryEvent("delivery.updated", "ci")
				ci.PullRequest, ci.CI = "1", "success"
				must(t, d.record(ci))
				review := inventoryEvent("phase.changed", "reopen")
				review.Phase, review.CausationID = "review.started", ci.EventID
				must(t, d.record(review))
				next.Type = "session.completed"
			}
			must(t, d.record(next))
			forged.After = next.EventID
			p := readPreview(t, d)
			if len(p.Reconciliation.Proposals) != 0 || p.Stories[0].Completed != 1 || submitOverlay(d, "forged", forged) == nil {
				t.Fatal("an earlier task list survived new evidence or a scope change")
			}
		})
	}
}

func TestReconciliationConflictingCounts(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	for _, cycle := range []string{"one", "two"} {
		e := inventoryEvent("cycle.started", cycle)
		e.Cycle, e.Planned = cycle, 2
		must(t, d.record(e))
		e.EventID, e.Type, e.Completed, e.Planned = cycle+"-end", "session.completed", 1, 1
		must(t, d.record(e))
	}
	if m := readPreview(t, d).Reconciliation; m.Gaps != 1 || m.Recurrences != 1 {
		t.Fatalf("missed repeated conflicts %+v", m)
	}
}

func TestReconciliationCompensationBound(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	legacyGap(t, d, true)
	c := readPreview(t, d).Reconciliation.Proposals[0]
	if submitOverlay(d, strings.Repeat("a", 40000), c) == nil {
		t.Fatal("accepted correction with oversized undo")
	}
	must(t, submitOverlay(d, strings.Repeat("<", 256), c))
	undo := readPreview(t, d).Reconciliation.Proposals[0]
	must(t, submitOverlay(d, strings.Repeat(">", 256), undo))
	c.Source = strings.Repeat("<", 10000)
	if fitsCorrection(c) {
		t.Fatal("failed to account for JSON escaping in compensation")
	}
}

func TestReconciliationStaleAndInterrupted(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	legacyGap(t, d, true)
	c := readPreview(t, d).Reconciliation.Proposals[0]
	path := filepath.Join(d.dir, dashLogName("demo"))
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	must(t, err)
	_, err = f.WriteString("{")
	must(t, err)
	must(t, f.Close())
	before := sourceHash(t, d, "demo")
	if submitOverlay(d, "interrupted", c) == nil || sourceHash(t, d, "demo") != before {
		t.Fatal("applied over incomplete source")
	}
	next := inventoryEvent("delivery.updated", "new")
	next.Release = "pending"
	must(t, d.record(next))
	if submitOverlay(d, "stale", c) == nil {
		t.Fatal("accepted obsolete correction")
	}
	fresh := readPreview(t, d).Reconciliation.Proposals[0]
	must(t, submitOverlay(d, "new-fix", fresh))
	next.EventID, next.Release = "later", "unknown"
	must(t, d.record(next))
	if s := readPreview(t, d).Stories[0]; s.Completed != 1 || len(s.Corrections) != 0 {
		t.Fatal("stale overlay still active")
	}
}

func TestReconciliationLinkAndDecision(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := inventoryEvent("cycle.started", "start")
	start.DependsOn = []string{"provider"}
	must(t, d.record(start))
	decision := inventoryEvent("decision.requested", "ask")
	decision.Question, decision.DecisionID, decision.Options = "Next?", "next", []string{"go", "defer"}
	must(t, d.record(decision))
	p := readPreview(t, d)
	if p.Reconciliation.Gaps != 2 || len(p.Reconciliation.Proposals) != 0 || p.Stories[0].Decision == nil {
		t.Fatal("missing prerequisite or decision")
	}
	if gap := p.Stories[0].Gaps[0]; gap.Code != "dependency" || gap.Evidence != start.EventID {
		t.Fatalf("decision replaced dependency evidence: %+v", gap)
	}
	provider := func(run string) {
		e := inventoryEvent("cycle.started", "source")
		e.RunID, e.Story, e.Planned = run, "provider", 1
		must(t, d.record(e))
		e.Type, e.EventID, e.Completed = "session.completed", "finish", 1
		must(t, d.record(e))
		e.Type, e.EventID, e.Integration, e.Completed, e.Planned = "delivery.updated", "verify", "verified", 0, 0
		must(t, d.record(e))
	}
	provider("release")
	p = readPreview(t, d)
	if len(p.Reconciliation.Proposals) != 1 {
		t.Fatal(p.Reconciliation)
	}
	link := p.Reconciliation.Proposals[0]
	if link.Kind != "link" || link.TargetRun != "release" || link.TargetAfter != "verify" || link.After != decision.EventID {
		t.Fatal(link)
	}
	unrelated := inventoryEvent("delivery.updated", "later")
	unrelated.Release = "pending"
	must(t, d.record(unrelated))
	p = readPreview(t, d)
	if p.Stories[0].Gaps[0].Evidence != start.EventID || p.Reconciliation.Proposals[0].After != unrelated.EventID ||
		submitOverlay(d, "obsolete", link) == nil {
		t.Fatal("dependency evidence and correction checkpoint must advance independently")
	}
	link = p.Reconciliation.Proposals[0]
	next := inventoryEvent("delivery.updated", "another")
	next.RunID, next.Story, next.Release = "release", "provider", "observed"
	must(t, d.record(next))
	if submitOverlay(d, "stale", link) == nil {
		t.Fatal("stale provider accepted")
	}
	link = readPreview(t, d).Reconciliation.Proposals[0]
	must(t, submitOverlay(d, "link", link))
	p = readPreview(t, d)
	if p.Reconciliation.Gaps != 1 || p.Stories[0].LinkedDependencies["provider"].RunID != "release" || p.Stories[0].Decision == nil || p.Stories[0].Session != "waiting" || p.Stories[0].Integration == "verified" {
		t.Fatal("display link changed decision or delivery")
	}
	provider("other")
	p = readPreview(t, d)
	if len(p.Reconciliation.Proposals) != 0 || len(p.Stories[0].LinkedDependencies) > 0 || p.Reconciliation.Gaps != 2 {
		t.Fatal("ambiguous dependency resolved")
	}
	must(t, os.WriteFile(filepath.Join(d.dir, "corrections.jsonl"), []byte("{"), 0600))
	snap, err := d.snapshot(time.Now())
	must(t, err)
	if len(snap.Warnings) == 0 || len(snap.Reconciliation.Proposals) > 0 || snap.Stories[0].Decision == nil ||
		d.previewReconciliation(&bytes.Buffer{}) == nil || d.report(nil, &bytes.Buffer{}) == nil {
		t.Fatal("damaged correction journal hid a decision or allowed unsafe reconciliation")
	}
}

func TestReconciliationPartialPlanningAndTransfer(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := missionStart()
	start.Mission.Type = "planning"
	must(t, d.record(start))
	must(t, d.record(missionEnd("completed", 1, 1)))
	merge := inventoryEvent("delivery.updated", "plan-pr")
	merge.Integration = "verified"
	must(t, d.record(merge))
	start = missionStart()
	start.Story, start.EventID, start.Planned = "B", "build", 2
	must(t, d.record(start))
	end := missionEnd("partial", 1, 2)
	end.EventID = "partial"
	end.Story, end.Result.After, end.Result.Remaining, end.Result.Owner, end.Result.Resume = "B", "build", "verify", "team", "available"
	must(t, d.record(end))
	start.Story, start.EventID = "C", "receiver"
	must(t, d.record(start))
	start.Story, start.EventID = "D", "sender"
	must(t, d.record(start))
	end.Story, end.EventID, end.Result.After, end.Result.Status = "D", "move", "sender", "transferred"
	end.Result.Destination = &dashDestination{RunID: "demo", Story: "C", Cycle: "001", Revision: "head", Start: "receiver"}
	must(t, d.record(end))
	p := readPreview(t, d)
	if p.Reconciliation.Closures != 3 || p.Reconciliation.Partial != 1 || p.Reconciliation.Gaps != 0 || p.Stories[0].Integration != "verified" || p.Stories[1].Integration == "verified" || p.Stories[1].Completed != 1 || p.Stories[1].Result.Remaining != "verify" || p.Stories[3].Result.Destination.Story != "C" {
		t.Fatal("mixed planning, partial work and transfer")
	}
}
