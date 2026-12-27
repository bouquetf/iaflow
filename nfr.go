package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var nfrID = regexp.MustCompile("^NFR-[A-Z][A-Z0-9]*(-[A-Z0-9]+)*-[0-9]{3,}$")

func nfrIDs(root *os.Root, name string, spec bool) ([]string, error) {
	name = filepath.ToSlash(name)
	if !filepath.IsLocal(name) || !strings.HasSuffix(name, ".md") {
		return nil, fmt.Errorf("expected a local Markdown path: %s", name)
	}
	text, err := read(root, name)
	if err != nil {
		return nil, err
	}
	if text == nil {
		return nil, fmt.Errorf("missing file %s", name)
	}
	var ids []string
	declared := false
	fence := ""
	for _, line := range strings.Split(strings.TrimPrefix(*text, "\uFEFF"), "\n") {
		line = strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
			continue
		}
		if spec {
			if strings.HasPrefix(line, "### NFR-") {
				ids = append(ids, strings.TrimPrefix(line, "### "))
			}
			continue
		}
		if value, ok := strings.CutPrefix(line, "- NFR:"); ok {
			if declared || strings.TrimSpace(value) == "" {
				return nil, fmt.Errorf("expected one non-empty NFR declaration in %s", name)
			}
			declared = true
			if strings.TrimSpace(value) != "NONE" {
				ids = strings.Fields(value)
			}
		}
	}
	if !spec && !declared {
		return nil, fmt.Errorf("missing NFR declaration in %s", name)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !nfrID.MatchString(id) || seen[id] {
			return nil, fmt.Errorf("invalid or duplicate requirement %q in %s", id, name)
		}
		seen[id] = true
	}
	return ids, nil
}

func checkNFR(root *os.Root, args []string) error {
	split := slices.Index(args, "--spec")
	if split < 2 || split == len(args)-1 {
		return fmt.Errorf("usage: iaflow check-nfr STORY TASK... --spec SPEC...")
	}
	sources := map[string]bool{}
	for _, name := range args[split+1:] {
		ids, err := nfrIDs(root, name, true)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if sources[id] {
				return fmt.Errorf("duplicate requirement %s", id)
			}
			sources[id] = true
		}
	}
	story, err := nfrIDs(root, args[0], false)
	if err != nil {
		return err
	}
	covered := map[string]bool{}
	for _, id := range story {
		if !sources[id] {
			return fmt.Errorf("unknown requirement %s", id)
		}
		covered[id] = false
	}
	for _, name := range args[1:split] {
		if filepath.Clean(name) == filepath.Clean(args[0]) {
			return fmt.Errorf("story cannot be its own task")
		}
		ids, err := nfrIDs(root, name, false)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, ok := covered[id]; !ok {
				return fmt.Errorf("%s is outside story scope in %s", id, name)
			}
			covered[id] = true
		}
	}
	for _, id := range story {
		if !covered[id] {
			return fmt.Errorf("no task covers %s", id)
		}
	}
	fmt.Printf("Mapped %d requirements. Verify outcomes separately.\n", len(story))
	return nil
}
