package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Shared by all linked worktrees. Never put personal paths or file names
// into the published snapshot. A partial scan cannot establish a clean tree.
type dashWorkspace struct {
	Checked     bool
	Target      string
	Uncommitted int
	Pending     []string
}

func inspectWorkspace(common, branch string, pulls ...pullSummary) *dashWorkspace {
	w := &dashWorkspace{}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	git := func(dir string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "--no-lazy-fetch", "--no-replace-objects", "-c", "core.fsmonitor=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.Output()
		return string(out), err
	}
	if branch == "" {
		ref, _ := git(common, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
		branch = strings.TrimPrefix(strings.TrimSpace(ref), "origin/")
	}
	// Inspect worktrees even when the default branch cannot be resolved.
	worktrees, err := git(common, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return w
	}
	tips := map[string]string{}
	count := 0
	for _, entry := range strings.Split(worktrees, "\x00\x00") {
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, "\x00")
		path := strings.TrimPrefix(parts[0], "worktree ")
		if !filepath.IsAbs(path) {
			return w
		}
		if len(parts) > 1 && parts[1] == "bare" {
			continue
		}
		status, err := git(path, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all", "--ignore-submodules=none")
		if err != nil {
			return w
		}
		count++
		w.Uncommitted += strings.Count(status, "\x00")
		if len(parts) < 3 || !strings.HasPrefix(parts[1], "HEAD ") {
			return w
		}
		if parts[2] == "detached" {
			sha := strings.TrimPrefix(parts[1], "HEAD ")
			if !commitID.MatchString(sha) {
				return w
			}
			tips["detached@"+sha[:8]] = sha
		}
	}
	if count == 0 || branch == "" {
		return w
	}
	ref := "refs/remotes/origin/" + branch
	normalized, err := git(common, "check-ref-format", "--normalize", ref)
	if err != nil || strings.TrimSpace(normalized) != ref {
		return w
	}
	target, err := git(common, "rev-parse", "--verify", ref+"^{commit}")
	target = strings.TrimSpace(target)
	if err != nil || !commitID.MatchString(target) {
		return w
	}
	w.Target = "origin/" + branch + " @ " + target[:8]
	branches, err := git(common, "for-each-ref", "--no-merged="+target, "--format=%(objectname) %(refname:strip=2)", "refs/heads/")
	if err != nil {
		return w
	}
	for _, line := range strings.FieldsFunc(branches, func(r rune) bool { return r == '\n' || r == '\r' }) {
		sha, name, ok := strings.Cut(line, " ")
		if !ok || !commitID.MatchString(sha) {
			return w
		}
		tips[name] = sha
	}
	// Do not flag patches already integrated through a linear rebase.
	for name, sha := range tips {
		raw, err := git(common, "rev-list", "--cherry-pick", "--right-only", "--count", target+"..."+sha)
		n, parseErr := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || parseErr != nil {
			return w
		}
		if n == 0 {
			// An explicitly merged PR remains integrated even when later
			// commits edit its files. Recheck ancestry against this exact tip.
			merged := slices.ContainsFunc(pulls, func(pr pullSummary) bool {
				if pr.Head != sha || pr.Target != branch || pr.State != "merged" || pr.Integration != "verified" || !commitID.MatchString(pr.Merge) {
					return false
				}
				_, err := git(common, "merge-base", "--is-ancestor", pr.Merge, target)
				return err == nil
			})
			if merged {
				continue
			}
			// Patch equivalence alone can hide a later revert. Without a PR
			// require identical final content for every path changed by the topic.
			base, err := git(common, "merge-base", target, sha)
			base = strings.TrimSpace(base)
			if err != nil || !commitID.MatchString(base) {
				return w
			}
			if base == sha {
				continue
			}
			files := func(to string) (string, error) {
				return git(common, "diff", "--name-only", "--no-renames", "-z", sha, to, "--")
			}
			local, err := files(base)
			if err != nil {
				return w
			}
			differences, err := files(target)
			if err != nil {
				return w
			}
			changed := map[string]bool{}
			for _, path := range strings.Split(differences, "\x00") {
				changed[path] = true
			}
			if !slices.ContainsFunc(strings.Split(local, "\x00"), func(path string) bool { return path != "" && changed[path] }) {
				continue
			}
		}
		w.Pending = append(w.Pending, name)
	}
	slices.Sort(w.Pending)
	w.Checked = true
	return w
}
