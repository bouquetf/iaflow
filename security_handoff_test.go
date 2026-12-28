package main

import (
	"strings"
	"testing"
)

func TestManualSecurityHandoff(t *testing.T) {
	files := catalog(t).Files
	for skill, rules := range map[string][]string{
		"plan":   {"authorized target", "which checks require a human"},
		"build":  {"record the candidate", "Do not retry or delegate", "reconcile running jobs"},
		"review": {"exact candidate", "blocks approval for a required check", "cannot replace a mandatory automated gate"},
	} {
		content := strings.Join(strings.Fields(files[".agents/skills/iaflow-"+skill+"/SKILL.md"]), " ")
		for _, rule := range rules {
			if !strings.Contains(content, rule) {
				t.Errorf("%s is missing %q", skill, rule)
			}
		}
	}
}
