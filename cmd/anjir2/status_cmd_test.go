package main

import (
	"strings"
	"testing"
)

func TestStatusRejectsArguments(t *testing.T) {
	if err := cmdStatus(nil, []string{"x"}); err == nil || !strings.Contains(err.Error(), usageStatus) {
		t.Errorf("cmdStatus with an argument = %v", err)
	}
	if _, ok := commands["status"]; !ok {
		t.Error("status is not a registered command")
	}
	if !strings.Contains(usage, "\n  status ") || !strings.Contains(usage, "seat.<writer seat>.model.<one-shot|reviewed|spec>") {
		t.Error("usage text lacks status or the tier key")
	}
	if !strings.Contains(usage, "status [--seat manager|architect]") {
		t.Error("usage text lacks the --seat form")
	}
}

// TestStatusSeatArguments: no argument and --seat manager are the manager seat;
// --seat architect is the architect; every other form is refused with the usage
// line.
func TestStatusSeatArguments(t *testing.T) {
	ok := []struct {
		args []string
		want string
	}{
		{nil, "manager"},
		{[]string{"--seat", "manager"}, "manager"},
		{[]string{"--seat", "architect"}, "architect"},
	}
	for _, c := range ok {
		got, err := statusSeat(c.args)
		if err != nil || got != c.want {
			t.Errorf("statusSeat(%q) = %q, %v; want %q", c.args, got, err, c.want)
		}
	}
	refused := [][]string{
		{"--seat", "code-writer"},
		{"--seat"},
		{"--seat", "architect", "x"},
		{"--seat", "architect", "--seat", "manager"},
		{"--seat=architect"},
		{"x"},
	}
	for _, args := range refused {
		if got, err := statusSeat(args); err == nil || err.Error() != usageStatus {
			t.Errorf("statusSeat(%q) = %q, %v; want usage refusal", args, got, err)
		}
	}
}
