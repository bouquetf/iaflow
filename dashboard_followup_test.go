package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestFollowupSeparatesTracking(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	e := dashEvent{Version: 1, RunID: "demo", EventID: "first", Type: "cycle.started", Cycle: "001", Story: "027", Revision: "head"}
	if err := d.record(e); err != nil {
		t.Fatal(err)
	}
	x := followupRequest{RunID: e.RunID, EventID: "transfer", After: e.EventID, Story: e.Story, Cycle: e.Cycle, Revision: e.Revision, NextStory: "075", NextCycle: "001", Evidence: "guide.md", Actor: "lead", Message: "Separate review"}
	send := func(r followupRequest) error { b, _ := json.Marshal(r); return d.followup(bytes.NewReader(b)) }
	bad := x
	bad.NextStory = e.Story
	if send(bad) == nil {
		t.Fatal("same story")
	}
	bad = x
	bad.After = "stale"
	if send(bad) == nil {
		t.Fatal("stale")
	}
	for range 2 {
		if err := send(x); err != nil {
			t.Fatal(err)
		}
	}
	journal, _, err := dashRead(d.dir)
	if err != nil || len(journal) != 3 {
		t.Fatal(err, len(journal))
	}
	stories, err := replayJournal(journal, len(journal))
	if err != nil || len(stories) != 2 || stories[0].Session != "completed" || stories[1].Session != "running" || stories[1].LastCI != nil || stories[1].Integration != "unknown" {
		t.Fatal(err, stories)
	}
	e.Type = "decision.requested"
	e.Story = "075"
	e.EventID = "pending"
	e.DecisionID = "choice"
	e.Question = "Review?"
	e.Options = []string{"yes", "no"}
	if err = d.record(e); err != nil {
		t.Fatal(err)
	}
	x.Story, x.NextStory, x.EventID, x.After = "075", "076", "transfer2", "pending"
	if send(x) == nil {
		t.Fatal("pending decision bypassed")
	}
}
