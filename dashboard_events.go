package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// replayDashboard consumes storage order. Sequence, not wall time, orders
// events. Runs may be interleaved but never share story or decision state.
func replayDashboard(events []dashEvent) ([]dashStory, error) {
	type key struct{ run, id string }
	sequences := map[string]int{}
	ids := map[key]bool{}
	indexes := map[key]int{}
	stories := []dashStory{}
	for _, e := range events {
		if e.Version != 1 || strings.TrimSpace(e.RunID) == "" || strings.TrimSpace(e.Story) == "" || strings.TrimSpace(e.EventID) == "" || strings.TrimSpace(e.Revision) == "" || strings.TrimSpace(e.Cycle) == "" || e.Timestamp.IsZero() {
			return nil, errors.New("incomplete or unsupported dashboard event")
		}
		id := key{e.RunID, e.EventID}
		sequences[e.RunID]++
		if ids[id] || e.Sequence != sequences[e.RunID] {
			return nil, fmt.Errorf("duplicate ID or out-of-order dashboard event at sequence %d", e.Sequence)
		}
		ids[id] = true
		k := key{e.RunID, e.Story}
		i, ok := indexes[k]
		if !ok {
			i = len(stories)
			indexes[k] = i
			stories = append(stories, dashStory{RunID: e.RunID, Story: e.Story, Verdict: "unknown"})
		}
		s := &stories[i]
		if err := s.applyEvent(e); err != nil {
			return nil, fmt.Errorf("dashboard event %d: %w", e.Sequence, err)
		}
		s.trackReview(e)
		s.Updated = e.Timestamp
		s.Actor = cmp.Or(e.Actor, s.Actor)
		s.Message = e.Message
		s.History = append(s.History, e)
	}
	return stories, nil
}

func (s *dashStory) usedCycle(cycle string) bool {
	for _, e := range s.History {
		if e.Type == "cycle.started" && e.Cycle == cycle {
			return true
		}
	}
	return false
}

func (s *dashStory) applyEvent(e dashEvent) error {
	if e.Planned < 0 || e.Completed < 0 || e.Completed > e.Planned {
		return errors.New("invalid task counts")
	}
	if e.Type == "cycle.started" {
		if s.usedCycle(e.Cycle) || s.Session == "running" || s.Decision != nil || (s.NextCycle != "" && s.NextCycle != e.Cycle) {
			return errors.New("unexpected cycle start")
		}
		s.Started, s.Cycle, s.Revision = e.Timestamp, e.Cycle, e.Revision
		s.Session, s.Phase, s.NextCycle = "running", cmp.Or(e.Phase, "planning"), ""
		s.Actor = e.Actor
		s.Base, s.Worktree, s.Branch = cmp.Or(e.Base, s.Base), cmp.Or(e.Worktree, s.Worktree), cmp.Or(e.Branch, s.Branch)
		s.DependsOn = e.DependsOn
		s.Planned, s.Completed = e.Planned, e.Completed
		s.Evidence = ""
		s.PullRequest, s.TargetBranch, s.MergeCommit, s.Release, s.Environment = "", "", "", "", ""
		s.CI, s.Integration, s.Deployment = "unknown", "unknown", "unknown"
		return nil
	}
	if e.Cycle != s.Cycle || (e.Type != "revision.changed" && e.Revision != s.Revision) {
		return errors.New("missing cycle start or stale cycle or revision")
	}

	switch e.Type {
	case "delivery.updated":
		if e.CI == "" && e.Integration == "" && e.Deployment == "" && e.PullRequest == "" && e.TargetBranch == "" && e.MergeCommit == "" && e.Release == "" && e.Environment == "" {
			return errors.New("missing delivery status")
		}
		// A new delivery target must not inherit evidence from a different one.
		changed := func(next, old string) bool { return next != "" && next != old }
		targetChanged := changed(e.PullRequest, s.PullRequest) || changed(e.TargetBranch, s.TargetBranch)
		if q := s.Decision; q != nil && humanPhase(q.Phase) && changed(e.Base, q.Base) {
			targetChanged = true
		}
		closed := e.Integration != "" && e.Integration != "unknown" && e.Integration != "pending"
		if r := s.Review; r != nil && r.ReportID != "" && (targetChanged || e.CI != "" || changed(e.MergeCommit, s.MergeCommit) || closed) {
			if s.Evidence == r.Evidence {
				s.Evidence = ""
			}
			if s.Decision != nil && s.Decision.CausationID == r.ReportID {
				s.Decision = nil
				if s.Session == "waiting" {
					s.Session = "running"
				}
			}
		}
		if targetChanged {
			s.Review = nil
			s.CI = "unknown"
		}
		if changed(e.PullRequest, s.PullRequest) {
			s.TargetBranch = ""
		}
		if targetChanged || changed(e.MergeCommit, s.MergeCommit) {
			s.Integration = "unknown"
			s.MergeCommit = ""
			s.Release = ""
			s.Deployment = "unknown"
		}
		if changed(e.Release, s.Release) || changed(e.Environment, s.Environment) {
			s.Deployment = "unknown"
		}
		s.PullRequest = cmp.Or(e.PullRequest, s.PullRequest)
		s.TargetBranch = cmp.Or(e.TargetBranch, s.TargetBranch)
		s.MergeCommit = cmp.Or(e.MergeCommit, s.MergeCommit)
		s.Release = cmp.Or(e.Release, s.Release)
		s.Environment = cmp.Or(e.Environment, s.Environment)
		s.CI, s.Integration, s.Deployment = cmp.Or(e.CI, s.CI), cmp.Or(e.Integration, s.Integration), cmp.Or(e.Deployment, s.Deployment)
	case "report.available":
		if strings.TrimSpace(e.Evidence) == "" {
			return errors.New("missing report reference")
		}
		if humanPhase(e.Phase) {
			if err := s.attestationReport(e); err != nil {
				return err
			}
		}
		s.Evidence = e.Evidence
	case "session.stopped", "session.failed":
		if s.Session != "running" && s.Session != "waiting" {
			return errors.New("no active session")
		}
		s.Session = strings.TrimPrefix(e.Type, "session.")
	case "phase.changed":
		if s.Session == "completed" && s.Review != nil && s.Review.Status == "requested" && e.Phase == "review.started" && e.CausationID == s.Review.Trigger {
			s.Session = "running"
		}
		if s.Session != "running" {
			return errors.New("event requires a running session")
		}
		return s.applyActivity(e)
	case "session.resumed":
		if s.Session != "stopped" && s.Session != "failed" {
			return errors.New("no interrupted session")
		}
		s.Session = "running"
		if s.Decision != nil {
			s.Session = "waiting"
		}
	case "revision.changed":
		if e.Revision == s.Revision || s.Session == "completed" || s.NextCycle != "" {
			return errors.New("invalid revision change")
		}
		s.Revision = e.Revision
		s.Decision, s.NextCycle = nil, ""
		if s.Session != "stopped" && s.Session != "failed" {
			s.Session = "running"
		}
		s.Evidence = ""
		s.PullRequest, s.TargetBranch, s.MergeCommit, s.Release, s.Environment = "", "", "", "", ""
		s.CI, s.Integration, s.Deployment = "unknown", "unknown", "unknown"
	case "launch.failed":
		if s.NextCycle == "" || (e.NextCycle != "" && e.NextCycle != s.NextCycle) {
			return errors.New("no matching pending launch")
		}
		s.Session = "launch failed"
	case "decision.recorded":
		d := s.Decision
		if d != nil && humanPhase(d.Phase) && e.NextCycle != "" {
			return errors.New("review replies cannot authorize a new cycle")
		}
		if d == nil || d.DecisionID != e.DecisionID || d.EventID != e.CausationID || !slices.Contains(d.Options, e.Option) || s.usedCycle(e.NextCycle) || strings.TrimSpace(e.NextCycle) != e.NextCycle {
			return errors.New("invalid or stale decision response")
		}
		s.Decision = nil
		if e.NextCycle != "" {
			s.Session, s.NextCycle = "pending launch", e.NextCycle
		} else if s.Session == "waiting" {
			s.Session = "running"
		}
	default:
		if s.Session != "running" {
			return errors.New("event requires a running session")
		}
		return s.applyActivity(e)
	}
	return nil
}

func (s *dashStory) applyActivity(e dashEvent) error {
	switch e.Type {
	case "phase.changed":
		if strings.TrimSpace(e.Phase) == "" {
			return errors.New("missing phase")
		}
		s.Phase = e.Phase
	case "task.updated":
		s.Planned, s.Completed = e.Planned, e.Completed
	case "validation.recorded":
		switch e.Verdict {
		case "GO", "NO GO", "PASS WITH RESERVATIONS":
			s.VerdictEvidence = e.Evidence
			s.Verdict, s.VerdictCycle, s.VerdictRevision, s.Evidence = e.Verdict, e.Cycle, e.Revision, e.Evidence
		default:
			return errors.New("unsupported validation verdict")
		}
	case "decision.requested":
		if strings.TrimSpace(e.DecisionID) == "" || strings.TrimSpace(e.Question) == "" || len(e.Options) == 0 || (e.Recommendation != "" && !slices.Contains(e.Options, e.Recommendation)) {
			return errors.New("invalid decision request")
		}
		seen := map[string]bool{}
		for _, option := range e.Options {
			if strings.TrimSpace(option) == "" || seen[option] {
				return errors.New("invalid decision options")
			}
			seen[option] = true
		}
		s.Decision, s.Session = &e, "waiting"
	case "session.completed":
		s.Session = "completed"
	default:
		return errors.New("unsupported dashboard event type")
	}
	return nil
}
