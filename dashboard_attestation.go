package main

import (
	"errors"
	"strings"
)

const (
	coveragePhase    = "review.coverage"
	attestationPhase = "review.attestation"
	finalizePhase    = "review.finalize"
)

func humanPhase(phase string) bool {
	return phase == coveragePhase || phase == attestationPhase || phase == finalizePhase
}

// A receipt is verified outside the dashboard. The answer only routes work.
func (d dashboard) handoff(e dashEvent) *dashEvent {
	if e.Type != "report.available" || !humanPhase(e.Phase) {
		return nil
	}
	id := e.EventID + "/human"
	q := dashEvent{Version: e.Version, EventID: id, DecisionID: id, RunID: e.RunID, Story: e.Story,
		Cycle: e.Cycle, Revision: e.Revision, Base: e.Base, Phase: e.Phase, Type: "decision.requested",
		DecisionGroup: e.DecisionGroup, CausationID: e.EventID, Evidence: e.Evidence, Message: e.Message,
		Question: "How should we complete the independent attestation?",
		Options:  []string{"Verify a receipt supplied separately", "Identify an authorized independent reviewer", "Request corrections", "Defer"}}
	french := strings.HasPrefix(strings.ToLower(d.language), "fr")
	if e.Phase == coveragePhase {
		q.Question = "Do you accept the test coverage assessment and scope?"
		q.Options = []string{"Accept the assessment only", "Redirect the review", "Defer"}
		if french {
			q.Question = "Valides-tu l’analyse de couverture des tests et le périmètre retenu ?"
			q.Options = []string{"Valider uniquement cette analyse", "Réorienter la revue", "Différer"}
		}
		return &q
	}
	if e.Phase == finalizePhase {
		q.Question = "Close the independent review for this verified report?"
		q.Options = []string{"Close the review only", "Request corrections", "Defer"}
		if french {
			q.Question = "Clore la revue indépendante sur la base de ce rapport vérifié ?"
			q.Options = []string{"Clore uniquement la revue", "Demander des corrections", "Différer"}
		}
	} else if french {
		q.Question = "Comment finaliser l’attestation indépendante ?"
		q.Options = []string{"Vérifier un reçu transmis séparément", "Désigner un responsable indépendant habilité", "Demander des corrections", "Différer"}
	}
	return &q
}

// Accept a resumed review even if an earlier planning decision cleared Review.
// Match the latest CI attempt within this cycle, without consulting the network.
func (s *dashStory) attestationReport(e dashEvent) error {
	validVerdict := e.Verdict == "NO GO"
	if e.Phase == coveragePhase {
		validVerdict = validVerdict || e.Verdict == "PASS WITH RESERVATIONS" || e.Verdict == "GO"
		if s.CIFreshness != "current" || s.TargetSHA != e.Base {
			return errors.New("coverage review requires a current CI attempt and matching target")
		}
	}
	if e.Phase == finalizePhase {
		validVerdict = e.Verdict == "GO" || e.Verdict == "PASS WITH RESERVATIONS"
	}
	if s.Session != "running" || !validVerdict || strings.TrimSpace(e.Message) == "" ||
		!commitID.MatchString(s.Revision) || !commitID.MatchString(e.Base) ||
		s.PullRequest == "" || s.TargetBranch == "" || s.MergeCommit != "" ||
		(s.Integration != "unknown" && s.Integration != "pending") {
		return errors.New("expected a consistent review verdict for an active PR with full source and target revisions")
	}
	switch strings.ToUpper(s.CI) {
	case "SUCCESS", "PASS", "PASSED":
	default:
		if e.Phase != coveragePhase || !terminalCI(s.CI) || e.Verdict != "NO GO" {
			return errors.New("attestation requires successful CI")
		}
	}
	for i := len(s.History) - 1; i >= 0; i-- {
		prev := s.History[i]
		if prev.Type == "cycle.started" || prev.Type == "revision.changed" {
			break
		}
		if prev.Type != "delivery.updated" {
			continue
		}
		if prev.Base != "" && prev.Base != e.Base {
			break
		}
		if prev.CI == "" {
			continue
		}
		if prev.EventID != e.CausationID {
			break
		}
		s.Review = &dashReview{Trigger: prev.EventID, Status: "reported", ReportID: e.EventID, Summary: e.Message, Evidence: e.Evidence, Verdict: e.Verdict}
		return nil
	}
	return errors.New("attestation report does not match the latest CI attempt and target")
}
