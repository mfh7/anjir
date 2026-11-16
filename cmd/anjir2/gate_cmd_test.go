package main

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestGateLsJSON: `gate ls --json` prints sha, status, start and duration for
// every row, newest last.
func TestGateLsJSON(t *testing.T) {
	start := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	rows := []ledger.Gate{
		{ID: 1, SHA: "aaaaaaa111111111111111111111111111111111", Status: ledger.GatePass, StartedAt: start, EndedAt: start.Add(4*time.Minute + 12*time.Second)},
		{ID: 2, SHA: "bbbbbbb222222222222222222222222222222222", Status: ledger.GateFail, StartedAt: start.Add(time.Hour), EndedAt: start.Add(time.Hour + 30*time.Second)},
	}
	d := gateDeps{
		repo: func() (string, error) { return "repo", nil },
		list: func(string) ([]ledger.Gate, error) { return rows, nil },
	}
	var out bytes.Buffer
	if err := runGateLs([]string{"--json"}, &out, d); err != nil {
		t.Fatalf("runGateLs: %v", err)
	}
	var got []gateJSON
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("parse JSON %q: %v", out.String(), err)
	}
	if len(got) != 2 {
		t.Fatalf("rows = %+v, want two", got)
	}
	if got[0].SHA != rows[0].SHA || got[0].Status != ledger.GatePass || !got[0].Start.Equal(start) || got[0].DurationSeconds != 252 {
		t.Errorf("first row = %+v, want the pass with its duration", got[0])
	}
	if got[1].SHA != rows[1].SHA || got[1].Status != ledger.GateFail || got[1].DurationSeconds != 30 {
		t.Errorf("second row = %+v, want the fail with its duration", got[1])
	}
}
