package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type dashboardConfig struct {
	Enabled       bool  `yaml:"enabled"`
	AutoStart     bool  `yaml:"autoStart,omitempty"`
	AutoOpen      bool  `yaml:"autoOpen,omitempty"`
	Refresh       int   `yaml:"refreshSeconds,omitempty"`
	Health        int   `yaml:"healthCheckSeconds,omitempty"`
	Idle          int   `yaml:"inactivityMinutes,omitempty"`
	Notifications *bool `yaml:"notifications,omitempty"`
}

func (c dashboardConfig) validate() error {
	if c.Refresh < 0 || c.Refresh > 3600 || c.Health < 0 || c.Health > 86400 || c.Idle < 0 || c.Idle > 525600 {
		return errors.New("invalid dashboard interval")
	}
	return nil
}

type dashboard struct {
	dashboardConfig
	dir, language, defaultBranch string
}

func dashboardCommand(root *os.Root, args []string, input io.Reader) error {
	c, err := projectSettings(root, true)
	if err != nil {
		return err
	}
	d := dashboard{language: "en", dashboardConfig: dashboardConfig{Enabled: true}}
	if c != nil {
		d.language = c.Project.Language
		d.defaultBranch = c.Project.Branch
		if c.Dashboard != nil {
			d.dashboardConfig = *c.Dashboard
		}
	}
	cmd := strings.Join(args, " ")
	if cmd == "capabilities" {
		return json.NewEncoder(os.Stdout).Encode(map[string]bool{"checkedMissionV1": d.Enabled, "taskInventoryV1": d.Enabled, "reconciliationV1": d.Enabled})
	}
	if !d.Enabled && cmd != "stop" {
		if cmd == "complete" || strings.HasPrefix(cmd, "reconcile") {
			return errors.New("dashboard disabled; no result recorded")
		}
		if cmd == "status --json" {
			return json.NewEncoder(os.Stdout).Encode(dashSnapshot{Disabled: true})
		}
		fmt.Println("Dashboard disabled")
		return nil
	}
	if d.Refresh == 0 {
		d.Refresh = 5
	}
	if d.Health == 0 {
		d.Health = 300
	}
	if d.Idle == 0 {
		d.Idle = 15
	}
	d.dir, err = dashDir(root)
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "report" {
		return d.report(args[1:], os.Stdout)
	}
	switch cmd {
	case "reconcile":
		return d.previewReconciliation(os.Stdout)
	case "reconcile --apply":
		if err := d.applyCorrection(input); err != nil {
			return err
		}
		return dashLocked(d.dir, func() error { return d.publish(time.Now().UTC()) })
	case "status", "status --json":
		s, err := d.snapshot(time.Now().UTC())
		if err != nil {
			return err
		}
		if cmd == "status --json" {
			return json.NewEncoder(os.Stdout).Encode(s)
		}
		if w := s.Workspace; w != nil {
			fmt.Printf("Workspace: checked=%t target=%s uncommitted=%d pending=%v\n", w.Checked, w.Target, w.Uncommitted, w.Pending)
		}
		if v := s.Delivery; v != nil {
			fmt.Printf("%s · %s @ %s · GitHub %s\n", v.Repository, v.DefaultBranch, v.Head, v.Synced)
			for _, p := range v.Pulls {
				fmt.Printf("PR #%d %s -> %s (%s), integration %s, release %s\n", p.Number, p.Branch, p.Target, p.State, p.Integration, p.Release)
			}
			for _, r := range v.Releases {
				fmt.Printf("Release %s · preview %t · %s\n", r.Tag, r.Preview, r.Published)
			}
		}
		for _, x := range s.Stories {
			if x.Mission != nil || x.BalanceWarning != "" {
				fmt.Println(x.RunID, x.Story, "mission tracking")
				x.writeMission(os.Stdout)
			}
			if x.PullRequest != "" || x.Release != "" || x.TargetBranch != "" || x.MergeCommit != "" || x.Environment != "" {
				fmt.Println(x.Story, x.PullRequest, x.TargetBranch, x.MergeCommit, x.Release, x.Environment)
			}
			fmt.Printf("%s/%s cycle %s: %s (%s), verdict %s, CI %s, integration %s, deployment %s\n", x.RunID, x.Story, x.Cycle, x.Phase, x.Session, x.Verdict, x.CI, x.Integration, x.Deployment)
		}
		for _, x := range s.Stories {
			fmt.Println(x.RunID, x.Story, "candidate", x.Revision, "local", observed(x.LocalSHA), "published", observed(x.RemoteSHA), "target", observed(x.TargetSHA))
			if x.LastCI != nil {
				fmt.Println("last CI", x.LastCI.CI, x.LastCI.Revision, x.LastCI.Base, x.CIFreshness)
			}
			if x.CIAction != "" {
				fmt.Println("CI action", x.CIAction)
			}
			if x.Wait != nil {
				fmt.Println(x.Wait.Phase, x.Wait.Actor, x.Wait.Message, x.Wait.Evidence)
			}
			if x.Review != nil {
				fmt.Println(x.RunID, x.Story, "review", x.Review.Status, x.Review.Trigger, x.Review.Verdict, x.Review.Summary, x.Review.Evidence)
			}
			if x.Decision != nil {
				fmt.Println(x.RunID, x.Story, x.Decision.DecisionGroup, x.Decision.Question, x.Decision.Options)
			}
		}
		for _, line := range append(s.Warnings, s.Alerts...) {
			fmt.Println(line)
		}
	case "sync github":
		return d.syncGitHub(root)
	case "watch":
		return d.watch()
	case "stop":
		return d.stop()
	case "followup":
		return d.followup(input)
	case "record", "complete":
		b, err := io.ReadAll(io.LimitReader(input, 65537))
		if err != nil {
			return err
		}
		if len(b) > 65536 {
			return errors.New("dashboard event exceeds 64 KiB")
		}
		var e dashEvent
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&e); err != nil {
			return err
		}
		if dec.Decode(new(any)) != io.EOF {
			return errors.New("expected exactly one dashboard event")
		}
		if cmd == "complete" && (e.Type != "session.completed" || e.Result == nil) {
			return errors.New("complete requires a session.completed event with result")
		}
		if e.Result != nil || e.Inventory != nil {
			var top map[string]json.RawMessage
			if err := json.Unmarshal(b, &top); err != nil {
				return err
			}
			for key, raw := range top {
				if strings.EqualFold(key, "completed") || strings.EqualFold(key, "planned") {
					if e.Result != nil {
						return errors.New("put checked final counts inside result only")
					}
					done, total := e.Inventory.counts()
					expected := total
					if strings.EqualFold(key, "completed") {
						expected = done
					}
					var count *int
					if json.Unmarshal(raw, &count) != nil || count == nil || *count != expected {
						return errors.New("count conflicts with task inventory")
					}
				}
			}
		}
		return d.record(e)
	case "", "rebuild":
		return dashLocked(d.dir, func() error { return d.publish(time.Now().UTC()) })
	default:
		return errors.New("usage: iaflow dashboard [capabilities|status [--json]|reconcile [--apply]|report [--run ID] [--story ID]|record|complete|followup|sync github|watch|stop|rebuild]")
	}
	return nil
}

func (d dashboard) snapshot(now time.Time) (dashSnapshot, error) {
	events, warnings, err := dashRead(d.dir)
	if err != nil {
		return dashSnapshot{}, err
	}
	stories, err := replayJournal(events, len(events))
	if err != nil {
		return dashSnapshot{}, err
	}
	summary, err := d.reconcile(stories)
	if err != nil {
		// A damaged correction log must not hide live decisions or cause
		// normal journal writes to fail after commit.
		warnings = append(warnings, "Corrections unavailable. Showing original journal observations.")
		summary = reconcileStories(stories, nil)
		summary.Proposals = nil
	}
	mon, err := d.monitor()
	if err != nil {
		return dashSnapshot{}, err
	}
	s := dashSnapshot{Notifications: d.Notifications == nil || *d.Notifications, Stories: stories, Warnings: warnings, Generated: now, Heartbeat: mon.At, Language: d.language, RefreshSeconds: d.Refresh, HealthCheckSeconds: d.Health}
	s.Reconciliation = &summary
	s.loadStoryDetails(d.dir)
	s.Delivery, err = d.deliveryCache()
	if err != nil {
		s.UnavailableSources = append(s.UnavailableSources, "delivery.json")
		s.Warnings = append(s.Warnings, "Delivery snapshot unavailable. Run dashboard sync github.")
	}
	for i := range s.Stories {
		x := &s.Stories[i]
		if s.Delivery != nil {
			for _, p := range s.Delivery.Pulls {
				if p.matches(x.Branch, x.Revision) {
					x.GitHubPulls = append(x.GitHubPulls, p.Number)
				}
			}
		}
		if warning := d.localProgress(x, now); warning != "" {
			s.Alerts = append(s.Alerts, x.RunID+"/"+x.Story+": "+warning)
		}
		if x.Session == "running" && x.Wait == nil && now.Sub(x.Updated) >= time.Duration(d.Idle)*time.Minute {
			x.Session = "idle"
		}

		switch x.Session {
		case "failed", "stopped", "idle", "launch failed":
			s.Alerts = append(s.Alerts, x.RunID+"/"+x.Story+": "+x.Session)
		}
		for j := len(x.History) - 1; j >= 0; j-- {
			ev := x.History[j]
			if ev.Type == "report.available" && ev.Cycle == x.Cycle && ev.Revision == x.Revision && ev.Evidence == x.Evidence {
				if x.Decision == nil || x.Decision.CausationID != ev.EventID {
					s.Alerts = append(s.Alerts, x.RunID+"/"+x.Story+": "+ev.Evidence)
				}
				break
			}
		}
	}
	branch := d.defaultBranch
	if branch == "" && s.Delivery != nil {
		branch = s.Delivery.DefaultBranch
	}
	s.checkInclusions(d.dir, branch)
	if filepath.Base(filepath.Dir(d.dir)) == "iaflow" {
		var pulls []pullSummary
		if s.Delivery != nil {
			pulls = s.Delivery.Pulls
		}
		s.Workspace = inspectWorkspace(filepath.Dir(filepath.Dir(d.dir)), branch, pulls...)
	}
	if warning := stalledWorkflow(s.Stories, d.language); warning != "" {
		s.Warnings = append(s.Warnings, warning)
	}
	return s, nil
}

// A wait can outlive a session. Surface it without inventing a human decision.
func stalledWorkflow(stories []dashStory, language string) string {
	var waiting []string
	for _, story := range stories {
		if story.Decision != nil || (story.Session == "running" && story.Wait == nil) {
			return ""
		}
		if story.Wait != nil {
			waiting = append(waiting, story.RunID+"/"+story.Story)
		}
	}
	if len(waiting) == 0 {
		return ""
	}
	if language == "fr" {
		return "Aucune activité ni décision en cours. Vérifier les PR, la CI, le responsable et la condition de reprise des attentes suivantes — " + strings.Join(waiting, ", ")
	}
	return "No running stories or pending decisions. Check PRs, CI, ownership and resume conditions for these waits — " + strings.Join(waiting, ", ")
}

func (d dashboard) publish(now time.Time) error {
	s, err := d.snapshot(now)
	if err != nil {
		return err
	}
	html, err := renderDashboard(s)
	if err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err = dashWrite(filepath.Join(d.dir, "snapshot.js"), []byte("window.iaflowUpdate("+string(data)+");")); err != nil {
		return err
	}
	path := filepath.Join(d.dir, "index.html")
	if err = dashWrite(path, html); err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func (d dashboard) record(e dashEvent) error {
	var first bool
	err := dashLocked(d.dir, func() error {
		follow := d.handoff(e)
		err := dashAppendPair(d.dir, e, follow, func(all []dashEvent) error {
			committed := len(all) - 1
			if follow != nil {
				committed--
			}
			stories, err := replayJournal(all, committed)
			// Check new requests on admission without breaking historical v1 logs.
			if err == nil && e.Type == "decision.requested" && e.CausationID != "" {
				for _, story := range stories {
					if story.RunID == e.RunID && story.Story == e.Story {
						err = story.checkReportLink(e.CausationID)
						break
					}
				}
			}
			first = e.Type == "cycle.started"
			for _, prev := range all[:len(all)-1] {
				if prev.RunID == e.RunID {
					first = false
				}
			}
			return err
		})
		if err != nil {
			return err
		}
		return d.publish(time.Now().UTC())
	})
	if err != nil || !first {
		return err
	}
	return d.start()
}
