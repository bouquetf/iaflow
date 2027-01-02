package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The monitor reads this cache offline. Only an explicit sync contacts GitHub.
type deliveryOverview struct {
	Repository, DefaultBranch, Head string
	Synced                          time.Time
	Pulls                           []pullSummary
	Releases                        []releaseSummary
	Tags                            []string
}
type pullSummary struct {
	NextStep, UniquePrefix                                          string
	Number                                                          int
	Title, Branch, Target, State, Head, Merge, Integration, Release string
	MergedAt                                                        *time.Time
}

// Without a target we cannot rule out work against the default branch.
func (d deliveryOverview) checkPullTargets() error {
	for _, pr := range d.Pulls {
		if (pr.State == "open" || pr.State == "draft") && strings.TrimSpace(pr.Target) == "" {
			return fmt.Errorf("missing target for active pull request #%d", pr.Number)
		}
	}
	return nil
}

type releaseSummary struct {
	Tag       string
	SHA       string
	Preview   bool
	Published time.Time
}

var githubOrigin = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+)$`)
var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

func githubRepository(origin string) (string, error) {
	m := githubOrigin.FindStringSubmatch(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(origin), "/"), ".git"))
	if m == nil || strings.HasSuffix(m[1], "/.") || strings.HasSuffix(m[1], "/..") {
		return "", errors.New("dashboard sync requires a github.com origin")
	}
	return m[1], nil
}

type githubRead func(string, any) error

func publicGitHub(ctx context.Context, repo string) githubRead {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(route string, out any) error {
		req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+repo+route, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "iaflow-dashboard")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("GitHub %s returned %s", route, resp.Status)
		}
		return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out)
	}
}

func collectDelivery(repo string, get githubRead, contains func(string, string) bool) (deliveryOverview, error) {
	d := deliveryOverview{Repository: repo}
	var meta struct {
		Default string `json:"default_branch"`
	}
	var head []struct{ SHA string }
	var pulls []struct {
		Number       int
		Title, State string
		Draft        bool
		Merged       *time.Time `json:"merged_at"`
		Merge        string     `json:"merge_commit_sha"`
		Head, Base   struct{ Ref, SHA string }
	}
	var releases []struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Published         time.Time `json:"published_at"`
	}
	var tags []struct {
		Name   string
		Commit struct{ SHA string }
	}
	for _, q := range []struct {
		path string
		out  any
	}{
		{"", &meta}, {"/commits?per_page=1", &head}, {"/pulls?state=all&sort=updated&direction=desc&per_page=20", &pulls},
		{"/releases?per_page=20", &releases}, {"/tags?per_page=100", &tags},
	} {
		if err := get(q.path, q.out); err != nil {
			return d, err
		}
	}
	if meta.Default == "" || len(head) == 0 || !commitID.MatchString(head[0].SHA) {
		return d, errors.New("missing default branch or commit")
	}
	d.DefaultBranch, d.Head = meta.Default, head[0].SHA
	refs := map[string]string{}
	for _, tag := range tags {
		refs[tag.Name] = tag.Commit.SHA
		d.Tags = append(d.Tags, tag.Name)
	}
	for _, r := range releases {
		if r.Draft || r.Published.IsZero() {
			continue
		}
		d.Releases = append(d.Releases, releaseSummary{r.Tag, refs[r.Tag], r.Prerelease, r.Published})
	}
	for _, raw := range pulls {
		p := pullSummary{Number: raw.Number, Title: raw.Title, State: raw.State, Branch: raw.Head.Ref, Head: raw.Head.SHA, Target: raw.Base.Ref, MergedAt: raw.Merged, Integration: "unverified"}
		if raw.Draft && raw.State == "open" {
			p.State = "draft"
		}
		if raw.Merged != nil {
			p.State = "merged"
			p.Merge = raw.Merge
			if commitID.MatchString(p.Merge) {
				if contains(p.Merge, d.Head) {
					p.Integration = "verified"
				}
				var earliest time.Time
				for _, r := range d.Releases {
					if r.Preview || !commitID.MatchString(r.SHA) || r.Published.Before(*raw.Merged) || (!earliest.IsZero() && !r.Published.Before(earliest)) {
						continue
					}
					if contains(p.Merge, r.SHA) {
						p.Release, earliest = r.Tag, r.Published
					}
				}
			}
		}
		d.Pulls = append(d.Pulls, p)
	}
	if err := d.checkPullTargets(); err != nil {
		return deliveryOverview{}, err
	}
	d.Synced = time.Now().UTC()
	return d, nil
}

func (d dashboard) syncGitHub(root *os.Root) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	git := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = root.Name()
		cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_NO_REPLACE_OBJECTS=1")
		return cmd
	}
	origin, err := git("remote", "get-url", "origin").Output()
	if err != nil {
		return errors.New("cannot resolve Git origin")
	}
	repo, err := githubRepository(string(origin))
	if err != nil {
		return err
	}
	data, err := collectDelivery(repo, publicGitHub(ctx, repo), func(a, b string) bool {
		return git("merge-base", "--is-ancestor", a, b).Run() == nil
	})
	if err != nil {
		return err
	}
	// Git expands an ambiguous abbreviation. Never match by branch name alone.
	for i, p := range data.Pulls {
		if !commitID.MatchString(p.Head) {
			continue
		}
		if p.State == "open" && p.Target == data.DefaultBranch {
			// Missing objects must never be treated as evidence of divergence.
			counts, err := git("rev-list", "--left-right", "--count", data.Head+"..."+p.Head).Output()
			if err != nil {
				counts = nil
			}
			data.Pulls[i].NextStep = integrationStep(string(counts))
		}
		short, err := git("rev-parse", "--verify", "--short=7", p.Head+"^{commit}").Output()
		if err == nil {
			data.Pulls[i].UniquePrefix = strings.TrimSpace(string(short))
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return dashLocked(d.dir, func() error {
		if err := dashWrite(filepath.Join(d.dir, "delivery.json"), b); err != nil {
			return err
		}
		return d.publish(time.Now().UTC())
	})
}

func (d dashboard) deliveryCache() (*deliveryOverview, error) {
	name := filepath.Join(d.dir, "delivery.json")
	info, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("invalid delivery cache")
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var overview deliveryOverview
	if err = json.Unmarshal(b, &overview); err != nil {
		return nil, err
	}
	// JSON null and empty objects decode without an error but cannot
	// identify the target used to check open pull requests.
	if overview.DefaultBranch == "" || !commitID.MatchString(overview.Head) {
		return nil, errors.New("missing cached default branch or commit")
	}
	if err := overview.checkPullTargets(); err != nil {
		return nil, err
	}
	return &overview, nil
}

func (p pullSummary) matches(branch, revision string) bool {
	if !commitID.MatchString(p.Head) || branch == "" || p.Branch != branch {
		return false
	}
	return revision == p.Head || len(p.UniquePrefix) >= 7 && strings.HasPrefix(revision, p.UniquePrefix) && strings.HasPrefix(p.Head, revision)
}

func integrationStep(counts string) string {
	fields := strings.Fields(counts)
	if len(fields) != 2 {
		return "unknown"
	}
	behind, e1 := strconv.ParseUint(fields[0], 10, 64)
	ahead, e2 := strconv.ParseUint(fields[1], 10, 64)
	switch {
	case e1 != nil || e2 != nil:
		return "unknown"
	case ahead == 0:
		return "contained"
	case behind > 0:
		return "replay"
	default:
		return "qualify"
	}
}
