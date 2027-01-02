package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func inventoryStart(tasks ...dashInventoryTask) dashEvent {
	e := missionStart()
	e.Planned = 0
	e.Inventory = &dashInventory{Tasks: tasks}
	return e
}

func inventoryEvent(kind, id string) dashEvent {
	return dashEvent{Version: 1, RunID: "demo", Story: "A", Cycle: "001", Revision: "head", Type: kind, EventID: id}
}

// Compare the admission and stored replay paths on the same journal twice.
func inventoryStories(t *testing.T, d dashboard) []dashStory {
	t.Helper()
	events, warnings, err := dashRead(d.dir)
	must(t, err)
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	want, err := replayDashboard(events)
	must(t, err)
	for range 2 {
		replayed, err := replayJournal(events, len(events))
		must(t, err)
		if !reflect.DeepEqual(replayed, want) {
			t.Fatalf("replayed stories differ: got %+v, want %+v", replayed, want)
		}
	}
	return want
}

func TestInventoryCountsAndClosure(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := inventoryStart(
		dashInventoryTask{ID: "a", Label: "Design", Status: "done"},
		dashInventoryTask{ID: "b", Label: "Code", Status: "done"},
		dashInventoryTask{ID: "c", Label: "Tests", Status: "done"},
		dashInventoryTask{ID: "d", Label: "Docs", Status: "deferred", Reason: "next release"},
		dashInventoryTask{ID: "e", Label: "Verify", Status: "blocked", DependsOn: []string{"d"}},
	)
	must(t, d.record(start))
	plan := `[{"runId":"demo","story":"A","tasks":[{"id":"display","label":"Display only","status":"done"}]}]`
	must(t, os.WriteFile(filepath.Join(d.dir, "plan.json"), []byte(plan), 0600))
	if d.record(missionEnd("completed", 5, 5)) == nil {
		t.Fatal("closure overrode the inventory")
	}
	wait := inventoryEvent("phase.changed", "wait")
	wait.Phase, wait.Actor, wait.Message = "wait.dependency", "team", "docs ready"
	must(t, d.record(wait))
	partial := missionEnd("partial", 3, 5)
	partial.Result.After, partial.Result.Owner, partial.Result.Remaining, partial.Result.Resume = "wait", "team", "verify", "docs ready"
	must(t, d.record(partial))
	s := inventoryStories(t, d)[0]
	snap, err := d.snapshot(time.Now())
	must(t, err)
	if len(snap.Plan) != 1 || snap.Stories[0].Completed != 3 || !reflect.DeepEqual(snap.Stories[0].Inventory, s.Inventory) {
		t.Fatal("private plan changed inventory")
	}
	if s.Completed != 3 || s.Planned != 5 || !reflect.DeepEqual(s.Inventory, start.Inventory) ||
		!maps.Equal(s.Dispositions, map[string]int{"deferred": 1}) || s.Wait == nil || s.Wait.EventID != "wait" ||
		s.Result == nil || s.Result.Status != "partial" {
		t.Fatalf("lost incomplete scope or wait: %+v", s)
	}
}

func TestInventoryRejectConflictingUpdates(t *testing.T) {
	root := project(t)
	dir, err := dashDir(root)
	must(t, err)
	record := func(e dashEvent, extra string) error {
		t.Helper()
		data, err := json.Marshal(e)
		must(t, err)
		return dashboardCommand(root, []string{"record"}, bytes.NewReader(append(data[:len(data)-1], extra+"}"...)))
	}
	a := dashInventoryTask{ID: "a", Label: "Code", Status: "done"}
	b := dashInventoryTask{ID: "b", Label: "Test", Status: "pending"}
	start := inventoryStart(a, b)
	for _, extra := range []string{`,"completed":0`, `,"planned":0`, `,"completed":2,"planned":2`, `,"planned":3`} {
		if record(start, extra) == nil {
			t.Fatalf("accepted conflicting counts %s", extra)
		}
	}
	unchecked := start
	unchecked.Mission = nil
	if record(unchecked, "") == nil {
		t.Fatal("inventory without a mission")
	}
	must(t, record(start, ""))
	must(t, record(start, ""))
	matching := inventoryEvent("task.updated", "counts")
	matching.Inventory = start.Inventory
	must(t, record(matching, `,"completed":1`))
	s := inventoryStories(t, dashboard{dir: dir})[0]
	if s.Completed != 1 || s.Planned != 2 {
		t.Fatal("omitted planned count was not derived")
	}
	update := inventoryEvent("task.updated", "progress")
	for name, tasks := range map[string][]dashInventoryTask{
		"duplicate":        {a, b, b},
		"removed":          {a},
		"empty":            {},
		"unknown":          {a, {ID: "b", Label: "Test", Status: "unknown"}},
		"unexplained":      {a, {ID: "b", Label: "Test", Status: "cancelled", Reason: " "}},
		"missing transfer": {a, {ID: "b", Label: "Test", Status: "transferred", Reason: "owner changed"}},
	} {
		update.Inventory = &dashInventory{Tasks: tasks}
		if record(update, "") == nil {
			t.Fatal("accepted " + name)
		}
	}
	update.Inventory = nil
	if record(update, `,"completed":2,"planned":2`) == nil || record(update, `,"tasks":[{"id":"a","label":"Code","status":"done"}],"completed":1,"planned":1`) == nil {
		t.Fatal("downgraded full inventory to counts or display tasks")
	}
	b.Status = "done"
	update.Inventory = &dashInventory{Tasks: []dashInventoryTask{b, a}}
	if record(update, `,"completed":0,"planned":2`) == nil {
		t.Fatal("accepted inconsistent explicit zero on update")
	}
	must(t, record(update, `,"completed":2,"planned":2`))
	end := missionEnd("completed", 2, 2)
	end.Result.After = update.EventID
	must(t, record(end, ""))
	s = inventoryStories(t, dashboard{dir: dir})[0]
	if len(s.History) != 4 || s.Completed != 2 || s.Planned != 2 || s.Session != "completed" || !reflect.DeepEqual(s.Inventory, update.Inventory) {
		t.Fatalf("invalid update changed history or lost stable IDs: %+v", s)
	}
}

func TestInventoryScopeChanges(t *testing.T) {
	head, base := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for _, change := range []string{"same", "correction", "replace PR", "change target", "retry CI"} {
		t.Run(change, func(t *testing.T) {
			d := dashboard{dir: t.TempDir()}
			start := inventoryStart(
				dashInventoryTask{ID: "design", Label: "Design", Status: "done"},
				dashInventoryTask{ID: "code", Label: "Code", Status: "done"},
				dashInventoryTask{ID: "test", Label: "Test", Status: "done"},
				dashInventoryTask{ID: "review", Label: "Review", Status: "decision"},
			)
			start.Revision = head
			must(t, d.record(start))
			ci := inventoryEvent("delivery.updated", "ci")
			ci.Revision, ci.Base, ci.PullRequest, ci.TargetBranch, ci.CI = head, base, "1", "main", "success"
			must(t, d.record(ci))
			report := inventoryEvent("report.available", "report")
			report.Revision, report.Base, report.Phase, report.CausationID = head, base, coveragePhase, "ci"
			report.Evidence, report.Message, report.Verdict = "checks", "review ready", "GO"
			must(t, d.record(report))

			next := inventoryEvent("delivery.updated", "observe")
			next.Revision = head
			tasks := append([]dashInventoryTask(nil), start.Inventory.Tasks...)
			tasks[0].Reason, tasks[1].Reason = "same criteria", "same code"
			tasks[2].Status, tasks[3].Status = "pending", "pending"
			done, wantCI := 2, "unknown"
			switch change {
			case "same":
				next.PullRequest, next.Base = "1", base
				must(t, d.record(next))
				s := inventoryStories(t, d)[0]
				if s.Session != "waiting" || s.Decision == nil || s.Decision.CausationID != "report" || s.CI != "success" ||
					s.Completed != 3 || s.Planned != 4 || !reflect.DeepEqual(s.Inventory, start.Inventory) {
					t.Fatalf("unchanged scope lost progress or question: %+v", s)
				}
				return
			case "correction":
				next.Type, next.Revision = "revision.changed", strings.Repeat("c", 40)
				tasks[1].Status, tasks[1].Reason, done = "running", "", 1
			case "replace PR":
				next.PullRequest = "2"
			case "change target":
				next.Base = strings.Repeat("d", 40)
				next.TargetBranch = "main"
			case "retry CI":
				next.CI, wantCI, tasks[2].Status = "running", "running", "running"
			}
			next.Inventory = &dashInventory{Tasks: tasks}
			tasks[0].Reason = ""
			if d.record(next) == nil {
				t.Fatal("inherited done without justification")
			}
			tasks[0].Label, tasks[0].Reason = "Other work", "same criteria"
			if d.record(next) == nil {
				t.Fatal("reused a done ID for a different task")
			}
			tasks[0].Label = "Design"
			must(t, d.record(next))
			s := inventoryStories(t, d)[0]
			if s.Revision != next.Revision || s.Completed != done || s.Planned != 4 || !reflect.DeepEqual(s.Inventory, next.Inventory) ||
				s.Decision != nil || s.Review != nil || s.Session != "running" || s.Evidence != "" || s.CI != wantCI || s.CIFreshness != "stale" {
				t.Fatalf("obsolete scope, CI or approval survived: %+v", s)
			}
		})
	}
}

func TestInventoryTransfers(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	task := dashInventoryTask{ID: "code", Label: "Code", Status: "pending"}
	start := inventoryStart(task)
	must(t, d.record(start))
	dest := inventoryStart(task)
	dest.Story, dest.EventID = "B", "destination"
	move := inventoryEvent("task.updated", "move")
	task.Status, task.Reason = "transferred", "owner changed"
	task.Transfer = &dashTaskTarget{Story: "B", Cycle: "001", ID: "code"}
	move.Inventory = &dashInventory{Tasks: []dashInventoryTask{task}}
	if d.record(move) == nil {
		t.Fatal("transfer to a missing destination")
	}
	must(t, d.record(dest))
	task.Transfer.ID = "absent"
	if d.record(move) == nil {
		t.Fatal("transfer to a missing task")
	}
	task.Transfer.ID = "code"
	must(t, d.record(move))
	back := inventoryEvent("task.updated", "back")
	back.Story = "B"
	task.Transfer = &dashTaskTarget{Story: "A", Cycle: "001", ID: "code"}
	back.Inventory = &dashInventory{Tasks: []dashInventoryTask{task}}
	if d.record(back) == nil {
		t.Fatal("circular transfer")
	}
	stories := inventoryStories(t, d)
	if stories[0].Dispositions["transferred"] != 1 || stories[0].Completed != 0 || !reflect.DeepEqual(stories[0].Inventory, move.Inventory) ||
		len(stories[1].History) != 1 || !reflect.DeepEqual(stories[1].Inventory, dest.Inventory) {
		t.Fatal("rejected transfer changed source or destination")
	}
}

func TestInventoryDefaultReopen(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := inventoryStart(
		dashInventoryTask{ID: "a", Label: "Test", Status: "done"},
		dashInventoryTask{ID: "b", Label: "Docs", Status: "cancelled", Reason: "removed from scope"},
	)
	must(t, d.record(start))
	next := inventoryEvent("revision.changed", "rebase")
	next.Revision = "next"
	must(t, d.record(next))
	s := inventoryStories(t, d)[0]
	if s.Completed != 0 || s.Planned != 2 || s.Inventory.Tasks[0].Status != "pending" || s.Dispositions["cancelled"] != 1 ||
		s.History[0].Inventory.Tasks[0].Status != "done" {
		t.Fatal("rebase silently carried work, lost disposition or rewrote history")
	}
}

func TestInventoryPlanningIntegration(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := inventoryStart(dashInventoryTask{ID: "plan", Label: "Plan", Status: "done"})
	start.Mission.Type = "planning"
	must(t, d.record(start))
	must(t, d.record(missionEnd("completed", 1, 1)))
	merge := inventoryEvent("delivery.updated", "merge")
	merge.Integration = "verified"
	must(t, d.record(merge))
	implementation := inventoryStart(dashInventoryTask{ID: "build", Label: "Build", Status: "pending"})
	implementation.Story, implementation.EventID = "B", "implementation"
	must(t, d.record(implementation))
	stories := inventoryStories(t, d)
	plan, build := stories[0], stories[1]
	if plan.Integration != "verified" || plan.Completed != 1 || plan.Mission.Type != "planning" ||
		build.Integration != "unknown" || build.Completed != 0 || build.Planned != 1 || build.Result != nil || build.Mission.Type != "implementation" {
		t.Fatal("planning integration incorrectly advanced implementation")
	}
}

func TestInventoryCycleIsolation(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := inventoryStart(dashInventoryTask{ID: "code", Label: "Implement", Status: "done"})
	must(t, d.record(start))
	must(t, d.record(missionEnd("completed", 1, 1)))

	docs := inventoryStart(dashInventoryTask{ID: "guide", Label: "Document", Status: "pending"})
	docs.Cycle, docs.EventID = "002", "docs"
	docs.Mission.Type, docs.Mission.Scope, docs.Mission.Expected = "maintenance", "documentation", "updated guide"
	must(t, d.record(docs))
	s := inventoryStories(t, d)[0]
	if s.Result != nil || s.Completed != 0 || !reflect.DeepEqual(s.Inventory, docs.Inventory) ||
		s.History[1].Result.Status != "completed" || s.History[0].Inventory.Tasks[0].ID != "code" {
		t.Fatal("documentation inherited progress or changed the archived implementation")
	}
}

func TestInventoryReopenedReview(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	start := inventoryStart(dashInventoryTask{ID: "test", Label: "Verify", Status: "done"})
	must(t, d.record(start))
	ci := inventoryEvent("delivery.updated", "ci")
	ci.PullRequest, ci.CI = "1", "success"
	must(t, d.record(ci))
	end := missionEnd("completed", 1, 1)
	end.Result.After = ci.EventID
	must(t, d.record(end))
	ci.EventID, ci.PullRequest = "new", "2"
	must(t, d.record(ci))
	archived := inventoryStories(t, d)[0]
	if archived.Result == nil || archived.Completed != 1 {
		t.Fatal("delivery changed the archived result")
	}
	review := inventoryEvent("phase.changed", "reopen")
	review.Phase, review.CausationID = "review.started", ci.EventID
	must(t, d.record(review))
	s := inventoryStories(t, d)[0]
	if s.Completed != 0 || s.Result != nil || s.Inventory.Tasks[0].Status != "pending" {
		t.Fatal("reopened review inherited completed work")
	}
	end.EventID, end.Result.After = "again", review.EventID
	if d.record(end) == nil {
		t.Fatal("closed a fresh review with stale work")
	}
}

func TestInventoryBoundDecision(t *testing.T) {
	for _, change := range []string{"target", "PR", "attempt", "unrelated"} {
		t.Run(change, func(t *testing.T) {
			d := dashboard{dir: t.TempDir()}
			must(t, d.record(inventoryStart(dashInventoryTask{ID: "ask", Label: "Decide", Status: "decision"})))
			ci := inventoryEvent("delivery.updated", "ci")
			ci.PullRequest, ci.Base, ci.CI = "1", strings.Repeat("a", 40), "success"
			must(t, d.record(ci))
			q := inventoryEvent("decision.requested", "question")
			q.Question, q.DecisionID, q.Options, q.Base = "Proceed?", "vote", []string{"yes", "no"}, ci.Base
			if change == "unrelated" {
				q.Base = ""
			}
			must(t, d.record(q))
			update := inventoryEvent("delivery.updated", "change")
			switch change {
			case "PR":
				update.PullRequest = "2"
			case "attempt":
				update.CI = "running"
			default:
				update.Base, update.PullRequest = strings.Repeat("b", 40), ci.PullRequest
			}
			must(t, d.record(update))
			s := inventoryStories(t, d)[0]
			reply := inventoryEvent("decision.recorded", "reply")
			reply.DecisionID, reply.CausationID, reply.Option = q.DecisionID, q.EventID, "yes"
			if change == "unrelated" {
				if s.Decision == nil || s.Session != "waiting" {
					t.Fatal("independent decision lost")
				}
				must(t, d.record(reply))
				inventoryStories(t, d)
			} else if s.Decision != nil || s.Session != "running" || d.record(reply) == nil {
				t.Fatal("stale candidate decision survived")
			}
		})
	}
}
