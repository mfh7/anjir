package loop

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

const diskGiB = 1 << 30

// diskFake is a free-space reader the test sets by hand.
type diskFake struct {
	mu   sync.Mutex
	free map[string]uint64
	errs map[string]error
}

func (d *diskFake) Free(path string) (uint64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.errs[path]; err != nil {
		return 0, err
	}
	return d.free[path], nil
}

func (d *diskFake) set(path string, free uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.free[path] = free
}

// settingsFake is an in-memory SettingStore; it outlives a Loop, so a restart
// can be simulated by building a new Loop over it.
type settingsFake struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *settingsFake) Setting(key string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[key]
	return v, ok, nil
}

func (s *settingsFake) SetSetting(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[key] = value
	return nil
}

const (
	diskWorktrees = "/work/worktrees"
	diskTmp       = "/var/tmp/anjir"
	// diskNoticePrefix starts the one notice of an episode; the escalate line
	// asks for the user with "needs you" and is counted apart.
	diskNoticePrefix = "anjir2: low disk space:"
)

// diskRig is one watchdog over the fakes: its clock, its disk, its ledger and
// its notifier.
type diskRig struct {
	clock    *loopClock
	disk     *diskFake
	settings *settingsFake
	rec      *loopRecorder
	notify   *safeNotifier
	runs     []watchdog.Run
}

func newDiskRig(t *testing.T) *diskRig {
	t.Helper()
	return &diskRig{
		clock:    &loopClock{now: time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)},
		disk:     &diskFake{free: map[string]uint64{diskWorktrees: 50 * diskGiB, diskTmp: 50 * diskGiB}, errs: map[string]error{}},
		settings: &settingsFake{m: map[string]string{}},
		rec:      &loopRecorder{},
		notify:   &safeNotifier{},
	}
}

// loop builds one watchdog over the rig's fakes, with a 5 GiB floor.
func (r *diskRig) loop() *Loop {
	obs := observerFunc(func(context.Context) (TickResult, error) {
		return TickResult{Input: watchdog.Input{Now: r.clock.Now(), Runs: r.runs, StallAfter: 10 * time.Minute}}, nil
	})
	return &Loop{
		Observer:   obs,
		Evaluate:   func(watchdog.Input) []watchdog.Action { return nil },
		Clock:      r.clock,
		Disk:       DiskGuard{Free: r.disk.Free, Paths: []string{diskWorktrees, diskTmp}, Limit: 5 * diskGiB},
		Settings:   r.settings,
		Notify:     r.notify,
		Recorder:   r.rec,
		Manager:    "pane-mgr",
		StallAfter: 10 * time.Minute,
	}
}

// tick runs one watchdog tick and fails the test on an error.
func (r *diskRig) tick(t *testing.T, l *Loop) {
	t.Helper()
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
}

// notices counts the manager lines that contain text.
func (r *diskRig) notices(text string) int {
	n := 0
	for _, line := range r.notify.lines() {
		if strings.Contains(line, text) {
			n++
		}
	}
	return n
}

// escalates counts the escalate rows written to task.
func (r *diskRig) escalates(task string) int {
	n := 0
	for _, row := range r.rec.rows {
		if row.kind == "escalate" && row.task == task {
			n++
		}
	}
	return n
}

// TestDiskNoticeOncePerLowEpisode: several low ticks send ONE notice.
func TestDiskNoticeOncePerLowEpisode(t *testing.T) {
	r := newDiskRig(t)
	r.disk.set(diskWorktrees, 2*diskGiB)
	l := r.loop()
	for i := 0; i < 5; i++ {
		r.tick(t, l)
		r.clock.set(r.clock.Now().Add(time.Minute))
	}
	if got := r.notices(diskNoticePrefix); got != 1 {
		t.Fatalf("notices = %d over 5 low ticks, want 1; lines = %q", got, r.notify.lines())
	}
	if !strings.Contains(r.notify.lines()[0], diskWorktrees) {
		t.Fatalf("notice does not name the low path: %q", r.notify.lines()[0])
	}
}

// TestDiskLinesCarryTheMeasuredTime pins the measured stamp in the notice, the
// escalate row and the needs-you line, and that no other word of the notice
// moved (GitHub #70).
func TestDiskLinesCarryTheMeasuredTime(t *testing.T) {
	r := newDiskRig(t)
	r.disk.set(diskWorktrees, 3*diskGiB)
	l := r.loop()
	t1 := r.clock.Now()
	r.tick(t, l)
	wantNotice := "anjir2: low disk space: /work/worktrees has 3.0 GiB free (floor 5.0 GiB, measured " + t1.Format(time.RFC3339) + "); anjir2 run refuses new tasks until space is free (min_free_disk_gb)"
	lines := r.notify.lines()
	if len(lines) != 1 || lines[0] != wantNotice {
		t.Fatalf("notice lines = %q, want [%q]", lines, wantNotice)
	}

	r.clock.set(t1.Add(11 * time.Minute))
	r.runs = []watchdog.Run{{RunID: 7, Task: "T-3", Pane: "pane-9"}}
	r.tick(t, l)
	t2 := r.clock.Now()

	stamp2 := "(floor 5.0 GiB, measured " + t2.Format(time.RFC3339) + ")"
	stamp1 := "(floor 5.0 GiB, measured " + t1.Format(time.RFC3339) + ")"
	rows := 0
	for _, row := range r.rec.rows {
		if row.kind != "escalate" || row.task != "T-3" {
			continue
		}
		rows++
		if !strings.Contains(row.line, stamp2) {
			t.Errorf("escalate row = %q, want the second tick's stamp %s", row.line, stamp2)
		}
		if strings.Contains(row.line, stamp1) {
			t.Errorf("escalate row = %q, carries the first tick's stamp", row.line)
		}
	}
	if rows != 1 {
		t.Fatalf("escalate rows = %d, want 1", rows)
	}

	var needsYou []string
	for _, line := range r.notify.lines() {
		if strings.HasPrefix(line, "anjir2: needs you: ") {
			needsYou = append(needsYou, line)
		}
	}
	if len(needsYou) != 1 {
		t.Fatalf("needs-you lines = %q, want 1", needsYou)
	}
	wantNeedsYou := DiskNeedsYouPrefix + "11m0s: /work/worktrees has 3.0 GiB free " + stamp2 + " (free space, or lower min_free_disk_gb in .anjir2/project.toml)"
	if needsYou[0] != wantNeedsYou {
		t.Fatalf("needs-you line = %q, want %q", needsYou[0], wantNeedsYou)
	}
	if !strings.HasPrefix(needsYou[0], DiskNeedsYouPrefix) {
		t.Fatalf("needs-you line = %q, does not start with DiskNeedsYouPrefix", needsYou[0])
	}
	measured, ok := DiskMeasured(needsYou[0])
	if !ok || !measured.Equal(t2) {
		t.Errorf("DiskMeasured(needs-you line) = %v, %v; want %v, true", measured, ok, t2)
	}
	if _, ok := DiskMeasured("anjir2: low disk space without a stamp"); ok {
		t.Errorf("DiskMeasured(text without a stamp) = true, want false")
	}
	if _, ok := DiskMeasured("anjir2: low disk space (floor 5.0 GiB, measured yesterday)"); ok {
		t.Errorf("DiskMeasured(text whose stamp is no time) = true, want false")
	}
}

// TestDiskNoticeAgainAfterRecoveryAndANewEpisode: a recovery ends the episode,
// so the next low episode gets its own notice.
func TestDiskNoticeAgainAfterRecoveryAndANewEpisode(t *testing.T) {
	r := newDiskRig(t)
	l := r.loop()
	r.disk.set(diskTmp, diskGiB)
	r.tick(t, l)
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.disk.set(diskTmp, 40*diskGiB)
	r.tick(t, l) // recovered
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.disk.set(diskTmp, diskGiB)
	r.tick(t, l)
	if got := r.notices(diskNoticePrefix); got != 2 {
		t.Fatalf("notices = %d, want 2 (one per low episode)", got)
	}
}

// TestDiskEpisodeSurvivesARestart: a watchdog restarted inside a low episode
// does not repeat the notice or the escalate.
func TestDiskEpisodeSurvivesARestart(t *testing.T) {
	r := newDiskRig(t)
	r.disk.set(diskWorktrees, diskGiB)
	r.runs = []watchdog.Run{{RunID: 1, Task: "T-3", Pane: "pane-9"}}
	r.tick(t, r.loop())
	r.clock.set(r.clock.Now().Add(15 * time.Minute))
	r.tick(t, r.loop()) // a new Loop over the same ledger settings
	if got := r.notices(diskNoticePrefix); got != 1 {
		t.Fatalf("notices after restart = %d, want 1", got)
	}
	if got := r.escalates("T-3"); got != 1 {
		t.Fatalf("escalates after restart = %d, want 1", got)
	}
}

// TestDiskEscalatesOnceAfterStallAfter: still low after StallAfter gives ONE
// escalate on the running task and one line that asks for the user; not two.
func TestDiskEscalatesOnceAfterStallAfter(t *testing.T) {
	r := newDiskRig(t)
	r.disk.set(diskWorktrees, diskGiB)
	r.runs = []watchdog.Run{{RunID: 7, Task: "T-3", Pane: "pane-9"}}
	l := r.loop()
	for i := 0; i < 9; i++ {
		r.tick(t, l)
		r.clock.set(r.clock.Now().Add(time.Minute))
	}
	if got := r.escalates("T-3"); got != 0 {
		t.Fatalf("escalates before StallAfter = %d, want 0", got)
	}
	for i := 0; i < 20; i++ {
		r.tick(t, l)
		r.clock.set(r.clock.Now().Add(time.Minute))
	}
	if got := r.escalates("T-3"); got != 1 {
		t.Fatalf("escalates after StallAfter = %d, want exactly one", got)
	}
	if got := r.notices("needs you"); got != 1 {
		t.Fatalf("needs-you lines = %d, want exactly one", got)
	}
	if got := r.notices(diskNoticePrefix); got != 1 {
		t.Fatalf("notices = %d, want exactly one", got)
	}
}

// TestDiskGuardOffWithZeroLimit: a floor of zero sends nothing, however low.
func TestDiskGuardOffWithZeroLimit(t *testing.T) {
	r := newDiskRig(t)
	r.disk.set(diskWorktrees, 0)
	l := r.loop()
	l.Disk.Limit = 0
	r.tick(t, l)
	if got := len(r.notify.lines()); got != 0 {
		t.Fatalf("notices with the guard off = %d, want 0", got)
	}
}

// TestDiskUnreadablePathNeverBlocks: a path whose free space cannot be read is
// not low: no notice, and the read error is a warning of the tick.
func TestDiskUnreadablePathNeverBlocks(t *testing.T) {
	r := newDiskRig(t)
	r.disk.errs[diskTmp] = errors.New("statfs failed")
	l := r.loop()
	r.tick(t, l)
	if got := len(r.notify.lines()); got != 0 {
		t.Fatalf("notices for an unreadable path = %d, want 0", got)
	}
	if w := l.Warnings(); len(w) == 0 || !strings.Contains(strings.Join(w, " "), "statfs failed") {
		t.Fatalf("warnings = %q, want the read error", w)
	}
}

// flakyNotifier fails its first fails calls, then delivers to inner.
type flakyNotifier struct {
	fails int
	inner *safeNotifier
}

func (f *flakyNotifier) Notify(ctx context.Context, pane, text string) error {
	if f.fails > 0 {
		f.fails--
		return errors.New("pane gone")
	}
	return f.inner.Notify(ctx, pane, text)
}

// TestDiskEscalateRowsOnceWhenTheManagerLineFails: a failed manager line is
// retried alone; the escalate rows are written once.
func TestDiskEscalateRowsOnceWhenTheManagerLineFails(t *testing.T) {
	r := newDiskRig(t)
	r.disk.set(diskWorktrees, diskGiB)
	r.runs = []watchdog.Run{{RunID: 7, Task: "T-3", Pane: "pane-9"}}
	l := r.loop()
	for i := 0; i < 10; i++ { // 0 to 9 minutes: no escalate yet
		r.tick(t, l)
		r.clock.set(r.clock.Now().Add(time.Minute))
	}
	flaky := &flakyNotifier{fails: 3, inner: r.notify}
	l.Notify = flaky
	for i := 0; i < 5; i++ { // the escalate line fails three times, then goes
		r.tick(t, l)
		r.clock.set(r.clock.Now().Add(time.Minute))
	}
	if got := r.escalates("T-3"); got != 1 {
		t.Fatalf("escalate rows = %d, want exactly one", got)
	}
	if got := r.notices("needs you"); got != 1 {
		t.Fatalf("needs-you lines delivered = %d, want exactly one", got)
	}
}

// TestDiskUnreadablePathKeepsTheEpisode: a path that cannot be read during a
// low episode is not a recovery, so the next low reading sends no second notice.
func TestDiskUnreadablePathKeepsTheEpisode(t *testing.T) {
	r := newDiskRig(t)
	l := r.loop()
	r.disk.set(diskWorktrees, diskGiB)
	r.tick(t, l)
	r.disk.set(diskWorktrees, 50*diskGiB)
	r.disk.errs[diskTmp] = errors.New("statfs failed")
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.tick(t, l)
	r.disk.set(diskWorktrees, diskGiB)
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.tick(t, l)
	if got := r.notices(diskNoticePrefix); got != 1 {
		t.Fatalf("notices = %d, want 1: an unreadable path must not end the episode", got)
	}
}

// diskActive reports whether the ledger holds an active disk episode.
func (r *diskRig) diskActive(t *testing.T) bool {
	t.Helper()
	since, _, err := r.settings.Setting(diskLowSinceKey)
	if err != nil {
		t.Fatalf("Setting: %v", err)
	}
	return since != ""
}

// TestDiskStartsBelowTheFloor: a path one byte under the floor starts the episode
// with one notice.
func TestDiskStartsBelowTheFloor(t *testing.T) {
	r := newDiskRig(t)
	l := r.loop()
	r.disk.set(diskWorktrees, 5*diskGiB-1)
	r.tick(t, l)
	if !r.diskActive(t) {
		t.Fatal("a path below the floor did not start the episode")
	}
	if got := r.notices(diskNoticePrefix); got != 1 {
		t.Fatalf("notices = %d, want 1", got)
	}
}

// TestDiskActiveEpisodeHoldsBelowTheRecoverMargin: an active episode is still
// low at floor + 0.5 GiB, so it neither clears nor sends a new notice; it clears
// at floor + 1 GiB, and a new dip after that gives a new notice.
func TestDiskActiveEpisodeHoldsBelowTheRecoverMargin(t *testing.T) {
	r := newDiskRig(t)
	l := r.loop()
	r.disk.set(diskWorktrees, 4*diskGiB)
	r.tick(t, l)
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.disk.set(diskWorktrees, 5*diskGiB+diskGiB/2)
	r.tick(t, l)
	if !r.diskActive(t) {
		t.Fatal("floor + 0.5 GiB cleared the active episode, want it still low")
	}
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.tick(t, l)
	if got := r.notices(diskNoticePrefix); got != 1 {
		t.Fatalf("notices = %d at floor + 0.5 GiB, want 1: the held episode must not repeat", got)
	}
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.disk.set(diskWorktrees, 6*diskGiB)
	r.tick(t, l)
	if r.diskActive(t) {
		t.Fatal("floor + 1 GiB did not clear the episode")
	}
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.disk.set(diskWorktrees, 4*diskGiB)
	r.tick(t, l)
	if got := r.notices(diskNoticePrefix); got != 2 {
		t.Fatalf("notices = %d after a new dip, want 2", got)
	}
}

// TestDiskNoActiveEpisodeNeedsOnlyTheFloor: with no active episode a path at
// floor + 0.5 GiB is not low, so no episode starts.
func TestDiskNoActiveEpisodeNeedsOnlyTheFloor(t *testing.T) {
	r := newDiskRig(t)
	l := r.loop()
	r.disk.set(diskWorktrees, 5*diskGiB+diskGiB/2)
	r.tick(t, l)
	if r.diskActive(t) {
		t.Fatal("floor + 0.5 GiB started an episode")
	}
	if got := r.notices(diskNoticePrefix); got != 0 {
		t.Fatalf("notices = %d, want 0", got)
	}
}

// TestDiskUnreadablePathDoesNotClearAtTheMargin: an active episode whose watched
// paths are above floor + 1 GiB, with one path unreadable, stays active.
func TestDiskUnreadablePathDoesNotClearAtTheMargin(t *testing.T) {
	r := newDiskRig(t)
	l := r.loop()
	r.disk.set(diskWorktrees, 4*diskGiB)
	r.tick(t, l)
	r.clock.set(r.clock.Now().Add(time.Minute))
	r.disk.set(diskWorktrees, 6*diskGiB)
	r.disk.errs[diskTmp] = errors.New("statfs failed")
	r.tick(t, l)
	if !r.diskActive(t) {
		t.Fatal("an unreadable path cleared the episode")
	}
}
