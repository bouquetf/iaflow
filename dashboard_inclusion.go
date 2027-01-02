package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A local comparison of a component folded into a larger commit.
// It describes historical work only. It never writes a delivery event.
type dashComponent struct {
	Cycle           string            `json:"cycle"`
	Source          string            `json:"source"`
	Commit          string            `json:"commit"`
	Evidence        string            `json:"evidence"`
	ReviewedChanges map[string]string `json:"reviewedChanges,omitempty"`
}

type dashInclusion struct {
	Ref, Tip, Commit, Kind string
	Evidence               string `json:",omitempty"`
}

var dashboardRevision = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// Check recorded candidates against a bounded slice of the last fetched
// default branch. Never treat HEAD, a tag or the cycle base as delivery.
func (s *dashSnapshot) checkInclusions(dir, branch string) {
	if branch == "" || filepath.Base(filepath.Dir(dir)) != "iaflow" || len(s.Stories) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-lazy-fetch", "--no-replace-objects"}, args...)...)
		cmd.Dir = filepath.Dir(filepath.Dir(dir))
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	git := func(args ...string) string {
		out, err := run(args...)
		if err != nil {
			return ""
		}
		return out
	}
	ref := "refs/remotes/origin/" + branch
	if git("check-ref-format", "--normalize", ref) != ref {
		return
	}
	history := git("log", "--no-show-signature", "--max-count=5000", "--format=%H %T", ref, "--")
	trees := map[string]string{}
	tip := ""
	for _, line := range strings.Split(history, "\n") {
		id, tree, ok := strings.Cut(line, " ")
		if !ok || !commitID.MatchString(id) || !commitID.MatchString(tree) {
			return
		}
		if tip == "" {
			tip = id
		}
		trees[id] = tree
	}
	components := map[[2]string]*dashComponent{}
	for _, p := range s.Plan {
		if p.Component != nil {
			components[[2]string{p.RunID, p.Story}] = p.Component
		}
	}
	expanded := map[string]string{}

	for i := range s.Stories {
		story := &s.Stories[i]
		rev := story.Revision
		if story.Session != "completed" || !dashboardRevision.MatchString(rev) || (story.TargetBranch != "" && story.TargetBranch != branch) {
			continue
		}
		if !commitID.MatchString(rev) {
			if _, known := expanded[rev]; !known {
				expanded[rev] = git("rev-parse", "--disambiguate="+rev)
			}
			rev = expanded[rev]
			if !commitID.MatchString(rev) {
				continue
			}
		}
		hasBase := dashboardRevision.MatchString(story.Base)
		if hasBase && strings.HasPrefix(rev, story.Base) {
			continue
		}
		// A squash can put the merge on the target without the candidate
		// being an ancestor. Bind both full IDs to the exact verified PR.
		number := strings.TrimPrefix(story.PullRequest, "#")
		if s.Delivery != nil && story.Integration == "merged" && story.TargetBranch == branch &&
			story.Revision == rev && trees[story.MergeCommit] != "" &&
			!(hasBase && strings.HasPrefix(story.MergeCommit, story.Base)) {
			matched := slices.ContainsFunc(s.Delivery.Pulls, func(pr pullSummary) bool {
				return pr.Number > 0 && strconv.Itoa(pr.Number) == number && pr.Target == branch &&
					pr.State == "merged" && pr.Integration == "verified" &&
					pr.Head == rev && pr.Merge == story.MergeCommit
			})
			if matched {
				story.Inclusion = &dashInclusion{Ref: "origin/" + branch, Tip: tip, Commit: story.MergeCommit, Kind: "verified-pr", Evidence: "PR #" + number}
				continue
			}
		}
		changed := slices.ContainsFunc(story.History, func(e dashEvent) bool {
			return e.Type == "revision.changed" && e.Cycle == story.Cycle && e.Revision == story.Revision
		})
		if !changed && (story.MergeCommit == "" || story.MergeCommit != rev) {
			continue
		}
		mark := func(kind, id, evidence string) {
			story.Inclusion = &dashInclusion{Ref: "origin/" + branch, Tip: tip, Commit: id, Kind: kind, Evidence: evidence}
		}
		switch story.Integration {
		case "unknown", "local branch", "merged", "rebased", "Linear history verified", "PR open":
		default:
			continue
		}
		if c := components[[2]string{story.RunID, story.Story}]; c != nil && c.Cycle == story.Cycle && c.Source == rev && trees[c.Commit] != "" && story.Integration == "unknown" && componentMatches(run, c) {
			mark("component", c.Commit, c.Evidence)
			continue
		}
		// An old open PR can only be superseded by a matching merged PR.
		if trees[rev] != "" && story.Integration != "PR open" {
			mark("ancestor", rev, "")
			continue
		}
		if s.Delivery == nil {
			continue
		}
		for _, pr := range s.Delivery.Pulls {
			if pr.State != "merged" || pr.Target != branch || number != strconv.Itoa(pr.Number) || trees[pr.Head] == "" {
				continue
			}
			if pr.Head == rev && pr.Branch == story.Branch {
				mark("ancestor", rev, "")
			} else if pr.Merge == rev && story.MergeCommit == rev && story.Integration == "merged" && git("show", "-s", "--no-show-signature", "--format=%T", rev, "--") == trees[pr.Head] {
				mark("same-tree", pr.Head, "")
			}
		}
	}
}

// Only support sibling commits adding files. Any later edits to those
// files must agree with the recorded comparison, including the paths.
func componentMatches(git func(...string) (string, error), c *dashComponent) bool {
	out, err := git("log", "--no-walk", "--format=%P", c.Source, c.Commit, "--")
	parents := strings.Fields(out)
	if err != nil || len(parents) != 2 || parents[0] != parents[1] || !commitID.MatchString(parents[0]) {
		return false
	}
	raw, err := git("diff", "--no-renames", "--name-status", "-z", parents[0], c.Source, "--")
	paths := strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
	args := []string{"--literal-pathspecs", "diff", "--no-renames", "--no-ext-diff", "--no-textconv", "--numstat", "-z", c.Source, c.Commit, "--"}
	if err != nil || len(paths)%2 != 0 || c.Source == c.Commit {
		return false
	}
	for i := 0; i < len(paths); i += 2 {
		if paths[i] != "A" {
			return false
		}
		args = append(args, paths[i+1])
	}
	removed, err := git("diff", "--no-renames", "--diff-filter=D", "--name-only", c.Source, c.Commit, "--")
	if err != nil || removed != "" {
		return false
	}
	result, err := git(args...)
	if err != nil {
		return false
	}
	if result == "" {
		return len(c.ReviewedChanges) == 0
	}
	records := strings.Split(strings.TrimSuffix(result, "\x00"), "\x00")
	if len(records) != len(c.ReviewedChanges) {
		return false
	}
	for _, line := range records {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 || fields[0] == "-" || c.ReviewedChanges[fields[2]] != fields[0]+"/"+fields[1] {
			return false
		}
	}
	return true
}
