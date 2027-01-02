package main

import (
	"errors"
	"strings"
)

// Mission is an opt-in contract for one cycle. Outcome remains the business goal.
type dashMission struct {
	Type     string `json:"type"`
	Scope    string `json:"scope"`
	Expected string `json:"expected"`
}

type dashDestination struct {
	RunID    string `json:"runId"`
	Story    string `json:"story"`
	Cycle    string `json:"cycle"`
	Revision string `json:"revision"`
	Start    string `json:"start"`
}

func (d dashDestination) matches(e dashEvent) bool {
	return e.Type == "cycle.started" && d.RunID == e.RunID && d.Story == e.Story &&
		d.Cycle == e.Cycle && d.Revision == e.Revision && d.Start == e.EventID
}

type dashResult struct {
	Status      string           `json:"status"`
	After       string           `json:"after"`
	Completed   *int             `json:"completed,omitempty"`
	Planned     *int             `json:"planned,omitempty"`
	TaskFree    bool             `json:"taskFree,omitempty"`
	Remaining   string           `json:"remaining,omitempty"`
	Owner       string           `json:"owner,omitempty"`
	Resume      string           `json:"resume,omitempty"`
	Destination *dashDestination `json:"destination,omitempty"`
}

func (m dashMission) check() error {
	switch m.Type {
	case "analysis", "planning", "implementation", "validation", "review", "delivery", "deployment", "maintenance", "coordination":
	default:
		return errors.New("choose a supported mission type")
	}
	if strings.TrimSpace(m.Scope) == "" || strings.TrimSpace(m.Expected) == "" {
		return errors.New("declare mission scope and expected result at cycle start")
	}
	return nil
}

// Called under the journal lock on admission, and on replay using the same rules.
// Logs are grouped by run, so a recorded cross-run destination can appear later.
func (s *dashStory) checkMission(e dashEvent, events []dashEvent, stories []dashStory, index, committed int) error {
	if e.Mission != nil && e.Type != "cycle.started" || e.Result != nil && e.Type != "session.completed" {
		return errors.New("declare mission at cycle.started and result at session.completed")
	}
	if e.Type == "cycle.started" {
		if s.Mission != nil && s.Result == nil {
			return errors.New("resume the interrupted mission and record its result before starting another cycle")
		}
		if e.Mission != nil {
			return e.Mission.check()
		}
		return nil
	}
	if s.Mission != nil && s.Result == nil {
		if e.Type == "decision.recorded" && e.NextCycle != "" {
			return errors.New("record the reply without nextCycle, close the mission, then start the next cycle")
		}
		if e.Type == "task.updated" && e.Planned == 0 && e.Inventory == nil {
			return errors.New("supply a positive planned count for checked task updates; use result.taskFree only for work without tasks")
		}
	}
	if e.Type != "session.completed" {
		return nil
	}
	r := e.Result
	if s.Mission == nil {
		if r != nil {
			return errors.New("no checked mission in this cycle; inspect dashboard status before closing")
		}
		return nil
	}
	if r == nil {
		return errors.New("checked mission requires a result; use dashboard complete")
	}
	if s.Session != "running" || s.Decision != nil || s.NextCycle != "" {
		return errors.New("resolve any pending decision and resume the current mission before closing")
	}
	if len(s.History) == 0 || s.History[len(s.History)-1].EventID != r.After {
		return errors.New("stale result.after; refresh dashboard status and retry with the last story event ID")
	}
	if strings.TrimSpace(e.Evidence) == "" {
		return errors.New("supply closure evidence")
	}
	if e.Completed != 0 || e.Planned != 0 || len(e.Tasks) != 0 {
		return errors.New("use task.updated for task lists and result for the final counts")
	}
	if r.Completed == nil || r.Planned == nil {
		return errors.New("supply both result counts, including explicit zeros for task-free work")
	}
	done, total := *r.Completed, *r.Planned
	if s.Inventory != nil && (done != s.Completed || total != s.Planned) {
		return errors.New("final counts must match the inventory; reconcile tasks before closing")
	}
	if done < 0 || total < done || (total == 0) != r.TaskFree || (s.Planned > 0 && (total != s.Planned || done < s.Completed)) {
		return errors.New("inconsistent final balance; reconcile task.updated first or declare taskFree for 0/0")
	}
	switch r.Status {
	case "completed":
		if done != total || s.Wait != nil || strings.TrimSpace(r.Remaining) != "" || r.Owner != "" || r.Resume != "" {
			return errors.New("finish all tasks and clear waits or record an open result with remaining work")
		}
		// Do not let a count-only close contradict the latest recorded task list.
		for i := len(s.History) - 1; i >= 0; i-- {
			prior := s.History[i]
			if prior.Cycle != s.Cycle {
				break
			}
			if len(prior.Tasks) == 0 {
				continue
			}
			for _, task := range prior.Tasks {
				if task.Status != "done" || r.TaskFree {
					return errors.New("reconcile the recorded task list before completing this mission")
				}
			}
			break
		}
	case "partial", "suspended", "failed", "transferred", "superseded":
		if strings.TrimSpace(r.Remaining) == "" || strings.TrimSpace(r.Owner) == "" || strings.TrimSpace(r.Resume) == "" {
			return errors.New("identify remaining scope, owner and resume condition")
		}
	case "cancelled":
	default:
		return errors.New("choose a supported mission result status")
	}
	if r.Status != "transferred" && r.Status != "superseded" {
		if r.Destination != nil {
			return errors.New("only transfers and replacements take a destination")
		}
		return nil
	}
	dest := r.Destination
	if dest == nil || dest.RunID == s.RunID && dest.Story == s.Story {
		return errors.New("supply the exact cycle start of a different destination story")
	}
	for i, start := range events {
		if !dest.matches(start) {
			continue
		}
		if start.Mission == nil {
			break
		}
		if index < committed && (i < index || start.RunID != e.RunID) {
			// A later change to the destination cannot invalidate recorded history.
			return nil
		}
		if i < index {
			for _, target := range stories {
				if target.RunID == dest.RunID && target.Story == dest.Story &&
					target.Cycle == dest.Cycle && target.Revision == dest.Revision &&
					(target.Session == "running" || target.Session == "waiting") && target.Result == nil && target.Phase != "story.cancelled" {
					return nil
				}
			}
			return errors.New("destination is no longer active at that revision; refresh dashboard status")
		}
		// Only dashboard followup may introduce a destination in this same write.
		if i == index+1 && start.RunID == e.RunID && start.EventID == e.EventID+"/followup" &&
			start.CausationID == e.EventID && start.Revision == e.Revision && start.Timestamp.Equal(e.Timestamp) {
			return nil
		}
	}
	return errors.New("destination mission start not found; launch it first or use dashboard followup")
}

func (s *dashStory) trackMission(e dashEvent) {
	switch e.Type {
	case "cycle.started":
		s.Mission, s.Result, s.BalanceWarning = e.Mission, nil, ""
	case "revision.changed":
		s.Result, s.BalanceWarning = nil, ""
	case "phase.changed":
		if e.Phase == "review.started" {
			s.Result, s.BalanceWarning = nil, ""
		}
	case "session.completed":
		s.Result = e.Result
		s.BalanceWarning = ""
		if e.Result != nil {
			s.Completed, s.Planned = *e.Result.Completed, *e.Result.Planned
			return
		}
		// Old writers dropped zero fields. Preserve observations when the
		// closing record cannot establish a full final balance.
		switch {
		case e.Planned == 0:
			s.BalanceWarning = "Legacy final counts absent or ambiguous; retained previous progress"
		case e.Completed == 0:
			// A lone planned value is an observation, not evidence that
			// previously completed work was reset to zero.
			if s.Planned == 0 {
				s.Planned = e.Planned
			}
			s.BalanceWarning = "Legacy planned-only balance; review the last task update"
		default:
			if s.Planned != 0 && (s.Planned != e.Planned || e.Completed < s.Completed) {
				s.BalanceWarning = "Legacy final balance conflicts with previous progress; review task history"
			}
			s.Completed, s.Planned = e.Completed, e.Planned
		}
	}
}
