package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
)

// TestStopWakeQueuedStaleAfterLastLand pins the queued STOPWAKE wake drop
// rule: the real tagged wake is stale once no active task remains or the
// manager seat is in a provider hold, and the 32-rune prefix is exact.
func TestStopWakeQueuedStaleAfterLastLand(t *testing.T) {
	repo := staleRepo(t, "repo-b")
	main, err := mainWorktree(repo)
	if err != nil {
		t.Fatalf("mainWorktree: %v", err)
	}
	tag := sharedTag(main)
	wake := tag + watchdog.ManagerWakeText

	tests := []struct {
		name   string
		tasks  []string
		apiErr string
		text   string
		want   bool
	}{
		{"tagged wake after the last ticket landed", nil, "", wake, true},
		{"tagged wake while a task is open", []string{"open"}, "", wake, false},
		{"tagged wake while a task is working", []string{"working"}, "", wake, false},
		{"tagged wake while a task is in review", []string{"review"}, "", wake, false},
		{"tagged wake while a task is ready", []string{"ready"}, "", wake, false},
		{"tagged wake with only finished tasks", []string{"done", "stopped", "closed"}, "", wake, true},
		{"tagged wake during a manager provider hold", []string{"working"}, "rate limited", wake, true},
		{"untagged wake after the last ticket landed", nil, "", watchdog.ManagerWakeText, true},
		{"tagged wake of another repository", nil, "", "[repo-c] " + watchdog.ManagerWakeText, false},
		{"free text", nil, "", "please look at the build", false},
		{"stop notice is not a wake", []string{"closed"}, "", tag + "anjir2: T-1 stopped: gone", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := boardTestLedger(t)
			for _, st := range tt.tasks {
				staleTask(t, l, st)
			}
			if tt.apiErr != "" {
				if err := l.SetSetting("seat.manager.api-error", tt.apiErr); err != nil {
					t.Fatalf("set api-error: %v", err)
				}
			}
			stale := staleStopWakeNotice(l, repo, "manager")
			if got := stale(tt.text); got != tt.want {
				t.Errorf("stale(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}

	t.Run("match uses exactly the first 32 runes", func(t *testing.T) {
		l := boardTestLedger(t)
		runes := []rune(watchdog.ManagerWakeText)
		stale := staleStopWakeNotice(l, repo, "manager")
		if got := stale(tag + string(runes[:31])); got {
			t.Errorf("stale(31-rune prefix) = true, want false: the match is the first 32 runes of ManagerWakeText")
		}
		if got := stale(tag + string(runes[:32])); !got {
			t.Errorf("stale(32-rune prefix) = false, want true: 32 runes match and the repository has no active task")
		}
	})

	t.Run("read failure is not stale", func(t *testing.T) {
		l := boardTestLedger(t)
		if err := l.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if got := staleStopWakeNotice(l, repo, "manager")(wake); got {
			t.Errorf("stale with a closed ledger = true, want false: a read failure delivers as before")
		}
	})
}

// TestWatchdogLoopWiresStopWake proves watchdogLoop arms the STOPWAKE rule
// with the project's manager_wake_after_minutes and manager_wake_retries: an
// observer tick with a fake idle manager pane and an active task reports the
// config values as the wake facts.
func TestWatchdogLoopWiresStopWake(t *testing.T) {
	for _, tc := range []struct {
		name    string
		extra   string
		after   int
		retries int
	}{
		{"config defaults", "", 20, 2},
		{"project values", "manager_wake_after_minutes = 25\nmanager_wake_retries = 3\n", 25, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
				t.Fatal(err)
			}
			content := "test_cmd = \"true\"\n" + tc.extra
			if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			p, err := config.Load(repo)
			if err != nil {
				t.Fatalf("config.Load: %v", err)
			}
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatalf("ledgerFor: %v", err)
			}
			defer l.Close()
			if err := l.SetSetting(managerPaneKey, "m1"); err != nil {
				t.Fatal(err)
			}
			staleTask(t, l, "working")
			runner := &seatPaneRunner{dirs: map[string]string{"m1": repo}, status: map[string]string{"m1": "idle"}}
			lp := New(Opts{Herdr: runner}).watchdogLoop(l, repo, p, WatchdogOpts{})
			res, err := lp.Observer.Tick(context.Background())
			if err != nil {
				t.Fatalf("observer Tick: %v", err)
			}
			want := time.Duration(tc.after) * time.Minute
			if res.Input.ManagerWakeAfter != want || res.Input.ManagerWakeRetries != tc.retries {
				t.Fatalf("wake facts = %v/%d, want %v/%d (warnings %v)", res.Input.ManagerWakeAfter, res.Input.ManagerWakeRetries, want, tc.retries, res.Warnings)
			}
		})
	}
}
