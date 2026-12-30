package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Requests describe a human mandate. They never authorize an operation.
type mandateInput struct {
	Outcome             string   `json:"outcome"`
	Scope               []string `json:"scope"`
	Changed             []string `json:"changed"`
	Risk                string   `json:"risk"`
	Impacts             []string `json:"impacts"`
	Mandatory           []string `json:"mandatory"`
	Budget              int      `json:"budgetMinutes"`
	Elapsed             int      `json:"elapsedMinutes"`
	Corrections         int      `json:"corrections"`
	Next                string   `json:"next"`
	Publication         []string `json:"publication"`
	Blockers            []string `json:"blockers"`
	AttestationRequired bool     `json:"attestationRequired"`
	Service             string   `json:"service"`
}
type mandatePlan struct {
	Outcome string   `json:"outcome"`
	Risk    string   `json:"risk"`
	Checks  []string `json:"checks"`
	Next    string   `json:"next"`
	State   string   `json:"state"`
	Reasons []string `json:"reasons"`
}

var riskLevels = []string{"documentation", "fix", "feature", "structural", "critical"}

func scopePath(s string) bool {
	return filepath.IsLocal(s) && fs.ValidPath(s) && s != "." && !strings.ContainsAny(s, "\\:\x00\n\r") && strings.TrimSpace(s) == s
}

func pathRisk(name string) int {
	lower := "/" + strings.ToLower(name)
	for _, key := range []string{"/ci/", "/.github/workflows/", "/jenkins", "security", "credential", "secret", "password", "auth", "permission", "encrypt", "backup", "concurren", "/db/", "migration", "database", ".sql"} {
		if strings.Contains(lower, key) {
			return 4
		}
	}
	if strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".rst") || strings.HasSuffix(lower, ".txt") {
		if !strings.Contains(lower, "/.agents/") && !strings.HasSuffix(lower, "/agents.md") {
			return 0
		}
	}
	for _, key := range []string{"build.gradle", "pom.xml", "go.mod", "go.sum", "package.json", "lock", "/docker", "/compose", "/.agents/", "/agents.md", "/.codex/", "/.iaflow/", "openapi", "schema"} {
		if strings.Contains(lower, key) {
			return 3
		}
	}
	return 1
}

func evaluateMandate(in mandateInput) (mandatePlan, error) {
	plan := mandatePlan{Outcome: in.Outcome, Next: in.Next, State: "continue", Reasons: []string{}}
	declared := slices.Index(riskLevels, in.Risk)
	if declared < 0 || strings.TrimSpace(in.Outcome) == "" || len(in.Scope) == 0 || in.Budget <= 0 || in.Elapsed < 0 || in.Corrections < 0 || in.Changed == nil {
		return plan, errors.New("missing mandate, invalid risk, inventory or budget")
	}
	for _, p := range in.Scope {
		if !scopePath(p) {
			return plan, errors.New("invalid scope path")
		}
	}
	stop := func(reason string) { plan.Reasons = append(plan.Reasons, reason); plan.State = "pause" }
	level := declared
	for _, impact := range in.Impacts {
		switch impact {
		case "security", "data", "concurrency", "ci":
			level = 4
		case "architecture", "contract":
			level = max(level, 3)
		case "ui", "behavior":
			level = max(level, 2)
		default:
			return plan, fmt.Errorf("unknown impact %q", impact)
		}
	}
	for _, p := range in.Changed {
		if !scopePath(p) {
			return plan, errors.New("invalid changed path")
		}
		if !slices.ContainsFunc(in.Scope, func(prefix string) bool { return prefix == p || strings.HasPrefix(p, prefix+"/") }) {
			stop("outside-scope: " + p)
		}
		level = max(level, pathRisk(p))
	}
	if in.AttestationRequired {
		level = 4
		if in.Service != "READY" {
			stop("independent-service-unavailable")
		}
	}
	if level > declared {
		stop("risk-increased")
	}
	plan.Risk = riskLevels[level]
	checks := []string{"independent-review", "project-gates"}
	if level == 0 {
		checks = append(checks, "links", "consistency")
	} else {
		checks = append(checks, "regression", "focused-tests")
		checks = append(checks, "reproduce")
	}
	if level >= 2 {
		checks = append(checks, "integration", "affected-journeys")
	}
	if level >= 3 {
		checks = append(checks, "full-suite", "contracts")
	}
	if level >= 4 {
		checks = append(checks, "isolated-real-environment", "independent-evidence")
	}
	for _, check := range in.Mandatory {
		if strings.TrimSpace(check) == "" {
			return plan, errors.New("empty mandatory check")
		}
		checks = append(checks, check)
	}
	slices.Sort(checks)
	plan.Checks = slices.Compact(checks)
	if in.Elapsed >= in.Budget {
		stop("budget-exhausted")
	}
	if in.Corrections > 1 || (in.Corrections == 1 && in.Next == "correct") {
		stop("correction-limit")
	}
	for _, blocker := range in.Blockers {
		stop("blocker: " + blocker)
	}
	for _, a := range in.Publication {
		if a != "push" && a != "open-pr" {
			return plan, errors.New("invalid publication scope")
		}
	}
	switch in.Next {
	case "plan", "implement", "test", "correct", "review", "document", "observe-ci":
	case "push", "open-pr":
		if !slices.Contains(in.Publication, in.Next) {
			stop("publication-outside-mandate")
		}
	case "finalize", "merge", "deploy", "delete-branch", "release", "external-access":
		stop("separate-human-decision")
	default:
		return plan, errors.New("unknown next action")
	}
	return plan, nil
}

// Include staged, unstaged, deleted, renamed and untracked paths.
// No rename detection: both sides of a move must be in scope.
func mandateDiff(base string) ([]string, error) {
	if !regexp.MustCompile("^(?:[a-f0-9]{40}|[a-f0-9]{64})$").MatchString(base) {
		return nil, errors.New("expected a full base commit SHA")
	}
	prefix, err := exec.Command("git", "rev-parse", "--show-prefix").Output()
	if err != nil || strings.TrimSpace(string(prefix)) != "" {
		return nil, errors.New("run from a Git root")
	}
	var paths []string
	for _, args := range [][]string{
		{"diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", base + "^{commit}", "HEAD", "--"},
		{"diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", "--cached", "HEAD", "--"},
		{"diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", "--"},
		{"ls-files", "--others", "--exclude-standard", "-z", "--"},
	} {
		data, err := exec.Command("git", args...).Output()
		if err != nil {
			return nil, errors.New("unable to inventory changes")
		}
		if len(data) > 0 {
			paths = append(paths, strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")...)
		}
	}
	return paths, nil
}

func mandateCommand(args []string, r io.Reader, w io.Writer) error {
	if len(args) != 0 && (len(args) != 2 || args[0] != "--base") {
		return errors.New("usage: iaflow mandate [--base SHA] < request.json")
	}
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var in mandateInput
	if err := dec.Decode(&in); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("expected a single request")
	}
	if len(args) == 0 && (in.Next == "push" || in.Next == "open-pr") {
		return errors.New("publication planning requires --base SHA")
	}
	if len(args) > 0 {
		paths, err := mandateDiff(args[1])
		if err != nil {
			return err
		}
		if in.Changed == nil {
			return errors.New("changed must be an array")
		}
		in.Changed = append(in.Changed, paths...)
		slices.Sort(in.Changed)
		in.Changed = slices.Compact(in.Changed)
	}
	plan, err := evaluateMandate(in)
	if err != nil {
		return err
	}
	if err = json.NewEncoder(w).Encode(plan); err != nil {
		return err
	}
	if plan.State != "continue" {
		return errors.New("mandate paused")
	}
	return nil
}
