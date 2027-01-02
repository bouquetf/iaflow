package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Optional display data never starts a session or changes journal decisions.
type dashPlanEntry struct {
	Tracking  *dashTracking  `json:"tracking,omitempty"`
	Component *dashComponent `json:"component,omitempty"`
	RunID     string         `json:"runId"`
	Story     string         `json:"story"`
	DependsOn []string       `json:"dependsOn,omitempty"`
	Cancelled bool           `json:"cancelled,omitempty"`
	dashDetails
}

// Tracking labels are scoped to one journal checkpoint and never change replay.
type dashTracking struct {
	After string `json:"after"`
	Local bool   `json:"local,omitempty"`
	RunID string `json:"runId,omitempty"`
	Story string `json:"story,omitempty"`
	Start string `json:"start,omitempty"`
}

type dashDetails struct {
	Outcome string     `json:"outcome,omitempty"`
	Ticket  string     `json:"ticket,omitempty"`
	Tasks   []dashTask `json:"tasks,omitempty"`
	Commits []string   `json:"commits,omitempty"`
}

type dashTask struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Status    string   `json:"status"`
	DependsOn []string `json:"dependsOn,omitempty"`
}

func (d dashDetails) checkDetails() error {
	for _, sha := range d.Commits {
		if !commitID.MatchString(sha) {
			return errors.New("expected full commit SHA")
		}
	}
	seen := map[string]bool{}
	for _, task := range d.Tasks {
		if strings.TrimSpace(task.ID) == "" || seen[task.ID] || strings.TrimSpace(task.Label) == "" {
			return errors.New("missing or duplicate task ID or missing label")
		}
		seen[task.ID] = true
		switch task.Status {
		case "done", "running", "blocked", "decision", "pending":
		default:
			return errors.New("invalid task status")
		}
	}
	for _, task := range d.Tasks {
		for _, dep := range task.DependsOn {
			if !seen[dep] || dep == task.ID {
				return errors.New("invalid task dependency")
			}
		}
	}
	return nil
}

func readDashPlan(path string) ([]dashPlanEntry, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	invalid := errors.New("invalid dashboard plan")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, invalid
	}
	raw, err := os.ReadFile(path)
	var entries []dashPlanEntry
	if err != nil || json.Unmarshal(raw, &entries) != nil || entries == nil {
		return nil, invalid
	}
	seen := map[[2]string]bool{}
	for _, entry := range entries {
		key := [2]string{entry.RunID, entry.Story}
		if strings.TrimSpace(entry.RunID) == "" || strings.TrimSpace(entry.Story) == "" || seen[key] || entry.checkDetails() != nil {
			return nil, invalid
		}
		if c := entry.Component; c != nil && (c.Cycle == "" || !commitID.MatchString(c.Source) || !commitID.MatchString(c.Commit) || strings.TrimSpace(c.Evidence) == "") {
			return nil, invalid
		}
		if tr := entry.Tracking; tr != nil {
			if strings.TrimSpace(tr.After) == "" {
				return nil, invalid
			}
			if tr.Local {
				if tr.RunID != "" || tr.Story != "" || tr.Start != "" {
					return nil, invalid
				}
			} else if strings.TrimSpace(tr.RunID) == "" || strings.TrimSpace(tr.Story) == "" || strings.TrimSpace(tr.Start) == "" || key == [2]string{tr.RunID, tr.Story} {
				return nil, invalid
			}
		}
		seen[key] = true
	}
	return entries, nil
}

func (s *dashSnapshot) loadStoryDetails(dir string) {
	plan, err := readDashPlan(filepath.Join(dir, "plan.json"))
	if err != nil {
		s.UnavailableSources = append(s.UnavailableSources, "plan.json")
		s.Warnings = append(s.Warnings, "Cannot read dashboard plan.json. Showing recorded stories only.")
	}
	s.Plan = plan
	// Resolve only explicit IDs in this repository. A missing object must
	// never trigger a network fetch or prevent dashboard refresh.
	ids := map[string]bool{}
	for _, entry := range plan {
		for _, id := range entry.Commits {
			ids[id] = true
		}
	}
	for _, story := range s.Stories {
		for _, e := range story.History {
			ids[e.Revision] = true
			ids[e.LocalSHA] = true
			for _, id := range e.Commits {
				ids[id] = true
			}
		}
	}
	var input strings.Builder
	for id := range ids {
		if commitID.MatchString(id) {
			input.WriteString(id + "\n")
		}
	}
	if input.Len() == 0 || filepath.Base(filepath.Dir(dir)) != "iaflow" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "--no-lazy-fetch", "--no-replace-objects", "log", "--no-show-signature", "--no-walk", "--ignore-missing", "--format=%H %B%x00", "--stdin")
	cmd.Dir = filepath.Dir(filepath.Dir(dir))
	cmd.Stdin = strings.NewReader(input.String())
	out, err := cmd.Output()
	if err != nil {
		return
	}
	s.Subjects = map[string]string{}
	for _, record := range strings.Split(string(out), "\x00") {
		line, _, _ := strings.Cut(strings.TrimLeft(record, "\r\n"), "\n")
		if id, subject, ok := strings.Cut(line, " "); ok && ids[id] {
			s.Subjects[id] = subject
		}
	}
}
