package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var preflightOID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func preflightGit(root *os.Root, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"--no-lazy-fetch", "--no-replace-objects", "--literal-pathspecs"}, args...)...)
	cmd.Dir = root.Name()
	data, err := cmd.Output()
	return strings.TrimSuffix(string(data), "\n"), err
}

func (r *preflightReport) dependencies(root *os.Root, commits, proofs []string) error {
	if len(commits)+len(proofs) == 0 {
		if r.Base != "" {
			return errors.New("--base requires --commit or --proof")
		}
		return nil
	}
	if r.Base == "" {
		r.Base = "refs/remotes/origin/master"
	}
	branch, ok := strings.CutPrefix(r.Base, "refs/remotes/origin/")
	if !ok || !validBranch(branch) {
		return errors.New("expected refs/remotes/origin/BRANCH")
	}
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_GRAFT_FILE"} {
		if _, set := os.LookupEnv(key); set {
			return fmt.Errorf("unset %s before checking worktree dependencies", key)
		}
	}
	if prefix, err := preflightGit(root, "rev-parse", "--show-prefix"); err != nil || prefix != "" {
		return errors.New("run at a Git worktree root")
	}
	// Pin all evidence to the same locally available commit. The coordinator refreshes the ref.
	sha, err := preflightGit(root, "show-ref", "--verify", "--hash", r.Base)
	if err != nil || !preflightOID.MatchString(sha) {
		return fmt.Errorf("cannot resolve %s, refresh the base", r.Base)
	}
	if kind, err := preflightGit(root, "cat-file", "-t", sha); err != nil || kind != "commit" {
		return errors.New("base commit unavailable")
	}
	r.BaseSHA = sha
	for _, commit := range commits {
		if len(commit) != len(sha) || !preflightOID.MatchString(commit) {
			return errors.New("expected a full lowercase commit SHA")
		}
		if kind, err := preflightGit(root, "cat-file", "-t", commit); err != nil || kind != "commit" {
			return fmt.Errorf("missing commit %s", commit)
		}
		if _, err := preflightGit(root, "merge-base", "--is-ancestor", commit, sha); err != nil {
			return fmt.Errorf("cannot verify %s on %s", commit, r.Base)
		}
	}
	for _, name := range proofs {
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:\x00\t\r\n") {
			return fmt.Errorf("invalid proof path %q", name)
		}
		entry, err := preflightGit(root, "ls-tree", "-z", sha, "--", name)
		header, path, _ := strings.Cut(entry, "\t")
		if err != nil || path != name+"\x00" || !(strings.HasPrefix(header, "100644 blob ") || strings.HasPrefix(header, "100755 blob ")) {
			return fmt.Errorf("cannot verify regular file %q on %s", name, r.Base)
		}
	}
	return nil
}
