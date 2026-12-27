package loop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/diskclaim"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// mark reads one disk mark from the rig's ledger; an unset mark is "".
func (r *diskRig) mark(t *testing.T, key string) string {
	t.Helper()
	v, ok, err := r.settings.Setting(key)
	if err != nil {
		t.Fatalf("Setting(%q): %v", key, err)
	}
	if !ok {
		return ""
	}
	return v
}

// fakeClaims is an in-memory DiskClaims for the outcome table: it records the
// calls and runs the row's own function, with no diskclaim file I/O.
type fakeClaims struct {
	mu        sync.Mutex
	onceCalls int
	seenCalls int
	kinds     []string
	oncePaths [][]string
	seenPaths [][]string
	onceNow   time.Time
	seenNow   time.Time
	once      func(kind string, paths []string, now time.Time, send func() error) (string, error)
	seen      func(paths []string, now time.Time) error
}

func (f *fakeClaims) Once(kind string, paths []string, now time.Time, send func() error) (string, error) {
	f.mu.Lock()
	f.onceCalls++
	f.kinds = append(f.kinds, kind)
	f.oncePaths = append(f.oncePaths, append([]string(nil), paths...))
	f.onceNow = now
	once := f.once
	f.mu.Unlock()
	if once == nil {
		return "", nil
	}
	return once(kind, paths, now, send)
}

func (f *fakeClaims) Seen(paths []string, now time.Time) error {
	f.mu.Lock()
	f.seenCalls++
	f.seenPaths = append(f.seenPaths, append([]string(nil), paths...))
	f.seenNow = now
	f.mu.Unlock()
	if f.seen == nil {
		return nil
	}
	return f.seen(paths, now)
}

func (f *fakeClaims) onceCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.onceCalls
}

func (f *fakeClaims) seenCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seenCalls
}

// sameWarnings reports whether got equals want, in order.
func sameWarnings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestDiskClaimOutcomes covers the six outcomes of diskLine (a to f) and an
// error of Seen over a fake DiskClaims, with no diskclaim file I/O. Each row
// checks the manager lines, the mark, the warnings and the tick error, then
// one more tick: a retry in b and e, no second line in a, c, d and f.
func TestDiskClaimOutcomes(t *testing.T) {
	const claimWriteErr = "diskclaim: line sent but record not written: /x: disk full"
	const claimBrokenErr = "diskclaim: /work/worktrees: device id: statfs failed"
	const seenErr = "diskclaim: /work/worktrees: seen read: permission denied"

	// sendOnce is the real Once shape: call send, wrap a send error, else
	// report an empty name (the line went out).
	sendOnce := func(kind string, paths []string, now time.Time, send func() error) (string, error) {
		if err := send(); err != nil {
			return "", fmt.Errorf("diskclaim: send: %w", err)
		}
		return "", nil
	}

	type row struct {
		name  string
		setup func(t *testing.T, r *diskRig, l *Loop) DiskClaims
		// after the first tick
		notice1    int
		needs1     int
		mark1      string
		escalate1  string
		warnings1  []string
		escalates1 int
		// after the second tick, which advances the clock one minute
		notice2    int
		needs2     int
		mark2      string
		warnings2  []string
		onceAfter2 int
	}

	rows := []row{
		{
			name: "a nil claims notifies as today",
			setup: func(t *testing.T, r *diskRig, l *Loop) DiskClaims {
				return nil
			},
			notice1: 1, mark1: "yes",
			notice2: 1, mark2: "yes",
		},
		{
			name: "b send called and Notify failed retries without a mark",
			setup: func(t *testing.T, r *diskRig, l *Loop) DiskClaims {
				l.Notify = &flakyNotifier{fails: 1, inner: r.notify}
				return &fakeClaims{once: sendOnce}
			},
			notice1: 0, mark1: "", warnings1: []string{"disk notice: pane gone"},
			notice2: 1, mark2: "yes", onceAfter2: 2,
		},
		{
			name: "c send ok and Once errored marks yes with one warning",
			setup: func(t *testing.T, r *diskRig, l *Loop) DiskClaims {
				return &fakeClaims{once: func(kind string, paths []string, now time.Time, send func() error) (string, error) {
					if err := send(); err != nil {
						return "", fmt.Errorf("diskclaim: send: %w", err)
					}
					return "", errors.New(claimWriteErr)
				}}
			},
			notice1: 1, mark1: "yes", warnings1: []string{"disk claim: " + claimWriteErr},
			notice2: 1, mark2: "yes", onceAfter2: 1,
		},
		{
			name: "d a name back stores by name and sends nothing",
			setup: func(t *testing.T, r *diskRig, l *Loop) DiskClaims {
				return &fakeClaims{once: func(kind string, paths []string, now time.Time, send func() error) (string, error) {
					return "A", nil
				}}
			},
			notice1: 0, mark1: "by A",
			notice2: 0, mark2: "by A", onceAfter2: 1,
		},
		{
			name: "e busy sends nothing, marks nothing, warns nothing and escalate still runs",
			setup: func(t *testing.T, r *diskRig, l *Loop) DiskClaims {
				r.runs = []watchdog.Run{{RunID: 7, Task: "T-3", Pane: "pane-9"}}
				since := r.clock.Now().Add(-11 * time.Minute).UTC().Format(time.RFC3339)
				if err := r.settings.SetSetting(diskLowSinceKey, since); err != nil {
					t.Fatalf("SetSetting: %v", err)
				}
				noticeCalls := 0
				return &fakeClaims{once: func(kind string, paths []string, now time.Time, send func() error) (string, error) {
					if kind == diskclaim.KindNotice {
						noticeCalls++
						if noticeCalls == 1 {
							return "", fmt.Errorf("diskclaim: /x: %w", diskclaim.ErrBusy)
						}
					}
					if err := send(); err != nil {
						return "", fmt.Errorf("diskclaim: send: %w", err)
					}
					return "", nil
				}}
			},
			notice1: 0, needs1: 1, mark1: "", escalate1: "yes", escalates1: 1,
			notice2: 1, needs2: 1, mark2: "yes", onceAfter2: 3,
		},
		{
			name: "f broken claim warns once and sends the line directly",
			setup: func(t *testing.T, r *diskRig, l *Loop) DiskClaims {
				return &fakeClaims{once: func(kind string, paths []string, now time.Time, send func() error) (string, error) {
					return "", errors.New(claimBrokenErr)
				}}
			},
			notice1: 1, mark1: "yes", warnings1: []string{"disk claim: " + claimBrokenErr},
			notice2: 1, mark2: "yes", onceAfter2: 1,
		},
		{
			name: "seen error wins one warning and stops nothing",
			setup: func(t *testing.T, r *diskRig, l *Loop) DiskClaims {
				return &fakeClaims{
					once: sendOnce,
					seen: func(paths []string, now time.Time) error {
						return errors.New(seenErr)
					},
				}
			},
			notice1: 1, mark1: "yes", warnings1: []string{"disk claim seen: " + seenErr},
			notice2: 1, mark2: "yes", warnings2: []string{"disk claim seen: " + seenErr}, onceAfter2: 1,
		},
	}

	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			r := newDiskRig(t)
			r.disk.set(diskWorktrees, diskGiB)
			l := r.loop()
			claims := tc.setup(t, r, l)
			l.Disk.Claims = claims
			fc, _ := claims.(*fakeClaims)

			t1 := r.clock.Now()
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("tick 1: %v", err)
			}
			if got := r.notices(diskNoticePrefix); got != tc.notice1 {
				t.Errorf("tick 1 notices = %d, want %d; lines = %q", got, tc.notice1, r.notify.lines())
			}
			if got := r.notices("needs you"); got != tc.needs1 {
				t.Errorf("tick 1 needs-you = %d, want %d; lines = %q", got, tc.needs1, r.notify.lines())
			}
			if got := r.mark(t, diskNoticedKey); got != tc.mark1 {
				t.Errorf("tick 1 mark = %q, want %q", got, tc.mark1)
			}
			if got := r.mark(t, diskEscalateNoticeKey); got != tc.escalate1 {
				t.Errorf("tick 1 escalate mark = %q, want %q", got, tc.escalate1)
			}
			if got := r.escalates("T-3"); got != tc.escalates1 {
				t.Errorf("tick 1 escalates = %d, want %d", got, tc.escalates1)
			}
			if got := l.Warnings(); !sameWarnings(got, tc.warnings1) {
				t.Errorf("tick 1 warnings = %q, want %q", got, tc.warnings1)
			}
			if fc != nil {
				if got := fc.seenCount(); got != 1 {
					t.Errorf("tick 1 Seen calls = %d, want 1", got)
				}
				if !fc.seenNow.Equal(t1) {
					t.Errorf("tick 1 Seen now = %v, want %v", fc.seenNow, t1)
				}
				if got := fc.seenPaths[0]; len(got) != 1 || got[0] != diskWorktrees {
					t.Errorf("tick 1 Seen paths = %q, want [%s]", got, diskWorktrees)
				}
			}

			r.clock.set(t1.Add(time.Minute))
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("tick 2: %v", err)
			}
			if got := r.notices(diskNoticePrefix); got != tc.notice2 {
				t.Errorf("tick 2 notices = %d, want %d; lines = %q", got, tc.notice2, r.notify.lines())
			}
			if got := r.notices("needs you"); got != tc.needs2 {
				t.Errorf("tick 2 needs-you = %d, want %d; lines = %q", got, tc.needs2, r.notify.lines())
			}
			if got := r.mark(t, diskNoticedKey); got != tc.mark2 {
				t.Errorf("tick 2 mark = %q, want %q", got, tc.mark2)
			}
			if got := l.Warnings(); !sameWarnings(got, tc.warnings2) {
				t.Errorf("tick 2 warnings = %q, want %q", got, tc.warnings2)
			}
			if fc != nil {
				if got := fc.seenCount(); got != 2 {
					t.Errorf("tick 2 Seen calls = %d, want 2", got)
				}
				if got := fc.onceCount(); got != tc.onceAfter2 {
					t.Errorf("tick 2 Once calls = %d, want %d", got, tc.onceAfter2)
				}
			}
		})
	}
}

// TestDiskOneNoticeForTwoRepositories: two watchdogs over one volume send one
// notice and one needs-you line in all, keep the escalate rows of each
// repository, and let a new episode after ten minutes send one notice again,
// while a quick recovery and new low sends none.
func TestDiskOneNoticeForTwoRepositories(t *testing.T) {
	a := newDiskRig(t)
	b := newDiskRig(t)
	dir := t.TempDir()
	a.disk.set(diskWorktrees, diskGiB)
	b.disk.set(diskWorktrees, diskGiB)
	a.runs = []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "pane-a"}}
	b.runs = []watchdog.Run{{RunID: 2, Task: "T-2", Pane: "pane-b"}}
	la, lb := a.loop(), b.loop()
	la.Disk.Claims = diskclaim.New(dir, "A")
	lb.Disk.Claims = diskclaim.New(dir, "B")

	tickBoth := func() {
		t.Helper()
		a.tick(t, la)
		b.tick(t, lb)
	}
	advance := func(d time.Duration) {
		a.clock.set(a.clock.Now().Add(d))
		b.clock.set(b.clock.Now().Add(d))
	}

	// One full low episode, past the stall bound so both lines go out.
	tickBoth()
	for i := 0; i < 11; i++ {
		advance(time.Minute)
		tickBoth()
	}
	if got := a.notices(diskNoticePrefix) + b.notices(diskNoticePrefix); got != 1 {
		t.Fatalf("notices = %d, want 1; a = %q, b = %q", got, a.notify.lines(), b.notify.lines())
	}
	if got := a.notices("needs you") + b.notices("needs you"); got != 1 {
		t.Fatalf("needs-you lines = %d, want 1; a = %q, b = %q", got, a.notify.lines(), b.notify.lines())
	}
	if got := a.escalates("T-1"); got != 1 {
		t.Fatalf("A escalate rows = %d, want 1", got)
	}
	if got := b.escalates("T-2"); got != 1 {
		t.Fatalf("B escalate rows = %d, want 1", got)
	}
	if got := b.mark(t, diskNoticedKey); got != "by A" {
		t.Fatalf("B notice mark = %q, want %q", got, "by A")
	}
	if got := b.mark(t, diskEscalateNoticeKey); got != "by A" {
		t.Fatalf("B escalate mark = %q, want %q", got, "by A")
	}

	// Both recover, more than ten minutes pass, and a new episode sends one
	// notice again.
	a.disk.set(diskWorktrees, 50*diskGiB)
	b.disk.set(diskWorktrees, 50*diskGiB)
	advance(time.Minute)
	tickBoth()
	advance(11 * time.Minute)
	a.disk.set(diskWorktrees, diskGiB)
	b.disk.set(diskWorktrees, diskGiB)
	tickBoth()
	if got := a.notices(diskNoticePrefix) + b.notices(diskNoticePrefix); got != 2 {
		t.Fatalf("notices after a dead record = %d, want 2; a = %q, b = %q", got, a.notify.lines(), b.notify.lines())
	}

	// Recovery and a new low within ten minutes sends none: the record is
	// still live.
	a.disk.set(diskWorktrees, 50*diskGiB)
	b.disk.set(diskWorktrees, 50*diskGiB)
	advance(time.Minute)
	tickBoth()
	advance(5 * time.Minute)
	a.disk.set(diskWorktrees, diskGiB)
	b.disk.set(diskWorktrees, diskGiB)
	tickBoth()
	if got := a.notices(diskNoticePrefix) + b.notices(diskNoticePrefix); got != 2 {
		t.Fatalf("notices after a quick new low = %d, want 2; a = %q, b = %q", got, a.notify.lines(), b.notify.lines())
	}
	if got := b.mark(t, diskNoticedKey); got != "by A" {
		t.Fatalf("B notice mark on the quick new low = %q, want %q", got, "by A")
	}
}

// TestDiskSeenKeepsTheRecordLive: low ticks every five minutes for an hour keep
// the record alive through Seen, so a third watchdog that starts at the end
// sends nothing.
func TestDiskSeenKeepsTheRecordLive(t *testing.T) {
	a := newDiskRig(t)
	b := newDiskRig(t)
	dir := t.TempDir()
	a.disk.set(diskWorktrees, diskGiB)
	b.disk.set(diskWorktrees, diskGiB)
	la, lb := a.loop(), b.loop()
	la.Disk.Claims = diskclaim.New(dir, "A")
	lb.Disk.Claims = diskclaim.New(dir, "B")
	for i := 0; i < 13; i++ {
		a.tick(t, la)
		b.tick(t, lb)
		if i < 12 {
			a.clock.set(a.clock.Now().Add(5 * time.Minute))
			b.clock.set(b.clock.Now().Add(5 * time.Minute))
		}
	}
	if got := a.notices(diskNoticePrefix); got != 1 {
		t.Fatalf("A notices = %d, want 1", got)
	}
	if got := b.notices(diskNoticePrefix); got != 0 {
		t.Fatalf("B notices = %d, want 0", got)
	}

	c := newDiskRig(t)
	c.clock.set(a.clock.Now())
	c.disk.set(diskWorktrees, diskGiB)
	lc := c.loop()
	lc.Disk.Claims = diskclaim.New(dir, "C")
	c.tick(t, lc)
	if got := len(c.notify.lines()); got != 0 {
		t.Fatalf("C lines = %q, want none while the record is live", c.notify.lines())
	}
	if got := c.mark(t, diskNoticedKey); got != "by A" {
		t.Fatalf("C notice mark = %q, want %q", got, "by A")
	}
}
