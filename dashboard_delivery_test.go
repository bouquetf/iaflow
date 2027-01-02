package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestDeliveryOverview(t *testing.T) {
	main := strings.Repeat("a", 40)
	merge := strings.Repeat("b", 40)
	tag := strings.Repeat("c", 40)
	read := func(route string, v any) error {
		fixtures := map[string]string{
			"":                    `{"default_branch":"trunk"}`,
			"/commits?per_page=1": fmt.Sprintf(`[{"sha":"%s"}]`, main),
			"/pulls?state=all&sort=updated&direction=desc&per_page=20": fmt.Sprintf(`[{"number":1,"state":"closed","base":{"ref":"staging"},"merged_at":"2026-01-01T00:00:00Z","merge_commit_sha":"%s"},{"number":2,"state":"open","draft":true,"base":{"ref":"trunk"},"merge_commit_sha":"%s"}]`, merge, merge),
			"/releases?per_page=20": `[{"tag_name":"v2","published_at":"2026-03-01T00:00:00Z"},{"tag_name":"v1","published_at":"2026-02-01T00:00:00Z"},{"tag_name":"preview","prerelease":true,"published_at":"2026-01-02T00:00:00Z"}]`,
			"/tags?per_page=100":    fmt.Sprintf(`[{"name":"only-tag","commit":{"sha":"%[1]s"}},{"name":"v2","commit":{"sha":"%[1]s"}},{"name":"v1","commit":{"sha":"%[1]s"}},{"name":"preview","commit":{"sha":"%[1]s"}}]`, tag),
		}
		return json.Unmarshal([]byte(fixtures[route]), v)
	}
	for _, verified := range []bool{false, true} {
		d, err := collectDelivery("test/repo", read, func(a, b string) bool { return verified && a == merge && (b == main || b == tag) })
		must(t, err)
		p, q := d.Pulls[0], d.Pulls[1]
		if d.DefaultBranch != "trunk" || p.Target != "staging" || p.State != "merged" || q.Target != "trunk" || q.State != "draft" || q.Merge != "" || q.Release != "" || len(d.Releases) != 3 || len(d.Tags) != 4 {
			t.Fatalf("invalid overview %+v", d)
		}
		if verified && (p.Release != "v1" || p.Integration != "verified") || !verified && (p.Release != "" || p.Integration != "unverified") {
			t.Fatalf("invalid ancestry %+v", p)
		}
	}
	for _, draft := range []bool{false, true} {
		get := func(route string, v any) error {
			if strings.HasPrefix(route, "/pulls?") {
				return json.Unmarshal([]byte(fmt.Sprintf(`[{"number":9,"state":"open","draft":%t}]`, draft)), v)
			}
			return read(route, v)
		}
		if _, err := collectDelivery("test/repo", get, nil); err == nil {
			t.Errorf("accepted missing PR target during sync (draft=%t)", draft)
		}
	}
	if _, err := collectDelivery("a/b", func(string, any) error { return errors.New("offline") }, nil); err == nil {
		t.Fatal("incomplete sync")
	}
}
func TestDeliveryOrigin(t *testing.T) {
	for _, s := range []string{"git@github.com:org/demo.git", "https://github.com/org/demo"} {
		got, err := githubRepository(s)
		must(t, err)
		if got != "org/demo" {
			t.Fatal(got)
		}
	}
	for _, s := range []string{"https://user@github.com/org/repo", "https://github.com/org/..", "git@elsewhere:org/demo", "https://github.com/org/repo?x"} {
		if _, err := githubRepository(s); err == nil {
			t.Fatal(s)
		}
	}
}
func TestStoryDelivery(t *testing.T) {
	events := cycleEvents()[:1]
	next := events[0]
	next.EventID, next.Sequence, next.Type = "complete", 2, "session.completed"
	events = append(events, next)
	next.EventID, next.Sequence, next.Type = "pr", 3, "delivery.updated"
	next.PullRequest, next.TargetBranch = "#7 open", "main"
	events = append(events, next)
	next.EventID, next.Sequence, next.Release, next.PullRequest = "published", 4, "v1", ""
	events = append(events, next)
	stories, err := replayDashboard(events)
	must(t, err)
	s := stories[0]
	if s.Session != "completed" || s.PullRequest != "#7 open" || s.Release != "v1" || s.Deployment != "unknown" || s.Integration != "unknown" {
		t.Fatalf("coupled delivery states %+v", s)
	}
	next = events[0]
	next.Cycle, next.EventID, next.Sequence = "002", "new", 5
	stories, err = replayDashboard(append(events, next))
	must(t, err)
	if stories[0].PullRequest != "" || stories[0].Release != "" {
		t.Fatal("stale delivery data")
	}
}

func TestDeliveryContextChange(t *testing.T) {
	for _, change := range []dashEvent{{Environment: "prod"}, {Release: "v2"}, {PullRequest: "#2"}, {TargetBranch: "main"}, {MergeCommit: "new"}} {
		s := dashStory{Revision: "abc", Cycle: "1", Environment: "test", Deployment: "healthy", Integration: "merged", Release: "v1", PullRequest: "#1", TargetBranch: "other", MergeCommit: "old"}
		change.Type, change.Revision, change.Cycle = "delivery.updated", "abc", "1"
		must(t, s.applyEvent(change))
		if s.Deployment != "unknown" {
			t.Fatalf("inherited deployment %+v", s)
		}
		if (change.TargetBranch != "" || change.PullRequest != "" || change.MergeCommit != "") && (s.Integration != "unknown" || s.Release != "") {
			t.Fatalf("inherited integration %+v", s)
		}
	}
	p := pullSummary{Branch: "work", Head: strings.Repeat("a", 40), UniquePrefix: "aaaaaaaa"}
	if p.matches("work", "aaaaaaa") || p.matches("other", p.Head) || !p.matches("work", "aaaaaaaa") || !p.matches("work", p.Head) {
		t.Fatal("unsafe PR match")
	}
}

func TestIntegrationStep(t *testing.T) {
	for input, want := range map[string]string{
		"0\t1\n": "qualify", "0 2": "qualify", "1 2": "replay", "2 0": "contained",
		"0 0": "contained", "": "unknown", "-1 2": "unknown", "a 0": "unknown", "0 1 2": "unknown",
	} {
		if got := integrationStep(input); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
}
