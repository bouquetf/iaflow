package main

import (
	"bytes"
	"io"

	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func merge(old, local, incoming string) (*string, error) {
	dir, err := os.MkdirTemp("", "iaflow-merge-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for name, value := range map[string]string{"old": old, "local": local, "incoming": incoming} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			return nil, err
		}
	}
	cmd := exec.Command("git", "merge-file", "-p", "local", "old", "incoming")
	cmd.Dir = dir
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot merge local and incoming edits with Git: %w", err)
	}
	value := string(data)
	return &value, nil
}

// Only stage selected workflow text in temporary directories. Never read the
// consumer repository's index, history or unrelated working tree files.
func patch(out io.Writer, root *os.Root, base snapshot, list []string) error {
	dir, err := os.MkdirTemp("", "iaflow-diff-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for _, side := range []string{"before", "after"} {
		if err = os.Mkdir(filepath.Join(dir, side), 0700); err != nil {
			return err
		}
	}
	for _, raw := range list {
		name, err := selected(raw)
		if err != nil {
			return err
		}
		local, err := read(root, name)
		if err != nil {
			return err
		}
		old := entry(base.Files, name)
		if old == nil && name == "AGENTS.md" {
			return fmt.Errorf("unmanaged AGENTS.md")
		}
		if old == nil && local == nil {
			return fmt.Errorf("unknown file %s", name)
		}
		if equal(old, local) {
			continue
		}
		for side, value := range map[string]*string{"before": old, "after": local} {
			if value == nil {
				continue
			}
			target := filepath.Join(dir, side, "catalog", name)
			if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return err
			}
			if err = os.WriteFile(target, []byte(*value), 0600); err != nil {
				return err
			}
		}
	}
	cmd := exec.Command("git", "-c", "core.autocrlf=false", "diff", "--no-index", "--no-prefix", "--no-color", "--no-ext-diff", "--no-textconv", "--", "before", "after")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1) {
		return fmt.Errorf("git diff: %w %s", err, stderr.String())
	}
	_, err = out.Write(data)
	return err
}
