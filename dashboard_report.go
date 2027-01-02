package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

func observed(value string) string {
	if value == "" {
		return "unknown"
	}
	return value
}

func (d dashboard) report(args []string, out io.Writer) error {
	filters := map[string]string{}
	for len(args) > 0 {
		key := args[0]
		if len(args) < 2 || (key != "--run" && key != "--story") || filters[key] != "" || strings.TrimSpace(args[1]) == "" || strings.HasPrefix(args[1], "--") {
			return errors.New("usage: iaflow dashboard report [--run ID] [--story ID]")
		}
		filters[key] = args[1]
		args = args[2:]
	}
	events, warnings, err := dashRead(d.dir)
	if err != nil {
		return err
	}
	stories, err := replayJournal(events, len(events))
	if err != nil {
		return err
	}
	// Resolve links before filtering. Only aggregate counts and the period
	// span the journal when a report is scoped to one story.
	summary, err := d.reconcile(stories)
	if err != nil {
		return err
	}
	var body strings.Builder
	for _, s := range stories {
		if run := filters["--run"]; run != "" && run != s.RunID {
			continue
		}
		if story := filters["--story"]; story != "" && story != s.Story {
			continue
		}
		s.writeReport(&body)
	}
	if body.Len() == 0 {
		return errors.New("no matching dashboard history")
	}
	header := "# Dashboard report\n\nRecorded observations only. This draft grants no approval.\n"
	if len(warnings) > 0 {
		header += "\nWarning: the dashboard journal contains interrupted records. Check dashboard status.\n"
	}
	header += fmt.Sprintf("\n## Reconciliation across all journal stories\n\n"+
		"    Period %s to %s\n    Stories %d / session closures %d / justified partial outcomes %d\n"+
		"    Current unresolved gaps %d / legacy balance recurrences %d\n",
		summary.From.UTC().Format(time.RFC3339Nano), summary.To.UTC().Format(time.RFC3339Nano),
		summary.Stories, summary.Closures, summary.Partial, summary.Gaps, summary.Recurrences)
	_, err = io.WriteString(out, header+body.String())
	return err
}

func (s dashStory) writeReviewStatus(w io.Writer) {
	if s.NextCycle != "" {
		fmt.Fprintf(w, "    Next cycle %q\n", s.NextCycle)
	}
	if q := s.Decision; q != nil {
		fmt.Fprintf(w, "    Pending question %q / %q\n", q.EventID, q.Question)
	}
	r := s.Review
	// An answer dismisses the live prompt but cannot replace the report.
	if last := s.lastReportedReview; r == nil && last != nil && s.LastCI != nil && last.Trigger == s.LastCI.EventID && s.CIFreshness != "stale" {
		r = last
	}
	if r != nil {
		fmt.Fprintf(w, "    Review %q / verdict %q / report %q / evidence %q / summary %q\n", r.Status, observed(r.Verdict), observed(r.ReportID), observed(r.Evidence), r.Summary)
		if r.Verdict == "NO GO" {
			fmt.Fprintln(w, "    Blocked by review. A reply is not an approval.")
		}
	}
}

func (s dashStory) writeMission(w io.Writer) {
	if s.BalanceWarning != "" {
		fmt.Fprintf(w, "    Balance warning %q\n", s.BalanceWarning)
	}
	if m := s.Mission; m != nil {
		fmt.Fprintf(w, "    Mission %q / scope %q / expected %q\n", m.Type, m.Scope, m.Expected)
	}
	r := s.Result
	if r == nil {
		return
	}
	// A later delivery or review can carry unrelated evidence.
	var evidence string
	for _, e := range s.History {
		if e.Result != nil && e.Cycle == s.Cycle && e.Revision == s.Revision {
			evidence = e.Evidence
		}
	}
	fmt.Fprintf(w, "    Mission result %q / after %q / evidence %q\n", r.Status, r.After, observed(evidence))
	if r.Remaining != "" || r.Owner != "" || r.Resume != "" {
		fmt.Fprintf(w, "    Remaining %q / owner %q / resume %q\n", r.Remaining, r.Owner, r.Resume)
	}
	if d := r.Destination; d != nil {
		fmt.Fprintf(w, "    Destination %q / story %q / cycle %q / revision %q / start %q\n", d.RunID, d.Story, d.Cycle, d.Revision, d.Start)
	}
}

func (s dashStory) writeReconciliation(w io.Writer) {
	for _, id := range s.reconciliationDependencies() {
		fmt.Fprintf(w, "    Dependency %q", id)
		if link, ok := s.LinkedDependencies[id]; ok {
			fmt.Fprintf(w, " / run %q / story %q / cycle %q / revision %q", link.RunID, link.Story, link.Cycle, link.Revision)
		}
		fmt.Fprintln(w)
	}
	for _, id := range s.Corrections {
		fmt.Fprintf(w, "    Active correction %q\n", id)
	}
	for _, gap := range s.Gaps {
		fmt.Fprintf(w, "    Gap %q / class %q / owner %q / evidence %q / next %q", gap.Code, gap.Class, gap.Owner, gap.Evidence, gap.Next)
		if gap.Dependency != "" {
			fmt.Fprintf(w, " / dependency %q", gap.Dependency)
		}
		fmt.Fprintln(w)
	}
}

func (s dashStory) writeInventory(w io.Writer) {
	if s.Inventory == nil {
		return
	}
	if len(s.Dispositions) > 0 {
		fmt.Fprint(w, "    Dispositions")
		for _, status := range []string{"deferred", "transferred", "cancelled"} {
			if n := s.Dispositions[status]; n > 0 {
				fmt.Fprintf(w, " / %s %d", status, n)
			}
		}
		fmt.Fprintln(w)
	}
	for _, task := range s.Inventory.Tasks {
		fmt.Fprintf(w, "    Task %q / %q / %s", task.ID, task.Label, task.Status)
		if task.Reason != "" {
			fmt.Fprintf(w, " / reason %q", task.Reason)
		}
		if dest := task.Transfer; dest != nil {
			fmt.Fprintf(w, " / destination %q / cycle %q / task %q", dest.Story, dest.Cycle, dest.ID)
		}
		fmt.Fprintln(w)
	}
}

// Indented Markdown code blocks and quoted values keep event data inert.
func (s dashStory) writeReport(w io.Writer) {
	fmt.Fprintf(w, "\n## Story summary\n\n    Run %q / story %q / cycle %q / revision %q\n", s.RunID, s.Story, s.Cycle, s.Revision)
	balance := fmt.Sprintf("%d of %d", s.Completed, s.Planned)
	if s.Result != nil && s.Result.TaskFree {
		balance += " (task-free)"
	} else if s.BalanceWarning != "" && s.Planned == 0 {
		balance = "unknown"
	}
	fmt.Fprintf(w, "    Session %q / phase %q / tasks %s / integration %q / deployment %q\n", s.Session, s.Phase, balance, s.Integration, s.Deployment)
	s.writeReviewStatus(w)
	if wait := s.Wait; wait != nil {
		fmt.Fprintf(w, "    Waiting %q / owner %q / resume %q\n", wait.Phase, wait.Actor, wait.Message)
	}
	s.writeMission(w)
	s.writeReconciliation(w)
	s.writeInventory(w)
	for _, section := range []struct{ kind, title string }{
		{"task.updated", "Task receipts"},
		{"validation.recorded", "Validation summary"},
	} {
		fmt.Fprintf(w, "\n### %s\n\n", section.title)
		found := false
		for _, e := range s.History {
			if e.Type != section.kind {
				continue
			}
			found = true
			fmt.Fprintf(w, "    %s / event %q / cycle %q / revision %q / actor %q\n", e.Timestamp.UTC().Format(time.RFC3339Nano), e.EventID, e.Cycle, e.Revision, observed(e.Actor))
			if e.Type == "task.updated" {
				done, total := e.Completed, e.Planned
				if e.Inventory != nil {
					done, total = e.Inventory.counts()
				}
				fmt.Fprintf(w, "    Progress %d of %d", done, total)
			} else {
				fmt.Fprintf(w, "    Verdict %q", e.Verdict)
			}
			fmt.Fprintf(w, " / message %q / evidence %q\n", e.Message, observed(e.Evidence))
		}
		if !found {
			fmt.Fprintln(w, "No matching events recorded.")
		}
	}
	fmt.Fprint(w, "\n### Pull request draft\n\n")
	fmt.Fprintf(w, "    Story %q / branch %q -> %q / PR %q\n", s.Story, observed(s.Branch), observed(s.TargetBranch), observed(s.PullRequest))
	fmt.Fprintf(w, "    Candidate %q / local %q / published %q / target %q\n", s.Revision, observed(s.LocalSHA), observed(s.RemoteSHA), observed(s.TargetSHA))
	for _, e := range s.History {
		if e.Cycle == s.Cycle && e.Revision == s.Revision && e.Type == "task.updated" && e.Message != "" {
			fmt.Fprintf(w, "    Task update %q / %q\n", e.EventID, e.Message)
		}
	}
	if s.VerdictCycle == s.Cycle && s.VerdictRevision == s.Revision {
		fmt.Fprintf(w, "    Recorded validation %q / evidence %q\n", s.Verdict, observed(s.VerdictEvidence))
	} else {
		fmt.Fprintln(w, "    No validation recorded for this cycle and candidate.")
	}
	s.writeReviewStatus(w)
	fmt.Fprintf(w, "    Active CI %q\n", s.CI)
	if ci := s.LastCI; ci != nil {
		fmt.Fprintf(w, "    Last CI %q / %q / event %q / tested %q / base %q / evidence %q\n", s.CIFreshness, ci.CI, ci.EventID, ci.Revision, observed(ci.Base), observed(ci.Evidence))
	}
	if s.CIAction != "" {
		fmt.Fprintf(w, "    CI action %q\n", s.CIAction)
	}
}
