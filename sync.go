package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"strings"
)

func entry(files map[string]string, name string) *string {
	v, ok := files[name]
	if !ok {
		return nil
	}
	return &v
}
func equal(a, b *string) bool { return a == b || (a != nil && b != nil && *a == *b) }

func resolve(old, local, incoming *string) (*string, error) {
	switch {
	case equal(local, old):
		return incoming, nil
	case equal(old, incoming), equal(local, incoming):
		return local, nil
	case old == nil || local == nil || incoming == nil:
		return nil, errors.New("competing addition or deletion")
	default:
		return merge(*old, *local, *incoming)
	}
}

type change struct {
	name          string
	before, after *string
}

func syncFiles(root *os.Root, base, next snapshot, dry bool) error {
	return syncFilesTo(os.Stdout, root, base, next, dry, nil)
}

func syncFilesTo(out io.Writer, root *os.Root, base, next snapshot, dry bool, cfg *projectConfig) error {
	if err := next.validate(); err != nil {
		return err
	}
	var plan []change
	var conflicts []error
	for _, name := range names(base.Files, next.Files) {
		local, err := read(root, name)
		if err != nil {
			return err
		}
		old, incoming := entry(base.Files, name), entry(next.Files, name)
		result, err := resolve(old, local, incoming)
		if err != nil {
			conflicts = append(conflicts, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if equal(result, local) {
			if !equal(local, incoming) {
				fmt.Fprintln(out, "preserve", name)
			}
			continue
		}
		action := "update"
		if result == nil {
			action = "remove"
		} else if local == nil {
			action = "create"
		} else if !equal(local, old) {
			action = "merge"
		}
		fmt.Fprintln(out, action, name)
		plan = append(plan, change{name, local, result})
	}
	if len(conflicts) > 0 {
		return fmt.Errorf("nothing applied, resolve conflicts first: %w", errors.Join(conflicts...))
	}
	if cfg != nil {
		for _, c := range plan {
			for _, name := range cfg.Skills {
				if skillEntry(name) == c.name {
					if c.after == nil {
						return fmt.Errorf("cannot remove bound skill %s", name)
					}
					if err := validateSkillBody(name, *c.after); err != nil {
						return err
					}
				}
			}
			if c.after == nil {
				for _, p := range cfg.Conventions {
					if p == c.name {
						return fmt.Errorf("cannot remove convention %s", p)
					}
				}
				for _, p := range cfg.Deployment.Requires {
					if p == c.name {
						return fmt.Errorf("cannot remove deployment requirement %s", p)
					}
				}
			}
		}
	}
	return commitPlanTo(out, root, base, next, plan, dry)
}

// Apply file changes and the lock together, rolling back earlier writes on failure.
func commitPlan(root *os.Root, base, next snapshot, plan []change, dry bool) error {
	return commitPlanTo(os.Stdout, root, base, next, plan, dry)
}

func commitPlanTo(out io.Writer, root *os.Root, base, next snapshot, plan []change, dry bool) error {
	if err := next.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	value := string(data) + "\n"
	previous, err := read(root, lockPath)
	if err != nil {
		return err
	}
	var current snapshot
	if previous != nil {
		if err := json.Unmarshal([]byte(*previous), &current); err != nil {
			return err
		}
	}
	if (previous == nil) != (base.Files == nil) || current.Schema != base.Schema || current.Version != base.Version || !maps.Equal(current.Files, base.Files) || !maps.Equal(current.Extensions, base.Extensions) {
		return errors.New("workflow lock changed during planning, retry with the current base")
	}
	if !equal(previous, &value) {
		plan = append(plan, change{lockPath, previous, &value})
	}
	fmt.Fprintf(out, "%d file changes including lock, target %s\n", len(plan), next.Version)
	if dry {
		return nil
	}
	for i, c := range plan {
		if err := apply(root, c); err != nil {
			failures := []error{err}
			for j := i - 1; j >= 0; j-- {
				prior := plan[j]
				if e := apply(root, change{prior.name, prior.after, prior.before}); e != nil {
					failures = append(failures, fmt.Errorf("rollback failed: %w", e))
				}
			}
			return errors.Join(failures...)
		}
	}
	return nil
}

// Write beside the destination so the final rename stays on one filesystem.
func apply(root *os.Root, c change) error {
	current, err := read(root, c.name)
	if err != nil {
		return err
	}
	if !equal(current, c.before) {
		return fmt.Errorf("concurrent change in %s", c.name)
	}
	if c.after == nil {
		return root.Remove(c.name)
	}
	if err = root.MkdirAll(path.Dir(c.name), 0755); err != nil {
		return err
	}
	temp := c.name + ".iaflow-tmp"
	f, err := root.OpenFile(temp, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, writeErr := f.WriteString(*c.after)
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	if c.before == nil {
		if err = root.Link(temp, c.name); err != nil {
			return err
		}
		return nil
	}
	return root.Rename(temp, c.name)
}

func selected(name string) (string, error) {
	name = strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "./")
	if !allowed.MatchString(name) {
		return "", fmt.Errorf("unsupported contribution path %q", name)
	}
	return name, nil
}
