package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

const projectPath = ".iaflow/project.yaml"

type projectConfig struct {
	Project struct {
		Name     string `yaml:"name"`
		Branch   string `yaml:"default_branch"`
		Language string `yaml:"language"`
	} `yaml:"project"`
	Conventions map[string]string `yaml:"conventions"`
	Skills      map[string]string `yaml:"skills"`
	Deployment  struct {
		Enabled     bool     `yaml:"enabled"`
		Trigger     string   `yaml:"trigger"`
		Approval    string   `yaml:"approval"`
		Environment string   `yaml:"environment"`
		Checks      []string `yaml:"checks"`
		Requires    []string `yaml:"requires"`
	} `yaml:"deployment"`
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

func configure(root *os.Root, dry bool) error {
	if _, err := load(root); err != nil {
		return err
	}
	current, err := read(root, projectPath)
	if err != nil {
		return err
	}
	if current != nil {
		return fmt.Errorf("%s already exists", projectPath)
	}
	dir, err := filepath.Abs(root.Name())
	if err != nil {
		return err
	}
	var c projectConfig
	c.Project.Name = filepath.Base(dir)
	c.Project.Language = "en"
	c.Project.Branch = "main"
	c.Deployment.Approval = "required"
	c.Deployment.Trigger = "after-merge"
	content, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	if dry {
		fmt.Print(string(content))
		return nil
	}
	text := string(content)
	return apply(root, change{name: projectPath, after: &text})
}

func requireProjectFile(root *os.Root, name string) (string, error) {
	if !fs.ValidPath(name) || name == "." || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:\r\n") || strings.EqualFold(strings.Split(name, "/")[0], ".git") {
		return "", fmt.Errorf("unsafe project path %q", name)
	}
	text, err := read(root, name)
	if err != nil {
		return "", err
	}
	if text == nil || strings.TrimSpace(*text) == "" {
		return "", fmt.Errorf("missing or empty project file %q", name)
	}
	return *text, nil
}

func skillEntry(name string) string { return ".agents/skills/" + name + "/SKILL.md" }

func checkSkill(root *os.Root, name string) error {
	if !identifier.MatchString(name) {
		return fmt.Errorf("invalid skill name %q", name)
	}
	body, err := requireProjectFile(root, skillEntry(name))
	if err != nil {
		return err
	}
	header, instructions, ok := strings.Cut(strings.TrimPrefix(body, "---\n"), "\n---\n")
	var meta struct {
		Name string `yaml:"name"`
	}
	if !ok || strings.TrimSpace(instructions) == "" || !strings.HasPrefix(body, "---\n") || yaml.Unmarshal([]byte(header), &meta) != nil || meta.Name != name {
		return fmt.Errorf("expected matching skill front matter in %s", skillEntry(name))
	}
	return nil
}

func projectSettings(root *os.Root, optional bool) (*projectConfig, error) {
	data, err := read(root, projectPath)
	if err != nil {
		return nil, err
	}
	if data == nil {
		if optional {
			return nil, nil
		}
		return nil, errors.New("run iaflow configure first")
	}
	var c projectConfig
	dec := yaml.NewDecoder(strings.NewReader(*data))
	dec.KnownFields(true)
	if err = dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", projectPath, err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("expected exactly one YAML document")
	}
	if err = c.validate(root); err != nil {
		return nil, fmt.Errorf("%s: %w", projectPath, err)
	}
	return &c, nil
}

func validBranch(branch string) bool {
	if branch == "@" || branch == "HEAD" || !fs.ValidPath(branch) || strings.HasPrefix(branch, "-") ||
		strings.HasSuffix(branch, ".") || strings.ContainsAny(branch, " \t\r\n:~^?*[\\") ||
		strings.Contains(branch, "..") || strings.Contains(branch, "@{") {
		return false
	}
	for _, part := range strings.Split(branch, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func (c *projectConfig) validate(root *os.Root) error {
	p, d := c.Project, c.Deployment
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Language) == "" || !validBranch(p.Branch) {
		return errors.New("invalid project name, language or default_branch")
	}
	for _, k := range names(c.Conventions) {
		if !identifier.MatchString(k) {
			return fmt.Errorf("invalid convention %q", k)
		}
		if _, err := requireProjectFile(root, c.Conventions[k]); err != nil {
			return err
		}
	}
	for _, k := range names(c.Skills) {
		if !identifier.MatchString(k) {
			return fmt.Errorf("invalid capability %q", k)
		}
		if err := checkSkill(root, c.Skills[k]); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	if d.Approval != "" && d.Approval != "required" {
		return errors.New("deployment approval must be required")
	}
	if d.Trigger != "" && d.Trigger != "after-merge" && d.Trigger != "manual" {
		return errors.New("unsupported deployment trigger")
	}
	if !d.Enabled {
		return nil
	}
	if d.Approval != "required" || d.Trigger == "" || strings.TrimSpace(d.Environment) == "" || c.Skills["deploy"] == "" || c.Skills["deploy"] == "iaflow-deploy" || len(d.Checks) == 0 {
		return errors.New("enabled deployment needs required approval, trigger, environment, project deploy skill and checks")
	}
	if err := checkSkill(root, "iaflow-deploy"); err != nil {
		return err
	}
	if _, err := requireProjectFile(root, ".codex/agents/iaflow_deployer.toml"); err != nil {
		return err
	}
	for _, name := range d.Requires {
		if _, err := requireProjectFile(root, name); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, check := range d.Checks {
		if !identifier.MatchString(check) || seen[check] {
			return fmt.Errorf("invalid or duplicate check %q", check)
		}
		seen[check] = true
	}
	return nil
}

func projectCommand(root *os.Root, args []string) error {
	if args[0] == "configure" {
		if len(args) == 1 || len(args) == 2 && args[1] == "--dry-run" {
			return configure(root, len(args) == 2)
		}
		return errors.New(usage)
	}
	machine := args[0] == "plan" && len(args) == 3 && args[2] == "--json"
	if args[0] == "plan" && len(args) != 2 && !machine || args[0] == "capabilities" && len(args) != 1 {
		return errors.New(usage)
	}
	if _, err := load(root); err != nil {
		return err
	}
	c, err := projectSettings(root, false)
	if err != nil {
		return err
	}
	d := c.Deployment
	var key string
	if args[0] == "plan" {
		key = args[1]
		if (key == "deploy" || key == "rollback") && !d.Enabled {
			return errors.New("deployment disabled")
		}
		if c.Skills[key] == "" {
			return fmt.Errorf("undeclared capability %q", key)
		}
	}
	if machine {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{
			"project": c.Project.Name, "default_branch": c.Project.Branch, "language": c.Project.Language,
			"capability": key, "skill": c.Skills[key], "conventions": c.Conventions, "environment": d.Environment,
			"trigger": d.Trigger, "approval": d.Approval, "checks": d.Checks, "requires": d.Requires,
		})
	}
	fmt.Printf("Project %s, branch %s, language %s\n", c.Project.Name, c.Project.Branch, c.Project.Language)
	for _, key := range names(c.Conventions) {
		fmt.Printf("Read %s: %s\n", key, c.Conventions[key])
	}
	if args[0] == "capabilities" {
		for _, key := range names(c.Skills) {
			fmt.Printf("%s: %s\n", key, skillEntry(c.Skills[key]))
		}
		fmt.Printf("Deployment enabled: %t\n", c.Deployment.Enabled)
		return nil
	}
	fmt.Printf("Plan only. Follow %s\n", skillEntry(c.Skills[key]))
	if key == "deploy" || key == "rollback" {
		fmt.Printf("Target %s. Trigger %s. Agent iaflow_deployer.\n", d.Environment, d.Trigger)
		fmt.Println("Verify integrated revision and evidence. Require separate human approval before action.")
		for _, name := range d.Requires {
			fmt.Println("Required file:", name)
		}
		fmt.Println("Verify:", strings.Join(d.Checks, ", "))
		if key == "deploy" && c.Skills["rollback"] != "" {
			fmt.Println("Recovery requires separate approval:", skillEntry(c.Skills["rollback"]))
		}
	}
	return nil
}
