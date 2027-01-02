package main

import (
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
)

// Reconciliation is a read model. It never schedules a job or changes the
// source events used for decisions, mission completion or delivery.
type dashReconciliation struct {
	From, To                                      time.Time
	Stories, Closures, Partial, Gaps, Recurrences int
	Proposals                                     []dashCorrection `json:",omitempty"`
}

type dashGap struct {
	Code, Class, Owner, Evidence, Next string
	Dependency                         string `json:",omitempty"`
}

type dashLink struct {
	RunID, Story, Cycle, Revision string
}

// After pins the source journal, Previous the latest change to the overlay.
// A link also pins the independently verified provider's exact checkpoint.
type dashCorrection struct {
	Kind           string `json:"kind"`
	RunID          string `json:"runId"`
	Story          string `json:"story"`
	Cycle          string `json:"cycle"`
	Revision       string `json:"revision"`
	After          string `json:"after"`
	Previous       string `json:"previous,omitempty"`
	Dependency     string `json:"dependency,omitempty"`
	TargetRun      string `json:"targetRun,omitempty"`
	TargetCycle    string `json:"targetCycle,omitempty"`
	TargetRevision string `json:"targetRevision,omitempty"`
	TargetAfter    string `json:"targetAfter,omitempty"`
	Source         string `json:"source,omitempty"`
	Completed      int    `json:"completed,omitempty"`
	Planned        int    `json:"planned,omitempty"`
	Undo           string `json:"undo,omitempty"`
}

func (d dashboard) previewReconciliation(w io.Writer) error {
	events, warnings, err := dashRead(d.dir)
	if err != nil {
		return err
	}
	stories, err := replayJournal(events, len(events))
	if err != nil {
		return err
	}
	summary, err := d.reconcile(stories)
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(struct {
		Reconciliation dashReconciliation
		Stories        []dashStory
		Warnings       []string
	}{summary, stories, warnings})
}

func (d dashboard) reconcile(stories []dashStory) (dashReconciliation, error) {
	records, err := d.readCorrections()
	if err != nil {
		return dashReconciliation{}, err
	}
	return reconcileStories(stories, records), nil
}

// Called under the dashboard lock. A preview is data, never authority.
// Only a currently offered operation may be recorded.
func (d dashboard) validateCorrection(c dashCorrection, records []dashCorrectionRecord) error {
	events, warnings, err := dashRead(d.dir)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		if strings.HasPrefix(warning, "Incomplete record") {
			return errors.New("incomplete source journal; recover it and preview again")
		}
	}
	stories, err := replayJournal(events, len(events))
	if err != nil {
		return err
	}
	if !slices.Contains(reconcileStories(stories, records).Proposals, c) {
		return errors.New("stale or ineligible correction; run dashboard reconcile again")
	}
	return nil
}

// A diagnostic cites the event that explains it. Correction checkpoints
// still use the latest event, including unrelated activity.
type gapSources struct{ start, balance string }

func (m *dashReconciliation) observe(s *dashStory) gapSources {
	var sources gapSources
	var seenGap bool
	var progress dashStory
	for _, e := range s.History {
		if m.From.IsZero() || e.Timestamp.Before(m.From) {
			m.From = e.Timestamp
		}
		if e.Timestamp.After(m.To) {
			m.To = e.Timestamp
		}
		if e.Type == "cycle.started" {
			sources.start = e.EventID
		}
		if e.Type == "cycle.started" || e.Type == "task.updated" {
			sources.balance = e.EventID
			progress.Completed, progress.Planned = e.Completed, e.Planned
		}
		if e.Type != "session.completed" {
			continue
		}
		m.Closures++
		sources.balance = e.EventID
		progress.trackMission(e)
		if e.Result != nil {
			if e.Result.Status == "partial" {
				m.Partial++
			}
			continue
		}
		// Count recurring observations, not the number of times a preview
		// was opened. A compensation never changes this historical measure.
		if progress.BalanceWarning != "" || e.Completed < e.Planned {
			if seenGap {
				m.Recurrences++
			}
			seenGap = true
		}
	}
	return sources
}

type reconciliationKey struct{ run, story string }

func reconcileStories(stories []dashStory, records []dashCorrectionRecord) dashReconciliation {
	m := dashReconciliation{Stories: len(stories)}
	last := map[reconciliationKey]string{}
	active := map[dashCorrection]string{}
	for _, r := range records {
		c := r.Correction
		last[reconciliationKey{c.RunID, c.Story}] = r.EventID
		c.Previous = ""
		if c.Undo != "" {
			c.Undo = ""
			delete(active, c)
		} else {
			active[c] = r.EventID
		}
	}
	byID := map[string][]*dashStory{}
	for i := range stories {
		s := &stories[i]
		byID[s.Story] = append(byID[s.Story], s)
	}
	for i := range stories {
		s := &stories[i]
		sources := m.observe(s)
		if len(s.History) == 0 {
			continue
		}
		after := s.History[len(s.History)-1].EventID
		checkpoint := dashCorrection{RunID: s.RunID, Story: s.Story, Cycle: s.Cycle, Revision: s.Revision, After: after}
		offer := func(c dashCorrection) bool {
			c.Undo = active[c]
			c.Previous = last[reconciliationKey{s.RunID, s.Story}]
			m.Proposals = append(m.Proposals, c)
			if c.Undo == "" {
				return false
			}
			s.Corrections = append(s.Corrections, c.Undo)
			return true
		}
		s.diagnoseBalance(checkpoint, sources.balance, offer)
		s.diagnoseDependencies(checkpoint, sources.start, byID, offer)
		if q := s.Decision; q != nil {
			s.Gaps = append(s.Gaps, dashGap{Code: "decision", Class: "human", Owner: "requester", Evidence: q.EventID, Next: "Answer the outstanding question in its original context."})
		}
		if s.CIAction != "" {
			s.Gaps = append(s.Gaps, dashGap{Code: "ci", Class: "investigation", Owner: "coordinator", Evidence: s.ciGapEvidence(), Next: s.CIAction})
		}
		if s.Review != nil && s.Review.Status == "requested" {
			s.Gaps = append(s.Gaps, dashGap{Code: "review", Class: "investigation", Owner: "coordinator", Evidence: s.Review.Trigger, Next: "Reconcile the requested review with the current CI attempt."})
		}
		m.Gaps += len(s.Gaps)
	}
	return m
}

// The story checkpoint moves on every update. Cite the attempt under
// investigation, or the observation that makes a head check necessary.
func (s *dashStory) ciGapEvidence() string {
	switch s.CIAction {
	case "verify-heads", "reconcile-heads":
		relevant := func(observed, current string) bool {
			if s.CIAction == "verify-heads" {
				return observed == "unknown" && current == observed
			}
			return observed != "" && observed == current && current != s.Revision
		}
		for i := len(s.History) - 1; i >= 0; i-- {
			e := s.History[i]
			if e.Type == "revision.changed" || e.Type == "cycle.started" {
				break
			}
			if relevant(e.LocalSHA, s.LocalSHA) || relevant(e.RemoteSHA, s.RemoteSHA) {
				return e.EventID
			}
		}
	case "verify-base-and-revision", "rerun-ci":
		if s.LastCI != nil {
			return s.LastCI.EventID
		}
	}
	return ""
}

// Only an explicit, complete legacy task list can justify a new balance.
// A verified merge is a reason to investigate, never proof of task status.
func (s *dashStory) diagnoseBalance(checkpoint dashCorrection, evidence string, offer func(dashCorrection) bool) {
	if s.Result != nil || s.Mission != nil {
		return
	}
	closed := s.Session == "completed"
	stale := s.Completed < s.Planned && (closed || s.Integration == "verified")
	if !stale && s.BalanceWarning == "" {
		return
	}
	gap := dashGap{Code: "balance", Class: "investigation", Owner: "mission owner", Evidence: evidence, Next: "Check the recorded task evidence and account for remaining work."}
	if closed && stale && s.Decision == nil && s.Wait == nil && s.NextCycle == "" {
		foundClosure := false
		for i := len(s.History) - 1; i >= 0; i-- {
			e := s.History[i]
			if e.Cycle != s.Cycle || e.Revision != s.Revision {
				break
			}
			if e.Type == "revision.changed" || e.Phase == "review.started" ||
				e.Type == "delivery.updated" && (e.PullRequest != "" || e.TargetBranch != "" || e.Base != "" ||
					e.CI != "" || e.LocalSHA != "" || e.RemoteSHA != "") {
				break
			}
			if e.Type == "session.completed" {
				if foundClosure || e.Planned != 0 || e.Completed != 0 {
					break
				}
				foundClosure = true
			}
			if e.Type != "task.updated" && e.Type != "cycle.started" {
				if len(e.Tasks) != 0 {
					break
				}
				continue
			}
			if foundClosure && e.Planned == s.Planned && len(e.Tasks) == s.Planned && !slices.ContainsFunc(e.Tasks, func(t dashTask) bool { return t.Status != "done" }) {
				c := checkpoint
				c.Kind, c.Source, c.Completed, c.Planned = "balance", e.EventID, len(e.Tasks), len(e.Tasks)
				if !fitsCorrection(c) {
					break
				}
				if offer(c) {
					s.Completed, s.BalanceWarning = c.Completed, ""
					return
				}
				gap.Class, gap.Evidence = "deterministic", e.EventID
				gap.Next = "Review the complete task list and authorize the proposed display balance separately."
			}
			break
		}
	}
	s.Gaps = append(s.Gaps, gap)
}

func (s *dashStory) reconciliationDependencies() []string {
	ids := s.DependsOn
	if s.Wait != nil && s.Wait.Phase == "wait.dependency" {
		ids = slices.Concat(ids, s.Wait.DependsOn)
	}
	seen := map[string]bool{}
	var unique []string
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}

func (s *dashStory) diagnoseDependencies(checkpoint dashCorrection, start string, byID map[string][]*dashStory, offer func(dashCorrection) bool) {
	waiting := map[string]string{}
	if wait := s.Wait; wait != nil && wait.Phase == "wait.dependency" {
		for _, id := range wait.DependsOn {
			waiting[id] = wait.EventID
		}
	}
	for _, id := range s.reconciliationDependencies() {
		candidates := byID[id]
		if slices.ContainsFunc(candidates, func(other *dashStory) bool { return other.RunID == s.RunID }) {
			continue
		}
		evidence, ok := waiting[id]
		if !ok {
			evidence = start
		}
		gap := dashGap{Code: "dependency", Class: "investigation", Owner: "coordinator", Evidence: evidence, Dependency: id, Next: "Locate the exact prerequisite. Check for missing or ambiguous runs."}
		if len(candidates) == 1 {
			target := candidates[0]
			if target.Session == "completed" && target.Integration == "verified" && target.Decision == nil && target.Wait == nil && len(target.History) > 0 {
				c := checkpoint
				c.Kind, c.Dependency, c.TargetRun = "link", id, target.RunID
				c.TargetCycle, c.TargetRevision = target.Cycle, target.Revision
				c.TargetAfter = target.History[len(target.History)-1].EventID
				if !fitsCorrection(c) {
					s.Gaps = append(s.Gaps, gap)
					continue
				}
				if offer(c) {
					if s.LinkedDependencies == nil {
						s.LinkedDependencies = map[string]dashLink{}
					}
					s.LinkedDependencies[id] = dashLink{target.RunID, id, target.Cycle, target.Revision}
					continue
				}
				gap.Class, gap.Owner = "human", "mission owner"
				gap.Next = "Confirm the proposed cross-run reference before authorizing a display link."
			}
		}
		s.Gaps = append(s.Gaps, gap)
	}
}
