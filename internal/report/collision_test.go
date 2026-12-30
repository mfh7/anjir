package report

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// collisionStamp is the fixed clock of the collision tests: every Write in
// such a test takes this one nanosecond, so the second write must collide.
const collisionStamp int64 = 1_700_000_000_000_000_000

// forceClock replaces the clock of Write with a fixed value until the test ends.
func forceClock(t *testing.T, stamp int64) {
	t.Helper()
	old := nowNano
	nowNano = func() int64 { return stamp }
	t.Cleanup(func() { nowNano = old })
}

// TestWriteNameCollisionMovesStampOn forces two writes to share one clock
// value. The second write must move on by exactly one nanosecond, so both
// reports exist and the newer one is consumed first.
func TestWriteNameCollisionMovesStampOn(t *testing.T) {
	cases := []struct {
		name string
		role string
	}{
		{name: "worker", role: ""},
		{name: "reviewer", role: "reviewer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Home(t, t.TempDir())
			t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
			forceClock(t, collisionStamp)

			dir := t.TempDir()
			const task = "T-1"
			if err := Write(dir, task, tc.role, "first report"); err != nil {
				t.Fatalf("first Write() error = %v", err)
			}
			if err := Write(dir, task, tc.role, "second report"); err != nil {
				t.Fatalf("second Write() error = %v", err)
			}

			folder := filepath.Join(dir, task)
			entries, err := os.ReadDir(folder)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			sort.Strings(names)
			want := []string{
				reportName(tc.role, collisionStamp),
				reportName(tc.role, collisionStamp+1),
			}
			sort.Strings(want)
			if !reflect.DeepEqual(names, want) {
				t.Fatalf("report files = %q, want %q", names, want)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			newest, err := Wait(ctx, dir, task, tc.role, time.Millisecond)
			if err != nil || newest != "second report" {
				t.Fatalf("first Wait() = %q, %v; want the newer report", newest, err)
			}
			oldest, err := Wait(ctx, dir, task, tc.role, time.Millisecond)
			if err != nil || oldest != "first report" {
				t.Fatalf("second Wait() = %q, %v; want the older report", oldest, err)
			}
		})
	}
}
