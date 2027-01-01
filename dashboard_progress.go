package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// A local, operator-owned binding only affects display. Never replay a sample as an event.
type progressBinding struct {
	Run, Story, Revision, Cycle, Event, File string
	Due                                      int64
	MaxAgeSeconds                            int
}
type progressReport struct {
	Result *struct {
		Count     int
		Last, Due int64
		Done      bool
	}
}

func readProgress(path string, value any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 16384 {
		return fmt.Errorf("invalid progress file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, value)
}

func (d dashboard) localProgress(s *dashStory, now time.Time) string {
	if s.Session != "running" || s.Decision != nil || s.Wait != nil || len(s.History) == 0 {
		return ""
	}
	var b progressBinding
	err := readProgress(filepath.Join(d.dir, "local-progress.json"), &b)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		return "invalid local progress binding"
	}
	if b.Run != s.RunID || b.Story != s.Story || b.Revision != s.Revision || b.Cycle != s.Cycle || b.Event != s.History[len(s.History)-1].EventID {
		return ""
	}
	var report progressReport
	issue := "Measurement unavailable or stale. Inspect the local worker."
	if filepath.IsAbs(b.File) && b.MaxAgeSeconds > 0 && b.MaxAgeSeconds <= 3600 && readProgress(b.File, &report) == nil && report.Result != nil {
		r := report.Result
		at := time.UnixMilli(r.Last).UTC()
		age := now.Sub(at)
		if r.Count > 0 && r.Due == b.Due && r.Due > 0 && !at.Before(s.Updated) && age >= 0 && r.Last <= r.Due+60000 {
			if r.Done && r.Last >= r.Due {
				issue = "Measurement finished. Check the follow-up report."
			} else if !r.Done && age <= time.Duration(b.MaxAgeSeconds)*time.Second && now.UnixMilli() <= b.Due+60000 {
				s.Updated = at
				s.Message += fmt.Sprintf(" [%d | %s UTC]", r.Count, at.Format("2006-01-02 15:04:05"))
				return ""
			}
		}
	}
	s.Session = "idle"
	s.Message = issue
	return issue
}
