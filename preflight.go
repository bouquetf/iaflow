package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
)

type preflightReport struct {
	Status    string `json:"status"`
	Installed string `json:"installed"`
	Bundled   string `json:"bundled"`
	Base      string `json:"base,omitempty"`
	BaseSHA   string `json:"baseSha,omitempty"`
	Plan      string `json:"plan,omitempty"`
	Error     string `json:"error,omitempty"`
}

func preflight(root *os.Root, args []string, next snapshot, out io.Writer) error {
	report := preflightReport{Status: "blocked", Bundled: next.Version}
	err := report.check(root, args, next)
	if err != nil {
		report.Error = err.Error()
	} else {
		report.Status = "ready"
	}
	if slices.Contains(args, "--json") {
		if e := json.NewEncoder(out).Encode(report); e != nil {
			return e
		}
	} else {
		fmt.Fprintf(out, "%s: installed %s, bundled %s\n", report.Status, report.Installed, report.Bundled)
		if report.BaseSHA != "" {
			fmt.Fprintln(out, report.Base, report.BaseSHA)
		}
		fmt.Fprint(out, report.Plan)
	}
	return err
}

func (r *preflightReport) check(root *os.Root, args []string, next snapshot) error {
	var commits, proofs []string
	apply, dry := false, false
	for len(args) > 0 {
		option := args[0]
		args = args[1:]
		switch option {
		case "--apply":
			apply = true
		case "--dry-run":
			dry = true
		case "--json":
		case "--commit", "--proof", "--base":
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "--") {
				return fmt.Errorf("missing value for %s", option)
			}
			switch option {
			case "--commit":
				commits = append(commits, args[0])
			case "--proof":
				proofs = append(proofs, args[0])
			case "--base":
				if r.Base != "" {
					return errors.New("expected only one --base")
				}
				r.Base = args[0]
			}
			args = args[1:]
		default:
			return fmt.Errorf("unknown preflight option %q", option)
		}
	}
	if apply && dry {
		return errors.New("choose --dry-run or --apply")
	}
	base, err := load(root)
	if err != nil {
		return err
	}
	r.Installed = base.Version
	if err := checkRelease(base.Version, next.Version); err != nil {
		return err
	}
	cfg, err := projectSettings(root, true)
	if err != nil {
		return err
	}
	for _, name := range names(base.Files, base.Extensions) {
		local, err := read(root, name)
		if err != nil {
			return err
		}
		if local == nil {
			return fmt.Errorf("missing %s, resolve local deletion first", name)
		}
	}
	if err := r.dependencies(root, commits, proofs); err != nil {
		return err
	}
	target, err := updateTarget(base, next)
	if err != nil {
		return err
	}
	if base.Version == next.Version {
		if !maps.Equal(base.Files, target.Files) {
			return errors.New("different catalogs at the same version, verify the release")
		}
		return nil
	}
	var plan bytes.Buffer
	err = syncFilesTo(&plan, root, base, target, !apply, cfg)
	r.Plan = plan.String()
	if err != nil {
		return err
	}
	if !apply {
		r.Status = "update-required"
		return errors.New("review the plan and repeat with --apply to update")
	}
	r.Installed = target.Version
	return nil
}

var releaseNumber = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func checkRelease(installed, bundled string) error {
	if !releaseNumber.MatchString(installed) || !releaseNumber.MatchString(bundled) {
		return errors.New("expected numeric major.minor.patch releases")
	}
	target := strings.Split(bundled, ".")
	for i, part := range strings.Split(installed, ".") {
		if part == target[i] {
			continue
		}
		if len(part) > len(target[i]) || (len(part) == len(target[i]) && part > target[i]) {
			return errors.New("workflow downgrade refused, use a newer CLI")
		}
		break
	}
	return nil
}
