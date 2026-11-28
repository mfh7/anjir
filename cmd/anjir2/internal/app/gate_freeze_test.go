package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// recordGateSignals returns gateSignals that append each signal to calls as
// "<signal> <target>", a group target written as -pid.
func recordGateSignals(calls *[]string) gateSignals {
	rec := func(name string, group bool) func(int) {
		return func(pid int) {
			if group {
				pid = -pid
			}
			*calls = append(*calls, fmt.Sprintf("%s %d", name, pid))
		}
	}
	return gateSignals{stopGroup: rec("STOP", true), killGroup: rec("KILL", true), stop: rec("STOP", false), kill: rec("KILL", false)}
}

// TestFreezeAndKillOrder: the gate pid and its group are stopped before the
// first listing; a child that shows up in a later listing (forked while the
// group stop landed) is stopped in its own round; the rounds end with the first
// listing that shows nothing new; then the group, each stopped descendant
// deepest first, and the gate pid are killed.
func TestFreezeAndKillOrder(t *testing.T) {
	listings := [][]proc.Proc{
		{{PID: 100, PPID: 1}, {PID: 101, PPID: 100}},
		{{PID: 100, PPID: 1}, {PID: 101, PPID: 100}, {PID: 102, PPID: 101}},
		{{PID: 100, PPID: 1}, {PID: 101, PPID: 100}, {PID: 102, PPID: 101}},
	}
	n := 0
	list := func(context.Context) ([]proc.Proc, error) {
		if n >= len(listings) {
			t.Fatalf("listing %d: the rounds did not end at the first listing with nothing new", n+1)
		}
		n++
		return listings[n-1], nil
	}
	var calls []string
	freezeAndKill(context.Background(), 100, list, recordGateSignals(&calls))
	want := []string{
		"STOP 100", "STOP -100", "STOP 101",
		"STOP -100", "STOP 102",
		"STOP -100",
		"KILL -100", "KILL 102", "KILL 101", "KILL 100",
	}
	if !slices.Equal(calls, want) {
		t.Errorf("signals = %q\nwant      %q", calls, want)
	}
	if n != 3 {
		t.Errorf("listings = %d, want 3", n)
	}
}

// TestFreezeAndKillBounds: a listing that fails ends the freeze and the kills
// still run; a tree that keeps growing stops after gateFreezeRounds listings.
func TestFreezeAndKillBounds(t *testing.T) {
	var calls []string
	failing := func(context.Context) ([]proc.Proc, error) { return nil, errors.New("ps failed") }
	freezeAndKill(context.Background(), 7, failing, recordGateSignals(&calls))
	if want := []string{"STOP 7", "STOP -7", "KILL -7", "KILL 7"}; !slices.Equal(calls, want) {
		t.Errorf("signals with a failing listing = %q, want %q", calls, want)
	}

	n := 0
	growing := func(context.Context) ([]proc.Proc, error) {
		n++
		all := []proc.Proc{{PID: 7, PPID: 1}}
		for i := 1; i <= n; i++ {
			all = append(all, proc.Proc{PID: 7 + i, PPID: 7})
		}
		return all, nil
	}
	calls = nil
	freezeAndKill(context.Background(), 7, growing, recordGateSignals(&calls))
	if n != gateFreezeRounds {
		t.Errorf("listings of a growing tree = %d, want %d", n, gateFreezeRounds)
	}
	if last := calls[len(calls)-1]; last != "KILL 7" {
		t.Errorf("last signal = %q, want KILL 7", last)
	}
}
