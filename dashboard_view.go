package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
)

//go:embed dashboard_view.html
var dashboardView []byte

func renderDashboard(s dashSnapshot) ([]byte, error) {
	// Marshal escapes HTML delimiters, including the closing script tag.
	data, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return bytes.Replace(dashboardView, []byte("SNAPSHOT_DATA"), data, 1), nil
}
