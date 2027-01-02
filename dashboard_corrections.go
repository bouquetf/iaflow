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
	"unicode/utf8"
)

// Authority identifies a separate operator approval. The journal only records
// that reference. It cannot grant permission or initiate a correction.
type dashCorrectionRecord struct {
	EventID    string         `json:"eventId"`
	Actor      string         `json:"actor"`
	Authority  string         `json:"authority"`
	Correction dashCorrection `json:"correction"`
	Timestamp  time.Time      `json:"timestamp,omitzero"`
}

// The standard struct decoder accepts case aliases and duplicate keys.
// Neither is safe for an operator-supplied patch or its audit record.
func correctionObject(dec *json.Decoder, fields map[string]any) error {
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') {
		return errors.New("expected a correction object")
	}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		dst := fields[name]
		if err != nil || !ok || dst == nil {
			return errors.New("unknown or duplicate correction field")
		}
		if nested, ok := dst.(map[string]any); ok {
			if err := correctionObject(dec, nested); err != nil {
				return err
			}
		} else if err := dec.Decode(&dst); err != nil || dst == nil {
			return errors.New("invalid correction field")
		}
		delete(fields, name)
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') {
		return errors.New("incomplete correction object")
	}
	return nil
}

// Reserve 8 KiB for five 256-byte fields (event ID, actor, authority,
// previous and undo), including worst-case JSON escaping and field names.
func fitsCorrection(c dashCorrection) bool {
	c.Previous, c.Undo = "", ""
	data, err := json.Marshal(c)
	return err == nil && len(data) <= 56*1024
}

func decodeCorrection(data []byte, stored bool) (dashCorrectionRecord, error) {
	var r dashCorrectionRecord
	c := &r.Correction
	fields := map[string]any{
		"eventId": &r.EventID, "actor": &r.Actor, "authority": &r.Authority,
		"correction": map[string]any{
			"kind": &c.Kind, "runId": &c.RunID, "story": &c.Story, "cycle": &c.Cycle,
			"revision": &c.Revision, "after": &c.After, "previous": &c.Previous,
			"dependency": &c.Dependency, "targetRun": &c.TargetRun, "targetCycle": &c.TargetCycle,
			"targetRevision": &c.TargetRevision, "targetAfter": &c.TargetAfter, "source": &c.Source,
			"completed": &c.Completed, "planned": &c.Planned, "undo": &c.Undo,
		},
	}
	if stored {
		fields["timestamp"] = &r.Timestamp
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := correctionObject(dec, fields); err != nil {
		return r, err
	}
	if !utf8.Valid(data) || dec.Decode(new(any)) != io.EOF {
		return r, errors.New("expected exactly one correction")
	}
	for _, v := range []string{r.EventID, r.Actor, r.Authority, c.RunID, c.Story, c.Cycle, c.Revision, c.After} {
		if strings.TrimSpace(v) == "" {
			return r, errors.New("provide an event ID, actor, external authority reference and a complete checkpoint")
		}
	}
	if stored && r.Timestamp.IsZero() {
		return r, errors.New("missing correction timestamp")
	}
	if len(r.EventID) > 256 || len(r.Actor) > 256 || len(r.Authority) > 256 || !fitsCorrection(*c) {
		return r, errors.New("oversized correction or reference; reserve space for compensation")
	}
	switch c.Kind {
	case "balance":
		if strings.TrimSpace(c.Source) == "" || c.Planned <= 0 || c.Completed != c.Planned ||
			c.Dependency != "" || c.TargetRun != "" || c.TargetCycle != "" || c.TargetRevision != "" || c.TargetAfter != "" {
			return r, errors.New("invalid balance correction")
		}
	case "link":
		if c.Dependency == "" || c.TargetRun == "" || c.TargetCycle == "" || c.TargetRevision == "" || c.TargetAfter == "" ||
			c.Source != "" || c.Completed != 0 || c.Planned != 0 {
			return r, errors.New("missing dependency checkpoint")
		}
	default:
		return r, errors.New("unknown correction kind")
	}
	return r, nil
}

func (d dashboard) readCorrections() ([]dashCorrectionRecord, error) {
	records, _, err := loadCorrections(filepath.Join(d.dir, "corrections.jsonl"))
	return records, err
}

// Keep the exact committed prefix for appends. An interrupted or damaged
// sidecar requires inspection before making more changes.
func loadCorrections(path string) ([]dashCorrectionRecord, []byte, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil, errors.New("unsafe correction journal")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var records []dashCorrectionRecord
	previous := map[reconciliationKey]string{}
	seen := map[string]bool{}
	active := map[dashCorrection]string{}
	for rest := data; len(rest) > 0; {
		line, tail, ok := bytes.Cut(rest, []byte{'\n'})
		if !ok {
			return nil, nil, errors.New("incomplete correction journal")
		}
		r, err := decodeCorrection(line, true)
		c := r.Correction
		key := reconciliationKey{c.RunID, c.Story}
		if err != nil || seen[r.EventID] || c.Previous != previous[key] {
			return nil, nil, fmt.Errorf("invalid correction record %d", len(records)+1)
		}
		undo := c.Undo
		c.Previous, c.Undo = "", ""
		if active[c] != undo {
			return nil, nil, fmt.Errorf("duplicate correction or invalid compensation record %d", len(records)+1)
		}
		if undo == "" {
			active[c] = r.EventID
		} else {
			delete(active, c)
		}
		seen[r.EventID], previous[key] = true, r.EventID
		records = append(records, r)
		rest = tail
	}
	return records, data, nil
}

func (d dashboard) applyCorrection(input io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(input, 65537))
	if err != nil || len(data) > 65536 {
		return errors.New("invalid correction input or larger than 64 KiB")
	}
	next, err := decodeCorrection(data, false)
	if err != nil {
		return err
	}
	return dashLocked(d.dir, func() error {
		path := filepath.Join(d.dir, "corrections.jsonl")
		records, prefix, err := loadCorrections(path)
		if err != nil {
			return err
		}
		for _, old := range records {
			if old.EventID == next.EventID {
				old.Timestamp = time.Time{}
				if old == next {
					return nil
				}
				return errors.New("conflicting correction event ID")
			}
		}
		if err := d.validateCorrection(next.Correction, records); err != nil {
			return err
		}
		next.Timestamp = time.Now().UTC()
		line, err := json.Marshal(next)
		if err != nil {
			return err
		}
		return dashWrite(path, append(append(prefix, line...), '\n'))
	})
}
