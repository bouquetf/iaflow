package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func fingerprint(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

func (s snapshot) validateExtensions() error {
	if s.Schema == 1 && len(s.Extensions) != 0 {
		return errors.New("extensions require workflow lock schema 2")
	}
	for name, digest := range s.Extensions {
		b, err := hex.DecodeString(digest)
		if !allowed.MatchString(name) || !filepath.IsLocal(name) || name == "AGENTS.md" || s.Files[name] != "" || err != nil || len(b) != sha256.Size {
			return fmt.Errorf("invalid local extension %q", name)
		}
	}
	return nil
}

// Limit discovery to immediate workflow directories. Never walk the source tree.
func entries(root *os.Root, dir string) ([]fs.DirEntry, error) {
	for p := dir; p != "."; p = path.Dir(p) {
		info, err := root.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsafe directory %s", p)
		}
	}
	f, err := root.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}

func inventory(root *os.Root) (map[string]string, error) {
	files := map[string]string{}
	paths := []string{"AGENTS.md"}
	for _, dir := range []string{".agents/skills", ".codex/agents"} {
		children, err := entries(root, dir)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			name := path.Join(dir, child.Name())
			if dir == ".agents/skills" {
				if !child.IsDir() && child.Type()&fs.ModeSymlink == 0 {
					continue
				}
				name += "/SKILL.md"
			}
			if allowed.MatchString(name) {
				paths = append(paths, name)
			}
		}
	}
	for _, name := range paths {
		v, err := read(root, name)
		if err != nil {
			return nil, err
		}
		if v != nil {
			files[name] = *v
		}
	}
	return files, nil
}

// Names are only hints. A role match never authorizes an edit or a rename.
func candidate(name string) string {
	id := strings.TrimSuffix(path.Base(name), ".toml")
	skill := strings.HasSuffix(name, "/SKILL.md")
	if skill {
		id = path.Base(path.Dir(name))
	}
	for _, word := range strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' }) {
		switch word {
		case "plan", "planning":
			if skill {
				return "iaflow-plan"
			}
		case "build", "implementation", "realisation", "task":
			if skill {
				return "iaflow-build"
			}
			return "iaflow_builder"
		case "qa", "validation", "review", "relecture":
			if skill {
				return "iaflow-review"
			}
			return "iaflow_reviewer"
		}
	}
	return ""
}

func report(root *os.Root, base, next snapshot, files map[string]string, compare bool) error {
	skills, agents := 0, 0
	for _, name := range names(files, base.Files, base.Extensions, next.Files) {
		text, exists := files[name]
		if exists {
			if strings.HasPrefix(name, ".agents/") {
				skills++
			}
			if strings.HasPrefix(name, ".codex/") {
				agents++
			}
		} else if !compare {
			continue
		}
		state := "extension"
		switch {
		case !exists:
			state = "available"
			if base.Files[name] != "" || base.Extensions[name] != "" {
				state = "missing"
			}
		case base.Files[name] != "":
			state = "managed"
			if text != base.Files[name] {
				state = "customized"
			}
		case name == "AGENTS.md":
			state = "project instructions"
		case base.Extensions[name] != "":
			state = "local"
			if fingerprint(text) != base.Extensions[name] {
				state = "local change"
			}
		case next.Files[name] != "":
			state = "equivalent"
			if next.Files[name] != text {
				state = "conflict"
			}
		}
		hint := ""
		if compare && exists {
			if target, ok := next.Files[name]; ok {
				if text == target {
					hint = " = bundled"
				} else {
					hint = " differs from bundled"
				}
			} else if c := candidate(name); c != "" {
				hint = " ? " + c + " (review manually)"
			}
		}
		fmt.Printf("%-20s %s%s\n", state, name, hint)
	}
	tools, err := entries(root, "tools")
	if err != nil {
		return err
	}
	scripts := 0
	for _, tool := range tools {
		if tool.Type().IsRegular() && strings.HasSuffix(tool.Name(), ".py") {
			scripts++
		}
	}
	fmt.Printf("%d skills, %d agents, %d Python files in tools/ (unmanaged)\n", skills, agents, scripts)
	return nil
}

func adoption(root *os.Root, cmd string, args []string, next snapshot) error {
	var base snapshot
	lock, err := read(root, lockPath)
	if err != nil {
		return err
	}
	if lock != nil {
		base, err = load(root)
		if err != nil {
			return err
		}
	}
	files, err := inventory(root)
	if err != nil {
		return err
	}
	if cmd == "scan" || cmd == "compare" {
		if len(args) != 0 {
			return errors.New(usage)
		}
		return report(root, base, next, files, cmd == "compare")
	}
	dry := false
	apply := false
	var list []string
	for _, arg := range args {
		switch arg {
		case "--dry-run":
			dry = true
		case "--apply":
			apply = true
		default:
			name, err := selected(arg)
			if err != nil {
				return err
			}
			list = append(list, name)
		}
	}
	if cmd == "migrate" {
		if dry == apply || base.Schema != 2 || len(list) == 0 {
			return errors.New("use migrate (--dry-run | --apply) PATH... after adoption")
		}
		return migrate(root, base, next, list, dry)
	}
	if apply {
		return errors.New(usage)
	}
	explicit := len(list) > 0
	if !explicit {
		list = names(files)
	}
	target := snapshot{Schema: 2, Version: base.Version, Files: maps.Clone(base.Files), Extensions: maps.Clone(base.Extensions)}
	if target.Files == nil {
		target.Files = map[string]string{}
		target.Version = next.Version
	}
	if target.Extensions == nil {
		target.Extensions = map[string]string{}
	}
	for _, name := range list {
		text, exists := files[name]
		if !exists {
			return fmt.Errorf("missing component %s", name)
		}
		if _, ok := target.Files[name]; ok {
			continue
		}
		if _, ok := target.Extensions[name]; ok {
			continue
		}
		if name == "AGENTS.md" && !explicit {
			fmt.Println("keep project instructions", name)
			continue
		}
		if bundled, ok := next.Files[name]; ok {
			if text != bundled && !explicit {
				return fmt.Errorf("conflicting %s: select it explicitly to preserve it as a customization, or select other paths", name)
			}
			fmt.Println("track against catalog", name)
			target.Files[name] = bundled
		} else {
			fmt.Println("track local extension", name)
			target.Extensions[name] = fingerprint(text)
		}
	}
	// Adoption records baselines only. Existing files are never installation targets.
	if len(target.Files)+len(target.Extensions) == 0 {
		return errors.New("no eligible workflow components found, use init to install the catalog")
	}
	return commitPlan(root, base, target, nil, dry)
}

func migrate(root *os.Root, base, next snapshot, list []string, dry bool) error {
	target := snapshot{Schema: 2, Version: base.Version, Files: maps.Clone(base.Files), Extensions: maps.Clone(base.Extensions)}
	for _, name := range list {
		text, ok := next.Files[name]
		if !ok {
			return fmt.Errorf("unknown catalog component %s", name)
		}
		if _, local := base.Extensions[name]; local {
			return fmt.Errorf("local extension overlaps catalog: %s", name)
		}
		target.Files[name] = text
	}
	if maps.Equal(target.Files, next.Files) {
		target.Version = next.Version
	}
	return syncFiles(root, base, target, dry)
}
