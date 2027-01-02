package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Resolve only. Looking up the status must not initialize a dashboard.
func dashDir(root *os.Root) (string, error) {
	base, err := filepath.Abs(root.Name())
	if err != nil {
		return "", err
	}
	parent := filepath.Join(base, ".iaflow")
	if info, err := root.Lstat(".git"); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("unsafe .git link")
		}
		cmd := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir")
		cmd.Dir = base
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("resolve shared Git directory: %w", err)
		}
		common := strings.TrimRight(string(out), "\r\n")
		if !filepath.IsAbs(common) {
			return "", errors.New("expected absolute Git directory")
		}
		parent = filepath.Join(common, "iaflow")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	dir := filepath.Join(parent, "dashboard")
	for _, p := range []string{parent, dir} {
		if info, err := os.Lstat(p); err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return "", errors.New("unsafe dashboard directory")
			}
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return dir, nil
}

func dashLocked(dir string, fn func() error) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "dashboard.lock")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("unsafe dashboard lock")
	}
	f, err := dashLockFile(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return fn()
}

// Use a sibling temporary file so a reader always sees a complete generation.
func dashWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".dashboard-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Run IDs are opaque and may contain separators or case distinctions.
func dashLogName(run string) string { return fmt.Sprintf("run-%x.jsonl", sha256.Sum256([]byte(run))) }

// A newline commits a record. Retain the uncommitted suffix for diagnosis.
func dashRead(dir string) ([]dashEvent, []string, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var events []dashEvent
	var warnings []string
	for _, file := range files {
		name := file.Name()
		if !strings.HasPrefix(name, "run-") {
			continue
		}
		if strings.HasSuffix(name, ".partial") {
			warnings = append(warnings, "Saved interrupted record: "+name)
			continue
		}
		if !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		if !file.Type().IsRegular() {
			return nil, nil, fmt.Errorf("unsafe dashboard log %s", name)
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, nil, err
		}
		seen := map[string]bool{}
		for len(data) > 0 {
			line, rest, ok := bytes.Cut(data, []byte{'\n'})
			if !ok {
				warnings = append(warnings, "Incomplete record in "+name)
				break
			}
			var e dashEvent
			if json.Unmarshal(line, &e) != nil || name != dashLogName(e.RunID) || seen[e.EventID] || e.Sequence != len(seen)+1 {
				return nil, nil, fmt.Errorf("invalid dashboard record %d in %s", len(seen)+1, name)
			}
			seen[e.EventID] = true
			events = append(events, e)
			data = rest
		}
	}
	return events, warnings, nil
}

// The caller holds dashLocked through validation, commit and snapshot refresh.
func dashAppend(dir string, e dashEvent, validate func([]dashEvent) error) error {
	return dashAppendPair(dir, e, nil, validate)
}

// Persist both records in the same log replacement so a crash cannot strand a report.
func dashAppendPair(dir string, e dashEvent, follow *dashEvent, validate func([]dashEvent) error) error {
	events, _, err := dashRead(dir)
	if err != nil {
		return err
	}
	seq := 1

	for i, old := range events {
		if old.RunID != e.RunID {
			continue
		}
		if old.EventID == e.EventID {
			if e.Sequence == 0 {
				e.Sequence = old.Sequence
			}
			if e.Timestamp.IsZero() {
				e.Timestamp = old.Timestamp
			}
			if sameDashboardEvent(e, old) {
				// Check the other half of an atomic retry too.
				if follow != nil && follow.Type == "cycle.started" {
					next := *follow
					next.Sequence, next.Timestamp = old.Sequence+1, old.Timestamp
					if i+1 >= len(events) || !sameDashboardEvent(events[i+1], next) {
						return errors.New("conflicting dashboard event pair")
					}
				}
				return nil
			}
			return errors.New("conflicting dashboard event ID")
		}

		seq++
	}
	if e.Sequence != 0 && e.Sequence != seq {
		return fmt.Errorf("expected dashboard sequence %d", seq)
	}
	e.Sequence = seq
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	events = append(events, e)
	if follow != nil {
		follow.Sequence, follow.Timestamp = seq+1, e.Timestamp
		events = append(events, *follow)
	}
	if err = validate(events); err != nil {
		return err
	}
	path := filepath.Join(dir, dashLogName(e.RunID))
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if follow != nil {
		next, err := json.Marshal(follow)
		if err != nil {
			return err
		}
		line = append(append(line, '\n'), next...)
	}
	previous, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	end := bytes.LastIndexByte(previous, '\n') + 1
	if tail := previous[end:]; len(tail) > 0 {
		if err = dashWrite(fmt.Sprintf("%s.%x.partial", path, sha256.Sum256(tail)), tail); err != nil {
			return err
		}
	}
	return dashWrite(path, append(append(previous[:end], line...), '\n'))
}

func sameDashboardEvent(a, b dashEvent) bool {
	left, err := json.Marshal(a)
	right, other := json.Marshal(b)
	return err == nil && other == nil && bytes.Equal(left, right)
}
