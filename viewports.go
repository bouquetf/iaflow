package main

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

type validationConfig struct {
	Viewports viewportPolicy `yaml:"viewports" json:"viewports"`
}

type viewportPolicy struct {
	Required    widths `yaml:"required" json:"required,omitempty"`
	Recommended widths `yaml:"recommended" json:"recommended,omitempty"`
	Optional    widths `yaml:"optional" json:"optional,omitempty"`
}

type widths []int

// YAML can coerce floats to integers and skip null sequence entries.
func (w *widths) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: expected a list of viewport widths", node.Line)
	}
	for _, item := range node.Content {
		if item.ShortTag() != "!!int" {
			return fmt.Errorf("line %d: expected an integer viewport width", item.Line)
		}
	}
	return node.Decode((*[]int)(w))
}

type viewportGroup struct {
	name   string
	widths widths
}

func (v viewportPolicy) groups() []viewportGroup {
	return []viewportGroup{{"required", v.Required}, {"recommended", v.Recommended}, {"optional", v.Optional}}
}

func (v viewportPolicy) validate() error {
	seen := make(map[int]string)
	for _, group := range v.groups() {
		for _, width := range group.widths {
			if width <= 0 {
				return fmt.Errorf("%s width must be positive, got %d", group.name, width)
			}
			if previous, ok := seen[width]; ok {
				return fmt.Errorf("duplicate width %d in %s and %s", width, previous, group.name)
			}
			seen[width] = group.name
		}
	}
	if len(seen) == 0 {
		return errors.New("specify at least one width")
	}
	return nil
}
