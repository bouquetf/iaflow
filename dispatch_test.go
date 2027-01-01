package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDispatchReply(t *testing.T) {
	r := dispatchRule{ID: "review", Run: "demo", Story: "A", Cycle: "001", Revision: "abc1234", After: "e3", Trigger: "decision.recorded", Decision: "choice", Option: "test"}
	events := cycleEvents()[:4]
	stories, err := replayDashboard(events)
	if err != nil {
		t.Fatal(err)
	}
	s := stories[0]
	if job, why := r.match(s); why != "" || job.Event != "e4" {
		t.Fatal(job, why)
	}
	for _, change := range []func(*dispatchRule){func(a *dispatchRule) { a.After = "e4" }, func(a *dispatchRule) { a.Decision = "other" }, func(a *dispatchRule) { a.Option = "stop" }, func(a *dispatchRule) { a.Revision = "new" }} {
		bad := r
		change(&bad)
		if _, why := bad.match(s); why == "" {
			t.Fatal(bad)
		}
	}
	p := dispatchPlan{Parallel: 2, Rules: []dispatchRule{r}}
	state := dispatchState{Records: map[string]dispatchRecord{}}
	saves, calls := 0, 0
	for range 2 {
		err := dispatchBatch(p, stories, &state, func() error { saves++; return nil }, func(j dispatchJob) error {
			if saves == 0 {
				t.Error("not persisted")
			}
			calls++
			return errors.New("failed")
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 || state.Waiting[r.ID] != "inspect failed" {
		t.Fatal(calls, state)
	}
}
func TestDispatchParallelAndDependency(t *testing.T) {
	p := dispatchPlan{Parallel: 2}
	var stories []dashStory
	for _, id := range []string{"a", "b", "c"} {
		r := dispatchRule{ID: id, Run: "run", Story: id, Cycle: "1", Revision: "abc", After: "start", Trigger: "task.updated"}
		if id == "c" {
			r.Requires = "a"
		}
		p.Rules = append(p.Rules, r)
		stories = append(stories, dashStory{RunID: r.Run, Story: id, Cycle: r.Cycle, Revision: r.Revision, Session: "running", History: []dashEvent{{EventID: "start"}, {EventID: "work", Revision: r.Revision, Cycle: r.Cycle, Type: r.Trigger}}})
	}
	state := dispatchState{Records: map[string]dispatchRecord{}}
	barrier := make(chan bool, 2)
	batch := func() {
		err := dispatchBatch(p, stories, &state, func() error { return nil }, func(j dispatchJob) error {
			if j.Rule != "c" {
				barrier <- true
				deadline := time.After(time.Second)
				for len(barrier) < 2 {
					select {
					case <-deadline:
						t.Error("serialized")
						return nil
					default:
						time.Sleep(time.Millisecond)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	batch()
	if len(state.Records) != 2 || state.Waiting["c"] == "" {
		t.Fatal(state)
	}
	batch()
	if len(state.Records) != 3 || len(state.Waiting) != 0 {
		t.Fatal(state)
	}
}
func TestDispatchCI(t *testing.T) {
	r := dispatchRule{ID: "check", Cycle: "1", Revision: "rev", Base: "base", After: "start", Trigger: "ci.terminal"}
	e := dashEvent{EventID: "ci", Cycle: r.Cycle, Revision: r.Revision, Base: r.Base, CI: "FAILURE", Type: "delivery.updated"}
	s := dashStory{Cycle: r.Cycle, Revision: r.Revision, LastCI: &e, CIFreshness: "current", History: []dashEvent{{EventID: "start"}, e}}
	if _, why := r.match(s); why != "" {
		t.Fatal(why)
	}
	s.CIFreshness = "stale"
	if _, why := r.match(s); why == "" {
		t.Fatal("stale CI")
	}
}
func TestDispatchPlan(t *testing.T) {
	for _, bad := range []string{"{}", `{"Parallel":2,"TimeoutSeconds":30,"Rules":[{"ID":"x","Run":"r","Story":"s","Cycle":"1","Revision":"a","After":"b","Trigger":"decision.recorded"}]}`, `{"command":"unsafe"}`} {
		if _, err := parseDispatch([]byte(bad)); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestDispatchInterruptionAndPendingChoice(t *testing.T) {
	r := dispatchRule{ID: "reconcile", Run: "demo", Story: "A", Cycle: "001", Revision: "abc1234", After: "e1", Trigger: "reconcile"}
	s, err := replayDashboard(cycleEvents()[:3])
	if err != nil {
		t.Fatal(err)
	}
	j, why := r.match(s[0])
	if why != "" || j.Event != "e3" {
		t.Fatal(j, why)
	}
	b := r
	b.Trigger = "task.updated"
	if _, reason := b.match(s[0]); reason != "human decision" {
		t.Fatal(reason)
	}
	p := dispatchPlan{Parallel: 1, Rules: []dispatchRule{r}}
	state := dispatchState{Records: map[string]dispatchRecord{j.Key: {Job: j, Status: "started"}}}
	run := func(dispatchJob) error { t.Fatal("unexpected repeat"); return nil }
	if err = dispatchBatch(p, s, &state, func() error { return nil }, run); err != nil || state.Waiting[r.ID] != "inspect started" {
		t.Fatal(err, state)
	}
	delete(state.Records, j.Key)
	if dispatchBatch(p, s, &state, func() error { return errors.New("disk full") }, run) == nil {
		t.Fatal("expected write error")
	}
}

func TestDispatchOtherSignals(t *testing.T) {
	for _, trigger := range []string{"phase.changed", "integration.merged", "task.updated", "session.completed", "report.available"} {
		r := dispatchRule{ID: "inspect", Run: "r", Story: "s", Cycle: "001", Revision: "head", After: "begin", Trigger: trigger, Base: "base", Phase: "test"}
		e := dashEvent{EventID: "next", Type: trigger, Cycle: r.Cycle, Revision: r.Revision, Phase: r.Phase}
		s := dashStory{RunID: r.Run, Story: r.Story, Cycle: r.Cycle, Revision: r.Revision, Phase: r.Phase}
		if trigger == "integration.merged" {
			e.Type = "delivery.updated"
			e.Integration = "merged"
			s.Integration = "merged"
			e.Base = "base"
			e.MergeCommit = "commit"
		}
		s.History = []dashEvent{{EventID: "begin"}, e}
		if job, why := r.match(s); why != "" || job.Event != "next" {
			t.Fatal(trigger, why)
		}
		s.Cycle = "002"
		if _, why := r.match(s); why == "" {
			t.Fatal(trigger)
		}
	}
}

func TestReadyDrainsWithoutAnotherSignal(t *testing.T) {
	events := cycleEvents()
	stories, err := replayDashboard(events[:1])
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseDispatch([]byte(`{"Parallel":2,"TimeoutSeconds":20,"Rules":[
 {"ID":"first","Run":"demo","Story":"A","Cycle":"001","Revision":"abc1234","After":"e1","Trigger":"ready"},
 {"ID":"second","Run":"demo","Story":"A","Cycle":"001","Revision":"abc1234","After":"e1","Requires":"first","Trigger":"ready"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	state := dispatchState{Records: map[string]dispatchRecord{}}
	var calls []string
	run := func(job dispatchJob) error { calls = append(calls, job.Rule); return nil }
	tick := func() {
		if err := dispatchBatch(p, stories, &state, func() error { return nil }, run); err != nil {
			t.Fatal(err)
		}
	}
	stories[0].Wait = &dashEvent{}
	tick()
	if state.Activity != "action_required" || len(calls) != 0 {
		t.Fatal(state)
	}
	stories[0].Wait = nil
	stories[0].Decision = &dashEvent{}
	tick()
	if len(calls) != 0 {
		t.Fatal(calls)
	}
	stories[0].Decision = nil
	tick()
	if state.Activity != "rechecking" || len(calls) != 1 {
		t.Fatal(state)
	}
	tick()
	tick()
	tick()
	if state.Activity != "action_required" || len(calls) != 2 || calls[0] != "first" || calls[1] != "second" {
		t.Fatal(calls, state)
	}
	stories[0].Decision = &dashEvent{}
	stories[0].Session = "waiting"
	tick()
	if state.Activity != "decision" || len(state.Waiting) != 0 {
		t.Fatal("completed work marked waiting", state)
	}
	stories[0].Revision = "unapproved"
	tick()
	if state.Activity != "decision" || len(calls) != 2 {
		t.Fatal(state)
	}
}

func TestDispatchContinuity(t *testing.T) {
	p := dispatchPlan{Rules: []dispatchRule{{Run: "r", Story: "finished"}}}
	stories := []dashStory{{RunID: "r", Story: "finished", Session: "completed"}, {RunID: "other", Story: "unrelated", Session: "running"}, {RunID: "r", Story: "open", Session: "running", Phase: "wait.external"}}
	state := dispatchState{}
	tick := func() {
		t.Helper()
		if err := dispatchBatch(p, stories, &state, func() error { return nil }, func(dispatchJob) error { t.Fatal("not authorized"); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	tick()
	if state.Activity != "action_required" || len(state.Actions) != 1 || state.Actions[0].Story != "open" {
		t.Fatal(state)
	}
	stories[2].Decision = &dashEvent{Question: "Proceed?"}
	tick()
	if state.Activity != "decision" || state.Actions[0].Next != "Proceed?" || state.Actions[0].Owner != "human" {
		t.Fatal(state)
	}
	stories[2].Decision = nil
	stories[2].Session = "completed"
	tick()
	if state.Activity != "waiting" || len(state.Actions) != 0 {
		t.Fatal(state)
	}
	p.Rules = nil
	tick()
	if state.Activity != "idle" {
		t.Fatal(state)
	}
}

func TestDispatchHotBacklog(t *testing.T) {
	p := dispatchPlan{Backlog: true, Parallel: 2, TimeoutSeconds: 30, Rules: []dispatchRule{{ID: "watch", Run: "r", Story: "029", Cycle: "1", Revision: "head", Trigger: "reconcile", After: "start"}}}
	work := dashStory{RunID: "r", Story: "029", Cycle: "1", Revision: "head", Session: "running", Phase: "wait.dependency", Wait: &dashEvent{Phase: "wait.dependency"}, History: []dashEvent{{EventID: "start", Cycle: "1", Revision: "head"}}}
	blocked := dashStory{RunID: "r", Story: "027", Session: "waiting", Decision: &dashEvent{Question: "review?"}}
	state := dispatchState{Records: map[string]dispatchRecord{}}
	var calls []string
	tick := func(plan dispatchPlan) {
		t.Helper()
		err := dispatchBatch(plan, []dashStory{blocked, work}, &state, func() error { return nil }, func(j dispatchJob) error { calls = append(calls, j.Rule); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	tick(p)
	raw := []byte(`[{"ID":"probe","Run":"r","Story":"029","Cycle":"1","Revision":"head","After":"start","DuringDependency":true},{"ID":"report","Run":"r","Story":"029","Cycle":"1","Revision":"head","After":"start","Requires":"probe","DuringDependency":true}]`)
	q, err := p.withBacklog(raw)
	if err != nil {
		t.Fatal(err)
	}
	work.Decision = &dashEvent{}
	tick(q)
	work.Decision = nil
	work.Phase = "wait.external"
	tick(q)
	if len(calls) != 0 {
		t.Fatal(calls)
	}
	work.Phase = "wait.dependency"
	tick(q)
	tick(q)
	tick(q)
	if len(calls) != 2 || calls[0] != "probe" || calls[1] != "report" || state.Activity != "decision" {
		t.Fatal(calls, state)
	}
	for _, bad := range []string{"null", "[", `[{"ID":"other","Command":"x"}]`, `[{"ID":"other","Run":"r","Story":"029","Cycle":"1","Revision":"changed","After":"start"}]`} {
		unchanged, err := p.withBacklog([]byte(bad))
		if err == nil || len(unchanged.Rules) != 1 {
			t.Fatal(bad)
		}
	}
}

func TestObservationRequiresExactSuccessfulBuild(t *testing.T) {
	r := dispatchRule{ID: "read", Trigger: "ci.observation", After: "start", Cycle: "1", Revision: "head", Base: "base", CIEvent: "build", PullRequest: "87"}
	e := dashEvent{EventID: "build", Cycle: "1", Revision: "head", Base: "base", CI: "SUCCESS", Type: "delivery.updated", PullRequest: "87", LocalSHA: "head", RemoteSHA: "head"}
	s := dashStory{Session: "running", Cycle: "1", Revision: "head", Decision: &dashEvent{}, LastCI: &e, CIFreshness: "current", History: []dashEvent{{EventID: "start"}, e}}
	if _, why := r.match(s); why != "" {
		t.Fatal(why)
	}
	s.Session = "waiting"
	if _, why := r.match(s); why != "" {
		t.Fatal(why)
	}
	s.Decision = nil
	if _, why := r.match(s); why == "" {
		t.Fatal("unrelated wait")
	}
	s.Decision = &dashEvent{}
	for _, change := range []func(*dashEvent){
		func(a *dashEvent) { a.CI = "FAILURE" }, func(a *dashEvent) { a.EventID = "other" },
		func(a *dashEvent) { a.PullRequest = "88" }, func(a *dashEvent) { a.Base = "old" },
		func(a *dashEvent) { a.RemoteSHA = "stale" }, func(a *dashEvent) { a.LocalSHA = "stale" },
	} {
		bad := e
		change(&bad)
		s.History[1] = bad
		s.LastCI = &bad
		if _, why := r.match(s); why == "" {
			t.Fatal("unbound observation")
		}
	}
}

func TestContinuationsFollowInputsWithoutNewEvents(t *testing.T) {
	dir := t.TempDir()
	r := dispatchRule{ID: "first", Run: "r", Story: "s", Cycle: "1", Revision: "head", After: "start", Trigger: "ready", DuringDependency: true}
	p := dispatchPlan{Parallel: 1, Rules: []dispatchRule{r}, Continue: []dispatchStep{{"second", "first", "pair.json"}, {"third", "second", ""}}}
	before, err := p.expandNext(dir)
	if err != nil || len(before.Rules) != 1 {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(dir, "inputs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "inputs", "pair.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := p.expandNext(dir)
	if err != nil || len(plan.Rules) != 3 || plan.Rules[1].DuringDependency {
		t.Fatal(err)
	}
	s := dashStory{RunID: "r", Story: "s", Cycle: "1", Revision: "head", Session: "running", History: []dashEvent{{EventID: "start", Cycle: "1", Revision: "head"}}}
	state := dispatchState{Records: map[string]dispatchRecord{}}
	var calls []string
	step := func() {
		if err := dispatchBatch(plan, []dashStory{s}, &state, func() error { return nil }, func(j dispatchJob) error { calls = append(calls, j.Rule); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	step()
	s.Decision = &dashEvent{}
	step()
	if len(calls) != 1 {
		t.Fatal(calls)
	}
	s.Decision = nil
	for range 4 {
		step()
	}
	if len(calls) != 3 || calls[1] != "second" || calls[2] != "third" {
		t.Fatal(calls)
	}
	for _, bad := range []dispatchStep{{"one", "one", ""}, {"first", "first", ""}, {"second", "first", "../file.json"}} {
		p.Continue = []dispatchStep{bad}
		if _, err := p.expandNext(dir); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestOfflineCheckBoundToOneWait(t *testing.T) {
	r := dispatchRule{ID: "measure", Run: "r", Story: "s", Cycle: "1", Revision: "head", Trigger: "ready", After: "gate", OfflineAt: "gate"}
	e := dashEvent{EventID: "gate", Phase: "wait.external", Type: "phase.changed", Revision: "head", Cycle: "1"}
	s := dashStory{RunID: "r", Story: "s", Cycle: "1", Revision: "head", Phase: e.Phase, Session: "running", Wait: &e, History: []dashEvent{e}}
	if _, reason := r.match(s); reason != "" {
		t.Fatal(reason)
	}
	for _, change := range []func(*dashStory){
		func(x *dashStory) { x.Wait = nil },
		func(x *dashStory) { x.Wait = &dashEvent{EventID: "new", Phase: e.Phase} },
		func(x *dashStory) { x.Decision = &dashEvent{} },
		func(x *dashStory) { x.Revision = "later" },
		func(x *dashStory) { x.Session = "stopped" },
	} {
		x := s
		change(&x)
		if _, reason := r.match(x); reason == "" {
			t.Fatal("stale or unauthorized check")
		}
	}
	p := dispatchPlan{Rules: []dispatchRule{{ID: "watch", Run: "r", Story: "s", Cycle: "1", Revision: "head", Trigger: "reconcile", After: "start"}}, Parallel: 1, TimeoutSeconds: 30}
	raw := []byte(`[{"ID":"offline","Run":"r","Story":"s","Cycle":"1","Revision":"head","After":"gate","OfflineAt":"gate"}]`)
	q, err := p.withBacklog(raw)
	if err != nil || q.Rules[1].OfflineAt != "gate" {
		t.Fatal(err)
	}
}
