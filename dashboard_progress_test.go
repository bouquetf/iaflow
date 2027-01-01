package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBoundLocalProgress(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	now := time.UnixMilli(1800000000000)
	s := dashStory{RunID: "run", Story: "029", Revision: "head", Cycle: "020", Session: "running", Updated: now.Add(-time.Hour), History: []dashEvent{{EventID: "start"}}}
	b := progressBinding{"run", "029", "head", "020", "start", filepath.Join(d.dir, "samples.json"), now.Add(time.Hour).UnixMilli(), 360}
	raw, _ := json.Marshal(b)
	must(t, os.WriteFile(filepath.Join(d.dir, "local-progress.json"), raw, 0600))
	for _, tc := range []struct {
		age         int
		done, valid bool
	}{{1, false, true}, {361, false, false}, {-10, false, false}, {1, true, false}} {
		r, _ := json.Marshal(map[string]any{"result": map[string]any{"count": 2, "last": now.UnixMilli() - int64(tc.age)*1000, "due": b.Due, "done": tc.done}})
		must(t, os.WriteFile(b.File, r, 0600))
		x := s
		if (d.localProgress(&x, now) == "") != tc.valid || (x.Session == "running") != tc.valid || x.Updated.After(s.Updated) != tc.valid {
			t.Fatal(tc, x)
		}
	}
	s.Revision = "other"
	if d.localProgress(&s, now) != "" || s.Session != "running" {
		t.Fatal("cross-revision progress")
	}
}
