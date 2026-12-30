package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

func TestDashboardView(t *testing.T) {
	for _, n := range []int{0, 1, 4} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			attack := "</script><img src=x onerror=alert(1)>"
			s := dashSnapshot{Language: "fr", Warnings: []string{attack}}
			for i := 0; i < n; i++ {
				s.Stories = append(s.Stories, dashStory{Story: fmt.Sprint(i), Message: attack, Decision: &dashEvent{Question: attack, Options: []string{"test"}}})
			}
			page, err := renderDashboard(s)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(page, []byte(attack)) {
				t.Fatal("unescaped event")
			}
			_, tail, ok := bytes.Cut(page, []byte(`<script type="application/json" id="snapshot">`))
			data, _, closed := bytes.Cut(tail, []byte("</script>"))
			want, err := json.Marshal(s)
			if err != nil || !ok || !closed || !bytes.Equal(data, want) {
				t.Fatal("snapshot differs from CLI")
			}
		})
	}
}
