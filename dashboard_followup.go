package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

// Move tracking only. Delivery facts, approvals and reviews stay in their original history.
type followupRequest struct {
	RunID, EventID, Story, Cycle, Revision, After, NextStory, NextCycle, Evidence, Actor, Message string
	Result                                                                                        *dashResult
	NextMission                                                                                   *dashMission
}

func (d dashboard) followup(input io.Reader) error {
	b, err := io.ReadAll(io.LimitReader(input, 65537))
	if err != nil || len(b) > 65536 {
		return errors.New("invalid follow-up input")
	}
	var x followupRequest
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&x) != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("expected one follow-up request")
	}
	for _, v := range []string{x.RunID, x.EventID, x.Story, x.Cycle, x.Revision, x.After, x.NextStory, x.NextCycle, x.Evidence, x.Actor, x.Message} {
		if strings.TrimSpace(v) == "" || strings.TrimSpace(v) != v {
			return errors.New("missing or invalid follow-up field")
		}
	}
	if strings.EqualFold(x.NextStory, x.Story) {
		return errors.New("use a distinct story for follow-up work")
	}
	closeEvent := dashEvent{Version: 1, Type: "session.completed", EventID: x.EventID, RunID: x.RunID, Story: x.Story, Cycle: x.Cycle, Revision: x.Revision, Actor: x.Actor, Evidence: x.Evidence, CausationID: x.After, Message: x.Message + " -> #" + x.NextStory + " (" + x.NextCycle + ")"}
	start := dashEvent{Version: 1, Type: "cycle.started", EventID: x.EventID + "/followup", RunID: x.RunID, Story: x.NextStory, Cycle: x.NextCycle, Revision: x.Revision, Actor: x.Actor, Evidence: x.Evidence, CausationID: x.EventID, Message: "#" + x.Story + " -> " + x.Message}
	if x.Result != nil || x.NextMission != nil {
		if x.Result == nil || x.NextMission == nil || x.Result.Status != "transferred" ||
			x.Result.After != x.After || x.Result.Destination == nil || !x.Result.Destination.matches(start) {
			return errors.New("checked follow-up requires a transferred result matching after and the new mission start")
		}
		closeEvent.Result, start.Mission = x.Result, x.NextMission
	}
	return dashLocked(d.dir, func() error {
		err := dashAppendPair(d.dir, closeEvent, &start, func(all []dashEvent) error {
			previous := all[:len(all)-2]
			before, err := replayJournal(previous, len(previous))
			if err != nil {
				return err
			}
			current := false
			for _, s := range before {
				if s.RunID != x.RunID {
					continue
				}
				if strings.EqualFold(s.Story, x.NextStory) {
					return errors.New("follow-up story already tracked")
				}
				if s.Story == x.Story {
					current = s.Session == "running" && s.Decision == nil && s.NextCycle == "" && s.Cycle == x.Cycle && s.Revision == x.Revision && s.History[len(s.History)-1].EventID == x.After
				}
			}
			if !current {
				return errors.New("expected a current running session with no pending decision")
			}
			_, err = replayJournal(all, len(previous))
			return err
		})
		if err != nil {
			return err
		}
		return d.publish(time.Now().UTC())
	})
}
