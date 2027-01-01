package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

// The operator supplies rules and a single observation-only adapter separately
// from the journal. Nothing in an event is interpreted as a command.
type dispatchRule struct {
	OfflineAt                                                                                string
	CIEvent, PullRequest                                                                     string
	DuringDependency                                                                         bool
	ID, Run, Story, Cycle, Revision, After, Trigger, Option, Decision, Phase, Base, Requires string
}

// Continuations are selected by the operator. They inherit the predecessor's
// exact scope and checkpoint but never inherit permission to run during waits.
type dispatchStep struct {
	ID, Requires, Input string
}
type dispatchPlan struct {
	Continue       []dispatchStep
	Backlog        bool
	Parallel       int
	TimeoutSeconds int
	Rules          []dispatchRule
}
type dispatchJob struct {
	Rule, Run, Story, Cycle, Revision, Event, Trigger, Key string
}
type dispatchRecord struct {
	Job    dispatchJob
	Status string
	At     time.Time
}
type dispatchAction struct {
	Run, Story, Revision, Owner, Next, Evidence string
}

type dispatchState struct {
	BacklogError string
	Actions      []dispatchAction
	Activity     string
	Active       []string
	Records      map[string]dispatchRecord
	Waiting      map[string]string
}

func parseDispatch(data []byte) (dispatchPlan, error) {
	var p dispatchPlan
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&p); err != nil {
		return p, err
	}
	if decoder.Decode(new(any)) != io.EOF || p.Parallel < 1 || p.Parallel > 8 || p.TimeoutSeconds < 1 || p.TimeoutSeconds > 3600 || len(p.Rules) == 0 {
		return p, errors.New("invalid dispatch limits")
	}
	ids := map[string]bool{}
	validID := regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$")
	for _, r := range p.Rules {
		if !validID.MatchString(r.ID) || ids[r.ID] || r.Run == "" || r.Story == "" || r.Cycle == "" || r.Revision == "" || r.After == "" || r.Requires != "" && !ids[r.Requires] {
			return p, fmt.Errorf("invalid rule or prerequisite %q", r.ID)
		}
		if r.OfflineAt != "" && (r.Trigger != "ready" || r.DuringDependency || r.After != r.OfflineAt) {
			return p, errors.New("offline tasks require one pinned wait checkpoint")
		}
		if r.DuringDependency && r.Trigger != "ready" {
			return p, errors.New("only ready tasks can run during a dependency wait")
		}
		ids[r.ID] = true
		switch r.Trigger {
		case "decision.recorded":
			if r.Decision == "" || r.Option == "" {
				return p, errors.New("pin both decision and option")
			}
		case "ci.observation":
			if r.Base == "" || r.CIEvent == "" || r.PullRequest == "" {
				return p, errors.New("pin the successful CI event, pull request and base")
			}
		case "ci.terminal", "integration.merged":
			if r.Base == "" {
				return p, errors.New("missing target revision")
			}
		case "phase.changed":
			if r.Phase == "" {
				return p, errors.New("missing phase")
			}
		case "task.updated", "report.available", "session.completed", "reconcile", "ready":
		default:
			return p, fmt.Errorf("unknown trigger %q", r.Trigger)
		}
	}
	return p, nil
}

// Only the trusted plan directory can supply one-shot work. Journal text
// cannot create a task, select a worker, or broaden the monitored scope.
func (p dispatchPlan) withBacklog(raw []byte) (dispatchPlan, error) {
	var tasks []struct {
		OfflineAt                                        string
		ID, Run, Story, Cycle, Revision, After, Requires string
		DuringDependency                                 bool
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&tasks) != nil || tasks == nil || dec.Decode(new(any)) != io.EOF {
		return p, errors.New("invalid backlog")
	}
	next := p
	next.Rules = append([]dispatchRule(nil), p.Rules...)
	for _, task := range tasks {
		found := false
		for _, r := range p.Rules {
			if r.Run == task.Run && r.Story == task.Story && r.Revision == task.Revision && r.Cycle == task.Cycle {
				found = true
				break
			}
		}
		if !found {
			return p, errors.New("unmonitored backlog scope")
		}
		next.Rules = append(next.Rules, dispatchRule{ID: task.ID, Run: task.Run, Story: task.Story, Cycle: task.Cycle, Revision: task.Revision, After: task.After, Requires: task.Requires, Trigger: "ready", DuringDependency: task.DuringDependency, OfflineAt: task.OfflineAt})
	}
	encoded, err := json.Marshal(next)
	if err != nil {
		return p, err
	}
	checked, err := parseDispatch(encoded)
	if err != nil {
		return p, err
	}
	return checked, nil
}

func (r dispatchRule) match(s dashStory) (dispatchJob, string) {
	empty := dispatchJob{}
	if s.Revision != r.Revision || s.Cycle != r.Cycle {
		return empty, "revision changed"
	}
	if (s.Session == "stopped" || s.Session == "failed") && r.Trigger != "reconcile" {
		return empty, "session interrupted"
	}
	if s.Decision != nil && r.Trigger != "ci.terminal" && r.Trigger != "ci.observation" && r.Trigger != "report.available" && r.Trigger != "reconcile" && r.Trigger != "ready" && r.Trigger != "decision.recorded" {
		return empty, "human decision"
	}
	armed := false
	var hit dashEvent
	for _, e := range s.History {
		if e.EventID == r.After {
			armed = true
			if r.Trigger == "ready" && e.Cycle == r.Cycle && e.Revision == r.Revision {
				hit = e
				break
			}
			continue
		}
		if !armed || e.Revision != r.Revision || e.Cycle != r.Cycle {
			continue
		}
		switch r.Trigger {
		case "reconcile":
			// Read-only routing after a journal change, never permission to act.
		case "ci.observation":
			if e.EventID != r.CIEvent || e.PullRequest != r.PullRequest || e.CI != "SUCCESS" ||
				e.LocalSHA != r.Revision || e.RemoteSHA != r.Revision || s.Integration == "merged" ||
				(s.Session != "running" && !(s.Session == "waiting" && s.Decision != nil)) {
				continue
			}
			fallthrough
		case "ci.terminal":
			if e.Type != "delivery.updated" || !terminalCI(e.CI) || e.Base != r.Base || s.LastCI == nil || s.LastCI.EventID != e.EventID || s.CIFreshness != "current" {
				continue
			}
		case "integration.merged":
			if e.Type != "delivery.updated" || e.Integration != "merged" || s.Integration != "merged" || e.Base != r.Base || e.MergeCommit == "" {
				continue
			}
		case "decision.recorded":
			if e.Type != r.Trigger || e.DecisionID != r.Decision || e.Option != r.Option {
				continue
			}
		case "phase.changed":
			if e.Type != r.Trigger || e.Phase != r.Phase || s.Phase != r.Phase {
				continue
			}
		default:
			if e.Type != r.Trigger {
				continue
			}
		}
		hit = e
	}
	if !armed {
		return empty, "checkpoint missing"
	}
	if hit.EventID == "" {
		return empty, "waiting for event"
	}
	j := dispatchJob{Rule: r.ID, Run: r.Run, Story: r.Story, Cycle: r.Cycle, Revision: r.Revision, Event: hit.EventID, Trigger: r.Trigger}
	b, _ := json.Marshal(j)
	j.Key = fmt.Sprintf("%x", sha256.Sum256(b))
	if r.Trigger == "ready" {
		if s.Session != "running" {
			return j, "session not running"
		}
		if s.Decision != nil {
			return j, "human decision"
		}
		// A single trusted offline check may target a specific delivery wait.
		// Another wait, a decision, a new revision or a cleared wait invalidates it.
		if r.OfflineAt != "" {
			if s.Wait == nil || s.Wait.EventID != r.OfflineAt || s.Wait.Phase != s.Phase ||
				(s.Phase != "wait.external" && s.Phase != "wait.dependency") {
				return j, "offline checkpoint no longer active"
			}
			return j, ""
		}
		if (s.Wait != nil || s.Phase == "wait.external" || s.Phase == "wait.dependency") && !(r.DuringDependency && s.Phase == "wait.dependency" && s.Wait != nil && s.Wait.Phase == "wait.dependency") {
			return j, "waiting for prerequisite"
		}
	}
	if r.Trigger == "decision.recorded" && s.Decision != nil {
		return j, "human decision"
	}
	return j, ""
}

func (p dispatchPlan) expandNext(dir string) (dispatchPlan, error) {
	if len(p.Continue) == 0 {
		return p, nil
	}
	known := map[string]dispatchRule{}
	for _, r := range p.Rules {
		known[r.ID] = r
	}
	next := p
	next.Rules = append([]dispatchRule(nil), p.Rules...)
	unavailable := map[string]bool{}
	for _, step := range p.Continue {
		parent, ok := known[step.Requires]
		_, duplicate := known[step.ID]
		if !ok || parent.Trigger != "ready" || duplicate || !regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$").MatchString(step.ID) {
			return p, errors.New("invalid continuation or predecessor")
		}
		r := dispatchRule{ID: step.ID, Requires: parent.ID, Trigger: "ready", Run: parent.Run, Story: parent.Story, Cycle: parent.Cycle, Revision: parent.Revision, After: parent.After}
		known[r.ID] = r
		missing := unavailable[parent.ID]
		if step.Input != "" {
			if !regexp.MustCompile("^[a-z][a-z0-9-]{0,62}[.]json$").MatchString(step.Input) {
				return p, errors.New("invalid continuation input")
			}
			info, err := os.Lstat(filepath.Join(dir, "inputs", step.Input))
			if os.IsNotExist(err) {
				missing = true
			} else if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return p, errors.New("invalid continuation file")
			}
		}
		unavailable[r.ID] = missing
		if !missing {
			next.Rules = append(next.Rules, r)
		}
	}
	return next, nil
}

func dispatchBatch(p dispatchPlan, stories []dashStory, state *dispatchState, save func() error, execute func(dispatchJob) error) error {
	state.Waiting = map[string]string{}
	if state.BacklogError != "" {
		state.Waiting["backlog.error"] = state.BacklogError
	}
	state.Active = nil
	state.Activity = "idle"
	state.Actions = nil
	ready := map[string]bool{}
	busy := map[[2]string]bool{}
	var jobs []dispatchJob
	for _, r := range p.Rules {
		k := [2]string{r.Run, r.Story}
		reason := "story missing"
		var job dispatchJob
		for _, s := range stories {
			if s.RunID == r.Run && s.Story == r.Story {
				job, reason = r.match(s)
				break
			}
		}
		// A later wait cannot undo a completed, scope-bound backlog item.
		if (r.Trigger == "ready" || r.Trigger == "decision.recorded") && job.Key != "" && state.Records[job.Key].Status == "done" {
			ready[r.ID] = true
			continue
		}
		if reason == "" && r.Requires != "" && !ready[r.Requires] {
			reason = "prerequisite " + r.Requires
		}
		if reason != "" {
			state.Waiting[r.ID] = reason
			continue
		}
		if rec, ok := state.Records[job.Key]; ok {
			ready[r.ID] = rec.Status == "done"
			if !ready[r.ID] {
				state.Waiting[r.ID] = "inspect " + rec.Status
			}
			continue
		}
		if busy[k] || len(jobs) >= p.Parallel {
			state.Waiting[r.ID] = "queued"
			continue
		}
		busy[k] = true
		state.Active = append(state.Active, r.ID)
		state.Records[job.Key] = dispatchRecord{job, "started", time.Now().UTC()}
		jobs = append(jobs, job)
	}
	if len(jobs) > 0 {
		state.Activity = "working"
	} else {
		state.reconcileOpen(p, stories)
	}
	// Commit before starting. An interrupted or failed action needs inspection.
	if err := save(); err != nil {
		return err
	}
	completed := make(chan dispatchRecord, len(jobs))
	for _, job := range jobs {
		go func() {
			status := "done"
			if err := execute(job); err != nil {
				status = "failed"
			}
			completed <- dispatchRecord{job, status, time.Now().UTC()}
		}()
	}
	var err error
	for range jobs {
		rec := <-completed
		state.Records[rec.Job.Key] = rec
		for i, id := range state.Active {
			if id == rec.Job.Rule {
				state.Active = append(state.Active[:i], state.Active[i+1:]...)
				break
			}
		}
		if len(state.Active) == 0 {
			state.Activity = "rechecking"
		}
		err = errors.Join(err, save())
	}
	return err
}

// Inspect every open story in the monitored runs, even if its own rule is
// missing or stale. A consumed event is not evidence of story completion.
func (state *dispatchState) reconcileOpen(p dispatchPlan, stories []dashStory) {
	runs := map[string]bool{}
	for _, r := range p.Rules {
		runs[r.Run] = true
	}
	if len(state.Waiting) > 0 {
		state.Activity = "waiting"
	}
	for _, s := range stories {
		if !runs[s.RunID] || s.Session == "completed" {
			continue
		}
		a := dispatchAction{Run: s.RunID, Story: s.Story, Revision: s.Revision, Owner: "coordinator", Evidence: s.Message}
		switch {
		case s.Decision != nil:
			a.Owner = "human"
			a.Next = s.Decision.Question
			state.Activity = "decision"
		case s.Session == "stopped" || s.Session == "failed":
			a.Next = "Inspect the interrupted session before resuming"
		case s.Wait != nil || s.Phase == "wait.dependency" || s.Phase == "wait.external":
			a.Next = "Check the blocked stage and schedule independent validation"
			if s.Wait != nil && s.Wait.Actor == "Promotion" {
				a.Next = "Promotion pending. Independent offline checks can proceed."
			}
		default:
			a.Next = "Schedule the next authorized task or report the exact blocker"
		}
		state.Actions = append(state.Actions, a)
		if state.Activity != "decision" {
			state.Activity = "action_required"
		}
	}
}

var dispatchPage = template.Must(template.New("dispatch").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta http-equiv="refresh" content="5"><title>IAFlow dispatch</title>
<style>body{font:16px system-ui;max-width:70rem;margin:auto;padding:2rem}section{border-left:4px solid #3475ac;padding:0 1rem;margin:2rem 0}section.human{border-color:#ca6900}small{overflow-wrap:anywhere}</style>
<h1>IAFlow &middot; {{.Activity}}</h1>
{{range .Active}}<p>Running &middot; {{.}}</p>{{end}}
{{range .Actions}}<section class="{{.Owner}}"><h2>#{{.Story}} &middot; {{.Owner}}</h2><strong>{{.Next}}</strong><p>{{.Evidence}}</p><small>{{.Run}} &middot; {{.Revision}}</small></section>{{end}}
{{range $rule,$reason:=.Waiting}}<p>{{$rule}} &middot; {{$reason}}</p>{{end}}</html>`))

func dispatchCommand(args []string) error {
	if len(args) < 4 || !filepath.IsAbs(args[3]) {
		return errors.New("usage: iaflow dispatch EVENTS STATE PLAN ABSOLUTE_WORKER [ARG...]")
	}
	events, dir, plan := args[0], args[1], args[2]
	var p dispatchPlan
	return dashLocked(dir, func() error {
		file := filepath.Join(dir, "dispatch.json")
		state := dispatchState{Records: map[string]dispatchRecord{}}
		previous, err := os.ReadFile(file)
		if err == nil {
			if json.Unmarshal(previous, &state) != nil || state.Records == nil {
				return errors.New("corrupt dispatch state")
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		pageReady := false
		save := func() error {
			b, err := json.MarshalIndent(state, "", "  ")
			if err != nil {
				return err
			}
			if bytes.Equal(b, previous) && pageReady {
				return nil
			}
			if err := dashWrite(file, b); err != nil {
				return err
			}
			var page bytes.Buffer
			if err := dispatchPage.Execute(&page, state); err != nil {
				return err
			}
			if err := dashWrite(filepath.Join(dir, "actions.html"), page.Bytes()); err != nil {
				return err
			}
			if len(state.Actions) > 0 {
				fmt.Println(state.Activity, "open stories", len(state.Actions), "see actions.html")
			}
			pageReady = true
			previous = b
			return nil
		}
		run := func(job dispatchJob) error {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.TimeoutSeconds)*time.Second)
			defer cancel()
			b, _ := json.Marshal(job)
			cmd := exec.CommandContext(ctx, args[3], args[4:]...)
			cmd.Stdin = bytes.NewReader(b)
			fmt.Println("starting", job.Rule, job.Key)
			err := cmd.Run()
			if err != nil {
				fmt.Println("failed", job.Rule, err)
			} else {
				fmt.Println("finished", job.Rule)
			}
			return err
		}
		for {
			if fi, statErr := os.Stat(events); statErr != nil || !fi.IsDir() {
				return errors.New("dashboard journal unavailable")
			}
			// A trusted operator may atomically replace the plan while we are idle.
			data, err := os.ReadFile(plan)
			if err != nil {
				return err
			}
			p, err = parseDispatch(data)
			if err != nil {
				return err
			}
			state.BacklogError = ""
			if p.Backlog {
				raw, readErr := os.ReadFile(filepath.Join(filepath.Dir(plan), "backlog.json"))
				if readErr != nil {
					state.BacklogError = "backlog unavailable"
				} else {
					var queueErr error
					p, queueErr = p.withBacklog(raw)
					if queueErr != nil {
						state.BacklogError = queueErr.Error()
					}
				}
			}
			if state.BacklogError == "" {
				var expandErr error
				p, expandErr = p.expandNext(filepath.Dir(plan))
				if expandErr != nil {
					state.BacklogError = expandErr.Error()
				}
			}
			journal, _, err := dashRead(events)
			if err != nil {
				return err
			}
			stories, err := replayJournal(journal, len(journal))
			if err != nil {
				return err
			}
			if err := dispatchBatch(p, stories, &state, save, run); err != nil {
				return err
			}
			if state.Activity != "rechecking" {
				time.Sleep(2 * time.Second)
			}
		}
	})
}
