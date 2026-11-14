package main

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

var hostileArgs = []string{"run", "--tier", "reviewed", "--test-cmd", "cd frontend && pnpm build",
	"Frontend part\nuse vite, `tally`, $(python3) \"quotes\" 'single' é世界"}

func TestHideRunArgsReplacesTheCommandLineAndKeepsTheArguments(t *testing.T) {
	var gotExe string
	var gotArgv, gotEnv []string
	err := hideRunArgs(hostileArgs, "/bin/anjir2", []string{"A=1"}, func(exe string, argv, env []string) error {
		gotExe, gotArgv, gotEnv = exe, argv, env
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotExe != "/bin/anjir2" || !reflect.DeepEqual(gotArgv, []string{"anjir2", "run"}) {
		t.Fatalf("exec %q %q, want the short command line [anjir2 run]", gotExe, gotArgv)
	}
	for _, w := range []string{"vite", "tally", "pnpm", "python"} {
		if strings.Contains(strings.Join(gotArgv, " "), w) {
			t.Errorf("the new command line contains %q, so pkill -f %s would still hit it", w, w)
		}
	}
	var stored string
	for _, e := range gotEnv {
		if v, ok := strings.CutPrefix(e, hiddenArgsEnv+"="); ok {
			stored = v
		}
	}
	dec, err := decodeArgs(stored)
	if err != nil || !reflect.DeepEqual(dec, hostileArgs) {
		t.Fatalf("stored arguments decode to %q, %v; want %q", dec, err, hostileArgs)
	}
	if gotEnv[0] != "A=1" {
		t.Errorf("the existing environment was not kept: %q", gotEnv)
	}
}

func TestHideRunArgsLeavesOtherCommandsAlone(t *testing.T) {
	for _, args := range [][]string{nil, {"run"}, {"show", "T-1"}, {"report", "T-1", "-"}, {"ls"}} {
		called := false
		if err := hideRunArgs(args, "/x", nil, func(string, []string, []string) error { called = true; return nil }); err != nil || called {
			t.Errorf("%q: called=%v err=%v, want the process left alone", args, called, err)
		}
	}
}

// TestHideRunArgsScrubsResumeToo: a resume's command line holds only the task
// id, and even that is scrubbed, so a process-name match cannot hit it.
func TestHideRunArgsScrubsResumeToo(t *testing.T) {
	var gotArgv []string
	err := hideRunArgs([]string{"resume", "T-70", "--no-notify"}, "/bin/anjir2", nil, func(_ string, argv, _ []string) error {
		gotArgv = argv
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotArgv, []string{"anjir2", "resume"}) {
		t.Fatalf("argv = %q, want [anjir2 resume]", gotArgv)
	}
}

func TestHideRunArgsReportsAFailedExec(t *testing.T) {
	boom := errors.New("exec failed")
	if err := hideRunArgs(hostileArgs, "/x", nil, func(string, []string, []string) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the exec error", err)
	}
}

func TestRestoreHiddenArgsReturnsTheStoredArgumentsOnce(t *testing.T) {
	t.Setenv(hiddenArgsEnv, encodeArgs(hostileArgs))
	got, ok := restoreHiddenArgs([]string{"run"})
	if !ok || !reflect.DeepEqual(got, hostileArgs) {
		t.Fatalf("restored %q, %v; want %q", got, ok, hostileArgs)
	}
	if v, set := os.LookupEnv(hiddenArgsEnv); set && v != "" {
		t.Errorf("the variable is still set after restoring (%q): agents would inherit it", v)
	}
	again, ok := restoreHiddenArgs([]string{"run"})
	if ok || !reflect.DeepEqual(again, []string{"run"}) {
		t.Errorf("a second restore returned %q, %v; want the arguments unchanged", again, ok)
	}
}

func TestRestoreHiddenArgsIgnoresGarbage(t *testing.T) {
	t.Setenv(hiddenArgsEnv, "not json")
	got, ok := restoreHiddenArgs([]string{"run", "x"})
	if ok || !reflect.DeepEqual(got, []string{"run", "x"}) {
		t.Fatalf("got %q, %v; want the original arguments", got, ok)
	}
}
