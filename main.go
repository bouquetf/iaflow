package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const version = "0.10.0"
const lockPath = ".iaflow/workflow.lock"

//go:embed all:catalog
var bundled embed.FS

type snapshot struct {
	Schema     int               `json:"schema"`
	Version    string            `json:"version"`
	Files      map[string]string `json:"files"`
	Extensions map[string]string `json:"extensions,omitempty"`
}

var allowed = regexp.MustCompile(`^(AGENTS\.md|\.agents/skills/[a-z][a-z0-9_-]*/SKILL\.md|\.codex/agents/[a-z][a-z0-9_-]*\.toml)$`)

func readCatalog() (snapshot, error) {
	s := snapshot{Schema: 1, Version: version, Files: map[string]string{}}
	err := fs.WalkDir(bundled, "catalog", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := bundled.ReadFile(name)
		s.Files[strings.TrimPrefix(name, "catalog/")] = string(data)
		return err
	})
	if err != nil {
		return s, err
	}
	return s, s.validate()
}

func (s snapshot) validate() error {
	if (s.Schema != 1 && s.Schema != 2) || s.Version == "" || s.Files == nil || len(s.Files)+len(s.Extensions) == 0 {
		return errors.New("invalid or unsupported workflow lock")
	}
	if err := s.validateExtensions(); err != nil {
		return err
	}
	for name, data := range s.Files {
		if !allowed.MatchString(name) || !filepath.IsLocal(name) || data == "" || strings.ContainsRune(data, 0) {
			return fmt.Errorf("invalid workflow entry %q", name)
		}
	}
	return nil
}

func names(sets ...map[string]string) []string {
	var list []string
	for _, set := range sets {
		for k := range set {
			list = append(list, k)
		}
	}
	slices.Sort(list)
	return slices.Compact(list)
}

// Refuse links even when their targets are inside the project.
func read(root *os.Root, name string) (*string, error) {
	for dir := name; dir != "."; dir = path.Dir(dir) {
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 || (dir == name && !info.Mode().IsRegular()) || (dir != name && !info.IsDir()) {
			return nil, fmt.Errorf("unsafe path %s", dir)
		}
	}
	data, err := root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("expected UTF-8 text in %s", name)
	}
	value := strings.ReplaceAll(string(data), "\r\n", "\n")
	return &value, nil
}

func load(root *os.Root) (snapshot, error) {
	var s snapshot
	data, err := read(root, lockPath)
	if err != nil {
		return s, err
	}
	if data == nil {
		return s, errors.New("no workflow.lock here, run iaflow init at the project root")
	}
	if err = json.Unmarshal([]byte(*data), &s); err != nil {
		return s, err
	}
	return s, s.validate()
}

const usage = `iaflow - portable development workflow
Run at the project root
  init [--dry-run] [--skip-agents-md]   Install the bundled workflow
  check-nfr STORY TASK... --spec SPEC...  Check required coverage in Markdown
  dispatch EVENTS STATE PLAN ABSOLUTE_WORKER [ARG...]  Watch for authorized work
  dashboard [capabilities|status [--json]|record|complete|followup|reconcile [--apply]|report|sync github|watch|stop|rebuild]  Local workflow dashboard
  dashboard complete  Check a session.completed JSON event with result.after on stdin
  dashboard reconcile  Preview journal gaps and proposed corrections as JSON
  dashboard reconcile --apply  Record one separately authorized correction from stdin
  mandate [--base SHA]  Evaluate a JSON request on stdin without executing it
  preflight [--json] [--dry-run|--apply] [--base REF] [--commit SHA] [--proof PATH]
  configure [--dry-run]     Create a project configuration with deployment disabled
  capabilities              Validate and list project skill bindings
  plan CAPABILITY [--json]  Show the selected project procedure without executing it
  scan                      Inventory existing workflow files
  compare                   Compare local and bundled components
  adopt [--dry-run] [PATH...]  Track existing files without replacing them
  migrate (--dry-run | --apply) PATH...  Apply selected catalog components
  contribute prepare PATH...  Print a selected patch for review
  status                    Compare tracked files with the installed base
  doctor                    Check the lock and missing files
  diff                      Print a Git patch against the installed base
  contribute PATH...        Print a patch for selected workflow files only
  update [--dry-run]        Reconcile with the bundled workflow
  version                   Print the CLI and bundled workflow version`

func run(root *os.Root, args []string, next snapshot) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	cmd := args[0]
	switch cmd {
	case "dispatch":
		return dispatchCommand(args[1:])
	case "dashboard":
		return dashboardCommand(root, args[1:], os.Stdin)
	case "mandate":
		return mandateCommand(args[1:], os.Stdin, os.Stdout)
	case "preflight":
		return preflight(root, args[1:], next, os.Stdout)
	case "configure", "capabilities", "plan":
		return projectCommand(root, args)
	case "check-nfr":
		return checkNFR(root, args[1:])
	case "scan", "compare", "adopt", "migrate":
		return adoption(root, cmd, args[1:], next)
	}
	skip := cmd == "init" && slices.Contains(args[1:], "--skip-agents-md")
	if skip {
		args = slices.DeleteFunc(args, func(s string) bool { return s == "--skip-agents-md" })
		delete(next.Files, "AGENTS.md")
	}
	dry := len(args) == 2 && args[1] == "--dry-run"
	if len(args) > 1 && cmd != "contribute" && !(dry && (cmd == "init" || cmd == "update")) {
		return errors.New(usage)
	}
	switch cmd {
	case "version":
		fmt.Println("iaflow", version, "workflow", next.Version)
		return nil
	case "init":
		data, err := read(root, lockPath)
		if err != nil {
			return err
		}
		if data != nil {
			return errors.New("already initialized, use update")
		}
		return syncFiles(root, snapshot{}, next, dry)
	case "status", "doctor", "diff", "contribute", "update":
	default:
		return errors.New(usage)
	}
	base, err := load(root)
	if err != nil {
		return err
	}
	list := names(base.Files)
	switch cmd {
	case "update":
		target, err := updateTarget(base, next)
		if err != nil {
			return err
		}
		return syncFiles(root, base, target, dry)
	case "contribute":
		if len(args) > 1 && args[1] == "prepare" {
			args = args[1:]
		}
		if len(args) < 2 {
			return errors.New("select at least one workflow file")
		}
		return patch(os.Stdout, root, base, args[1:])
	case "diff":
		return patch(os.Stdout, root, base, list)
	}
	fmt.Printf("Installed %s, bundled %s\n", base.Version, next.Version)
	changed, missing := 0, 0
	for _, name := range list {
		value, err := read(root, name)
		if err != nil {
			return err
		}
		if value == nil {
			fmt.Println("missing", name)
			missing++
		} else if *value != base.Files[name] {
			fmt.Println("modified", name)
			changed++
		}
	}
	for _, name := range names(base.Extensions) {
		value, err := read(root, name)
		if err != nil {
			return err
		}
		if value == nil {
			fmt.Println("missing extension", name)
			missing++
		} else if fingerprint(*value) != base.Extensions[name] {
			fmt.Println("modified extension", name)
			changed++
		}
	}
	if base.Schema == 2 {
		fmt.Printf("%d local extensions, ", len(base.Extensions))
	}
	fmt.Printf("%d managed, %d modified, %d missing\n", len(list), changed, missing)
	if cmd == "doctor" {
		if _, err := projectSettings(root, true); err != nil {
			return err
		}
	}
	if cmd == "doctor" && missing > 0 {
		return errors.New("restore missing files from Git or resolve local deletions")
	}
	return nil
}

func updateTarget(base, next snapshot) (snapshot, error) {
	if base.Schema == 2 {
		target := snapshot{Schema: 2, Version: next.Version, Files: map[string]string{}, Extensions: base.Extensions}
		for name := range base.Files {
			text, ok := next.Files[name]
			if !ok {
				return snapshot{}, fmt.Errorf("catalog no longer contains %s, review manually", name)
			}
			target.Files[name] = text
		}
		return target, nil
	}
	if _, managed := base.Files["AGENTS.md"]; !managed {
		delete(next.Files, "AGENTS.md")
	}
	return next, nil
}

func main() {
	next, err := readCatalog()
	if err == nil {
		var root *os.Root
		root, err = os.OpenRoot(".")
		if err == nil {
			err = run(root, os.Args[1:], next)
			root.Close()
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "iaflow:", err)
		os.Exit(1)
	}
}
