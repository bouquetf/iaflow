package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDashboardStoryDetails(t *testing.T) {
	r := project(t)
	dir, err := dashDir(r)
	must(t, err)
	d := dashboard{dir: dir}
	record := func(payload string) error { return dashboardCommand(r, []string{"record"}, strings.NewReader(payload)) }
	start := `{"version":1,"eventId":"first","runId":"test","cycle":"001","story":"A","revision":"123","type":"cycle.started","outcome":"Faster checkout","ticket":"SHOP-7","tasks":[{"id":"a","label":"Build","status":"running"},{"id":"b","label":"Test","status":"pending","dependsOn":["a"]}]}`
	for _, bad := range []string{strings.Replace(start, "running", "other", 1), strings.Replace(start, `["a"]`, `["missing"]`, 1), strings.Replace(start, `"id":"b"`, `"id":"a"`, 1)} {
		if record(bad) == nil {
			t.Fatal("accepted invalid task")
		}
	}
	must(t, record(start))
	must(t, record(start))
	path := filepath.Join(dir, "plan.json")
	plan := `[{"runId":"test","story":"B","outcome":"Orders","dependsOn":["A"]}]`
	must(t, os.WriteFile(path, []byte(plan), 0600))
	snap, err := d.snapshot(time.Now())
	must(t, err)
	if len(snap.Plan) != 1 || snap.Plan[0].Story != "B" || len(snap.Stories) != 1 {
		t.Fatal("plan must not create sessions")
	}
	e := snap.Stories[0].History[0]
	if e.Ticket != "SHOP-7" || e.Outcome != "Faster checkout" || len(e.Tasks) != 2 || e.Tasks[1].DependsOn[0] != "a" {
		t.Fatal("lost details")
	}
	must(t, os.WriteFile(path, []byte("["), 0600))
	snap, err = d.snapshot(time.Now())
	must(t, err)
	if len(snap.Plan) != 0 || len(snap.Warnings) == 0 || len(snap.Stories) != 1 {
		t.Fatal("malformed plan hid history")
	}
}

func TestDashboardUnavailableSources(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	read := func(want ...string) dashSnapshot {
		t.Helper()
		s, err := d.snapshot(time.Now())
		must(t, err)
		if !slices.Equal(s.UnavailableSources, want) || len(s.Warnings) != len(want) {
			t.Fatalf("expected %v, got %v (%v)", want, s.UnavailableSources, s.Warnings)
		}
		return s
	}
	write := func(name, content string) {
		t.Helper()
		must(t, os.WriteFile(filepath.Join(d.dir, name), []byte(content), 0600))
	}
	const plan = `[{"runId":"demo","story":"pending"}]`
	const cache = `{"DefaultBranch":"main","Head":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","Pulls":[{"Number":9,"Target":"main","State":"open"}]}`
	read() // Both optional files are absent.
	write("plan.json", plan)
	write("delivery.json", cache)
	checkRestored := func() {
		t.Helper()
		s := read()
		if len(s.Plan) != 1 || s.Plan[0].Story != "pending" || s.Delivery == nil || len(s.Delivery.Pulls) != 1 || s.Delivery.Pulls[0].State != "open" {
			t.Fatal("missing restored work")
		}
	}
	checkRestored()
	write("plan.json", "[")
	if s := read("plan.json"); s.Delivery == nil {
		t.Fatal("plan failure hid delivery")
	}
	write("delivery.json", "{")
	read("plan.json", "delivery.json")
	write("plan.json", plan)
	for _, bad := range []string{"{", "null", "{}"} {
		write("delivery.json", bad)
		if s := read("delivery.json"); len(s.Plan) != 1 {
			t.Fatal("cache failure hid plan")
		}
	}
	for _, state := range []string{"open", "draft"} {
		data := strings.Replace(cache, `"open"`, `"`+state+`"`, 1)
		for _, target := range []string{"", `"Target":"  ",`, `"Target":null,`} {
			write("delivery.json", strings.Replace(data, `"Target":"main",`, target, 1))
			if s := read("delivery.json"); s.Delivery != nil || len(s.Plan) != 1 {
				t.Fatal("invalid cache must be isolated")
			}
		}
		write("delivery.json", strings.Replace(data, `"Target":"main"`, `"Target":"other"`, 1))
		if s := read(); s.Delivery == nil || s.Delivery.Pulls[0].Target != "other" {
			t.Fatal("valid non-default target rejected")
		}
	}
	write("delivery.json", cache)
	checkRestored()
}

func TestDashboardLocalSubjects(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, output)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "-q")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgSign=false", "commit", "--allow-empty", "-m", "First line\nSecond line")
	sha := git("rev-parse", "HEAD")
	snap := dashSnapshot{Stories: []dashStory{{History: []dashEvent{{Revision: sha}, {Revision: strings.Repeat("a", 40)}, {Revision: "--all"}}}}}
	snap.loadStoryDetails(filepath.Join(dir, ".git", "iaflow", "dashboard"))
	if len(snap.Subjects) != 1 || snap.Subjects[sha] != "First line" {
		t.Fatalf("unexpected subjects: %v", snap.Subjects)
	}

	// Use only the observed remote-tracking ref, even when HEAD moves.
	git("update-ref", "refs/remotes/origin/trunk", sha)
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgSign=false", "commit", "--allow-empty", "-m", "Same tree")
	other := git("rev-parse", "HEAD")
	base := dashStory{RunID: "r", Story: "A", Cycle: "1", Session: "completed", Integration: "merged", Revision: sha}
	check := func(s dashStory, want string) {
		if s.History == nil {
			s.History = []dashEvent{{Type: "revision.changed", Cycle: s.Cycle, Revision: s.Revision}}
		}
		t.Helper()
		snap.Stories = []dashStory{s}
		snap.checkInclusions(filepath.Join(dir, ".git", "iaflow", "dashboard"), "trunk")
		result := snap.Stories[0].Inclusion
		if want == "" {
			if result != nil {
				t.Fatalf("false inclusion: %+v", result)
			}
		} else if result == nil || result.Kind != want || result.Commit != sha || result.Tip != sha {
			t.Fatalf("want %s, got %+v", want, result)
		}
	}
	check(base, "ancestor")
	noChange := base
	noChange.History = []dashEvent{{Type: "cycle.started", Cycle: "1", Revision: sha}}
	check(noChange, "")
	story := base
	story.Revision = sha[:7]
	check(story, "ancestor")
	story.Base = sha
	check(story, "")
	story = base
	story.TargetBranch = "staging"
	check(story, "")
	story = base
	story.Integration = "pending"
	check(story, "")
	story = base
	story.Revision = other
	story.PullRequest = "#7"
	story.MergeCommit = other
	check(story, "")
	snap.Delivery = &deliveryOverview{Pulls: []pullSummary{{Number: 7, State: "merged", Target: "trunk", Merge: other, Head: sha}}}
	check(story, "same-tree")
	// A verified squash links the source to a different commit on trunk.
	squash := story
	squash.TargetBranch, squash.MergeCommit, squash.PullRequest = "trunk", sha, "7"
	squash.History = []dashEvent{{Type: "cycle.started", Cycle: "1", Revision: other}}
	pr := &snap.Delivery.Pulls[0]
	pr.Head, pr.Merge, pr.Integration = other, sha, "verified"
	check(squash, "verified-pr")
	squash.PullRequest = "#7"
	check(squash, "verified-pr")
	for _, id := range []string{sha, sha[:7], other, other[:7]} {
		squash.Base = id
		check(squash, "")
	}
	squash.Base = ""
	for _, field := range []*string{&pr.Head, &pr.Merge, &pr.Target, &pr.State, &pr.Integration, &squash.PullRequest, &squash.MergeCommit} {
		original := *field
		*field = "mismatch"
		check(squash, "")
		*field = original
	}
	pr.Merge, squash.MergeCommit = other, other
	check(squash, "")
	snap.Delivery = nil
	story.Integration = "unknown"
	story.MergeCommit = ""
	story.PullRequest = ""
	snap.Plan = []dashPlanEntry{{RunID: "r", Story: "A", Component: &dashComponent{Cycle: "1", Source: other, Commit: sha, Evidence: "Compared component files"}}}
	check(story, "")
	// Assemble two sibling commits with a shared component.
	write := func(name, value string) {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(value), 0600))
		git("add", name)
	}
	commit := func(msg string) string {
		git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgSign=false", "commit", "-m", msg)
		return git("rev-parse", "HEAD")
	}
	write("component", "original\n")
	story.Revision = commit("Component")
	git("switch", "--detach", other)
	write("component", "original\nextra\n")
	write("another", "other\n")
	sha = commit("Combined")
	git("update-ref", "refs/remotes/origin/trunk", sha)
	c := snap.Plan[0].Component
	c.Source, c.Commit = story.Revision, sha
	check(story, "")
	c.ReviewedChanges = map[string]string{"component": "1/0"}
	check(story, "component")
	story.Cycle = "2"
	check(story, "")
	story.Cycle = "1"
	story.RunID = "other"
	check(story, "")
	// A sibling that omitted the component cannot be credited, even if
	// the supplied line counts describe the deletion accurately.
	story.RunID = "r"
	git("switch", "--detach", other)
	write("unrelated", "different work\n")
	c.Commit = commit("Unrelated")
	git("update-ref", "refs/remotes/origin/trunk", c.Commit)
	c.ReviewedChanges = map[string]string{"component": "0/1"}
	check(story, "")
}

func TestTrackingPlan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	for tracking, valid := range map[string]bool{
		`{"after":"end","local":true}`:                               true,
		`{"after":"end","runId":"next","story":"A","start":"begin"}`: true,
		`{"local":true}`: false,
		`{"after":"end","runId":"next","story":"A"}`:                false,
		`{"after":"end","runId":"run","story":"A","start":"begin"}`: false,
		`{"after":"end","local":true,"story":"B"}`:                  false,
	} {
		raw := `[{"runId":"run","story":"A","tracking":` + tracking + `}]`
		must(t, os.WriteFile(path, []byte(raw), 0600))
		entries, err := readDashPlan(path)
		if (err == nil) != valid || valid && entries[0].Tracking.After != "end" {
			t.Errorf("unexpected tracking result for %s: %v", tracking, err)
		}
	}
}
