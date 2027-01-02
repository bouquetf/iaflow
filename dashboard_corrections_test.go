package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func correctionFixture() dashCorrectionRecord {
	return dashCorrectionRecord{
		EventID: "repair", Actor: "operator", Authority: "approval-14",
		Correction: dashCorrection{
			Kind: "balance", RunID: "run", Story: "work", Cycle: "1",
			Revision: "head", After: "end", Source: "tasks", Completed: 2, Planned: 2,
		},
	}
}

func correctionJSON(t *testing.T, r dashCorrectionRecord) string {
	t.Helper()
	line, err := json.Marshal(r)
	must(t, err)
	return string(line) + "\n"
}

func TestCorrectionStoreInput(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	d := dashboard{dir: dir}
	valid := correctionJSON(t, correctionFixture())
	if _, err := decodeCorrection([]byte(valid), false); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		"", "{}", valid + "{}", valid + strings.Repeat(" ", 65537-len(valid)),
		strings.Replace(valid, `"approval-14"`, `" "`, 1),
		strings.Replace(valid, `"operator"`, `null`, 1),
		strings.Replace(valid, `"repair"`, `""`, 1),
		strings.Replace(valid, "{", `{"timestamp":null,`, 1),
		strings.Replace(valid, "{", `{"actor":"duplicate",`, 1),
		strings.Replace(valid, "{", `{"override":true,`, 1),
		strings.Replace(valid, `"correction":{`, `"correction":{"override":true,`, 1),
		strings.Replace(valid, `"correction":{`, `"correction":{"kind":"link",`, 1),
		strings.Replace(valid, `"correction":{`, `"correction":{"undo":null,`, 1),
		strings.Replace(valid, `"after"`, `"After"`, 1),
	} {
		if d.applyCorrection(strings.NewReader(invalid)) == nil {
			t.Fatal("accepted invalid correction input")
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("invalid input created dashboard state")
	}
}

func TestCorrectionStoreReplay(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	path := filepath.Join(d.dir, "corrections.jsonl")
	records, err := d.readCorrections()
	must(t, err)
	if len(records) != 0 {
		t.Fatal(records)
	}
	r := correctionFixture()
	request := correctionJSON(t, r)
	r.Timestamp = time.Now().UTC()
	other := r
	other.EventID, other.Correction.RunID = "independent", "another"
	undo := r
	undo.EventID, undo.Correction.Previous, undo.Correction.Undo = "undo", r.EventID, r.EventID
	original := correctionJSON(t, r)
	prefix := original + correctionJSON(t, other) + correctionJSON(t, undo)
	must(t, os.WriteFile(path, []byte(prefix), 0600))
	// A lost acknowledgement must not cause another effect, even after undo.
	must(t, d.applyCorrection(strings.NewReader(request)))
	if err := d.applyCorrection(strings.NewReader(strings.Replace(request, "approval-14", "different", 1))); err == nil {
		t.Fatal("conflicting retry accepted")
	}
	records, err = d.readCorrections()
	must(t, err)
	if len(records) != 3 || records[0] != r || records[1] != other || records[2] != undo {
		t.Fatal("retry changed history")
	}
	check := func(want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		must(t, err)
		if !bytes.Equal(got, []byte(want)) {
			t.Fatal("correction journal was rewritten")
		}
	}
	check(prefix)
	bad := undo
	bad.Correction.Source = "other"
	duplicate := r
	duplicate.EventID, duplicate.Correction.Previous = "duplicate", r.EventID
	twice := undo
	twice.EventID, twice.Correction.Previous = "twice", undo.EventID
	stale := r
	stale.EventID, stale.Correction.Cycle = "stale", "2"
	for _, damaged := range []string{
		request, original + "{", original + "{}\n", original + original,
		original + correctionJSON(t, bad), prefix + correctionJSON(t, twice),
		original + correctionJSON(t, duplicate),
		prefix + correctionJSON(t, stale),
	} {
		must(t, os.WriteFile(path, []byte(damaged), 0600))
		if _, err := d.readCorrections(); err == nil {
			t.Fatal("accepted damaged journal")
		}
		if d.applyCorrection(strings.NewReader(request)) == nil {
			t.Fatal("applied against damaged journal")
		}
		check(damaged)
	}
}

func TestCorrectionStoreUnsafePath(t *testing.T) {
	d := dashboard{dir: t.TempDir()}
	path := filepath.Join(d.dir, "corrections.jsonl")
	must(t, os.Mkdir(path, 0700))
	if _, err := d.readCorrections(); err == nil {
		t.Fatal("accepted non-regular journal")
	}
	d.dir = t.TempDir()
	target := filepath.Join(t.TempDir(), "target")
	must(t, os.WriteFile(target, nil, 0600))
	if err := os.Symlink(target, filepath.Join(d.dir, "corrections.jsonl")); err != nil {
		t.Skip(err)
	}
	if _, err := d.readCorrections(); err == nil {
		t.Fatal("accepted symlink")
	}
}
