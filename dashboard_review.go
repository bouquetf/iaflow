package main

import (
	"errors"
	"strings"
)

// Review is a projection of v1 events. It conveys no execution or approval rights.
type dashReview struct {
	Trigger, Status, Evidence, Summary, Verdict, ReportID string
	Checks                                                []string
}

func (s *dashStory) trackReview(e dashEvent) {
	switch e.Type {
	case "cycle.started", "revision.changed":
		s.Review = nil
	case "delivery.updated":
		if s.PullRequest == "" || s.MergeCommit != "" || (s.Integration != "unknown" && s.Integration != "pending") {
			s.Review = nil
			return
		}
		if e.CI != "" {
			s.Review = nil
			switch strings.ToUpper(e.CI) {
			case "SUCCESS", "PASS", "PASSED", "FAILURE", "FAILED", "ERROR", "ABORTED", "CANCELLED", "CANCELED", "UNSTABLE":
				s.Review = &dashReview{Trigger: e.EventID, Status: "requested", Evidence: e.Evidence, Summary: e.Message}
				s.Review.Checks = s.reviewChecks(e)
			}
		}
	case "phase.changed":
		if r := s.Review; r != nil && e.CausationID == r.Trigger && r.Status == "requested" && e.Phase == "review.started" {
			r.Status = "running"
			r.Summary = e.Message
		}
	case "report.available":
		if r := s.Review; r != nil && e.CausationID == r.Trigger && r.Status == "running" && strings.TrimSpace(e.Message) != "" {
			switch e.Verdict {
			case "GO", "NO GO", "PASS WITH RESERVATIONS":
				r.ReportID = e.EventID
				r.Status, r.Evidence, r.Summary, r.Verdict = "reported", e.Evidence, e.Message, e.Verdict
			}
		}
	case "decision.recorded":
		// Older coordinators asked for a decision without marking review.started.
		if r := s.Review; r != nil && r.Status != "running" && s.answersReview(e, r) {
			s.Review = nil
		}
	case "session.completed":
		s.Review = nil
	}
}

// This is triage of the recorded facts, never a substitute for checking the artifacts.
func (s *dashStory) reviewChecks(e dashEvent) []string {
	checks := []string{}
	switch strings.ToUpper(s.CI) {
	case "SUCCESS", "PASS", "PASSED":
	default:
		checks = append(checks, "ci-not-successful")
	}
	if !commitID.MatchString(s.Revision) {
		checks = append(checks, "verify-full-revision")
	}
	if strings.TrimSpace(s.TargetBranch) == "" {
		checks = append(checks, "verify-target")
	}
	if strings.TrimSpace(e.Evidence) == "" {
		checks = append(checks, "locate-ci-evidence")
	}
	return checks
}

// A reply to a question that predates the CI trigger cannot resolve the review.
func (s *dashStory) answersReview(reply dashEvent, r *dashReview) bool {
	for i := len(s.History) - 1; i >= 0; i-- {
		prev := s.History[i]
		if prev.EventID == r.Trigger {
			return false
		}
		if prev.EventID == reply.CausationID {
			return prev.CausationID == r.ReportID || prev.CausationID == r.Trigger || (prev.CausationID == "" && r.Status == "requested")
		}
	}
	return false
}

// A delayed ordinary decision must still refer to the current CI report.
// Legacy reports unrelated to CI remain valid for their own workflows.
func (s *dashStory) checkReportLink(id string) error {
	if s.Review != nil && s.Review.ReportID == id {
		return nil
	}
	trigger := ""
	for i := len(s.History) - 1; i >= 0; i-- {
		prev := s.History[i]
		if prev.EventID == id && prev.Type == "report.available" {
			trigger = prev.CausationID
		}
		if trigger != "" && prev.EventID == trigger && prev.Type == "delivery.updated" && prev.CI != "" {
			return errors.New("review report is no longer current")
		}
	}
	return nil
}
