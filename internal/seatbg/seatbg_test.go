package seatbg

import (
	"testing"
	"time"
)

func TestWaiting(t *testing.T) {
	now := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	tests := []struct {
		name, state, bg string
		want            bool
	}{
		{"idle fresh", "idle", at(-10 * time.Second), true},
		{"done fresh", "done", at(-60 * time.Second), true},
		{"idle old", "idle", at(-61 * time.Second), false},
		{"skew ahead within bound", "idle", at(60 * time.Second), true},
		{"skew ahead too far", "idle", at(61 * time.Second), false},
		{"working", "working", at(0), false},
		{"blocked", "blocked", at(0), false},
		{"empty", "idle", "", false},
		{"garbage", "idle", "soon", false},
	}
	for _, tc := range tests {
		if got := Waiting(tc.state, tc.bg, now); got != tc.want {
			t.Errorf("%s: Waiting(%q, %q) = %v, want %v", tc.name, tc.state, tc.bg, got, tc.want)
		}
	}
}

func TestKeys(t *testing.T) {
	if got := Key("m"); got != "seat.m.background" {
		t.Errorf("Key = %q", got)
	}
	if got := WhatKey("m"); got != "seat.m.background-what" {
		t.Errorf("WhatKey = %q", got)
	}
}
