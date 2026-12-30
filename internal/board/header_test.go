package board

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fakeReader is a HeaderReader that counts its reads and can fail them. The
// checkout read and the base sync fail on their own, so a test can break one
// and keep the other.
type fakeReader struct {
	describes, branches, aheads, dirties, frees, syncs int
	failGit, failDisk, failDirty, failSync             bool
	detached                                           bool
	noTag                                              bool
	// syncUnknown reports the base sync as unknown without an error.
	syncUnknown bool
	// syncRemote and syncBase are the arguments of the last BaseSync call.
	syncRemote, syncBase string
	syncAhead            int
	syncBehind           int
}

func (f *fakeReader) Describe(string) (string, string, error) {
	f.describes++
	if f.failGit {
		return "", "", errors.New("describe failed")
	}
	if f.noTag {
		return "abc1234", "abc1234", nil
	}
	return "v1.0.0+2", "abc1234", nil
}

func (f *fakeReader) Branch(string) (string, error) {
	f.branches++
	if f.failGit || f.detached {
		return "", errors.New("detached")
	}
	return "main", nil
}

func (f *fakeReader) AheadBehind(string) (int, int, bool, error) {
	f.aheads++
	if f.failGit {
		return 0, 0, false, errors.New("rev-list failed")
	}
	return 2, 1, true, nil
}

func (f *fakeReader) Dirty(string) (int, error) {
	f.dirties++
	if f.failGit || f.failDirty {
		return 0, errors.New("status failed")
	}
	return 4, nil
}

func (f *fakeReader) BaseSync(_ string, remote, base string) (int, int, bool, error) {
	f.syncs++
	f.syncRemote, f.syncBase = remote, base
	if f.failSync {
		return 0, 0, false, errors.New("rev-list failed")
	}
	if f.syncUnknown {
		return 0, 0, false, nil
	}
	return f.syncAhead, f.syncBehind, true, nil
}

func (f *fakeReader) Free(string) (uint64, error) {
	f.frees++
	if f.failDisk {
		return 0, errors.New("statfs failed")
	}
	return 18 << 30, nil
}

var t0 = time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)

// TestHeaderCacheReadsGitEveryFiveSeconds: frames inside five seconds read git
// once; after five seconds, again. The disk is read every thirty.
func TestHeaderCacheReadsGitEveryFiveSeconds(t *testing.T) {
	f := &fakeReader{}
	c := NewHeaderCache(f)
	for i := range 5 { // five frames, one second apart
		h := c.get("/r", t0.Add(time.Duration(i)*time.Second))
		if h.Branch != "main" || h.Dirty != 4 || !h.HasDirty || !h.HasBaseSync || !h.HasDisk {
			t.Fatalf("frame %d: header %+v", i, h)
		}
	}
	if f.describes != 1 || f.dirties != 1 || f.aheads != 1 || f.branches != 1 || f.syncs != 1 {
		t.Fatalf("5 frames in 4 s: git read %d/%d/%d/%d/%d times, want once", f.describes, f.branches, f.aheads, f.dirties, f.syncs)
	}
	c.get("/r", t0.Add(5*time.Second))
	if f.describes != 2 || f.dirties != 2 || f.syncs != 2 {
		t.Fatalf("after 5 s: describes %d, dirties %d, syncs %d, want 2", f.describes, f.dirties, f.syncs)
	}
	c.get("/r", t0.Add(9*time.Second))
	if f.describes != 2 || f.syncs != 2 {
		t.Fatalf("4 s after the second read: describes %d, syncs %d, want 2", f.describes, f.syncs)
	}
	if f.frees != 1 {
		t.Fatalf("disk read %d times in 9 s, want 1", f.frees)
	}
	c.get("/r", t0.Add(29*time.Second))
	if f.frees != 1 {
		t.Fatalf("disk read %d times at 29 s, want 1", f.frees)
	}
	c.get("/r", t0.Add(30*time.Second))
	if f.frees != 2 {
		t.Fatalf("disk read %d times at 30 s, want 2", f.frees)
	}
	c.get("/r", t0.Add(59*time.Second))
	if f.frees != 2 {
		t.Fatalf("disk read %d times at 59 s, want 2", f.frees)
	}
}

// TestHeaderCacheFailuresDropOnlyTheirField: a failing git read leaves the git
// fields empty and the disk intact, a failing disk read the opposite; a failed
// read is not repeated before its period is over.
func TestHeaderCacheFailuresDropOnlyTheirField(t *testing.T) {
	f := &fakeReader{failGit: true}
	c := NewHeaderCache(f)
	h := c.get("/r", t0)
	if h.Version != "" || h.Branch != "" || h.HasUpstream || h.Dirty != 0 || h.HasDirty || h.HasBaseSync || !h.HasDisk || h.DiskFree != 18<<30 {
		t.Errorf("git failure: %+v", h)
	}
	c.get("/r", t0.Add(time.Second))
	if f.describes != 1 {
		t.Errorf("failed git read repeated inside 5 s: %d reads", f.describes)
	}

	f = &fakeReader{failDisk: true}
	h = NewHeaderCache(f).get("/r", t0)
	if h.HasDisk || h.DiskFree != 0 || h.Branch != "main" || h.Version != "v1.0.0+2" {
		t.Errorf("disk failure: %+v", h)
	}
}

// TestHeaderCacheKeepsSha: Describe's sha is kept in Header.Sha with a tag and
// without one, and left empty when Describe fails, together with Version.
func TestHeaderCacheKeepsSha(t *testing.T) {
	h := NewHeaderCache(&fakeReader{}).get("/r", t0)
	if h.Sha != "abc1234" || h.Version != "v1.0.0+2" {
		t.Errorf("tagged: Sha %q, Version %q; want abc1234, v1.0.0+2", h.Sha, h.Version)
	}
	h = NewHeaderCache(&fakeReader{noTag: true}).get("/r", t0)
	if h.Sha != "abc1234" || h.Version != "abc1234" {
		t.Errorf("no tag: Sha %q, Version %q; want the short sha in both", h.Sha, h.Version)
	}
	h = NewHeaderCache(&fakeReader{failGit: true}).get("/r", t0)
	if h.Sha != "" || h.Version != "" {
		t.Errorf("failed describe: Sha %q, Version %q; want both empty", h.Sha, h.Version)
	}
}

// TestHeaderCacheDetachedHeadShowsTheSha: with no branch name the short sha is
// the branch.
func TestHeaderCacheDetachedHeadShowsTheSha(t *testing.T) {
	h := NewHeaderCache(&fakeReader{detached: true}).get("/r", t0)
	if h.Branch != "abc1234" {
		t.Errorf("detached branch = %q, want the short sha", h.Branch)
	}
}

// projectToml writes a project.toml into repo.
func projectToml(t *testing.T, repo, body string) {
	t.Helper()
	dir := filepath.Join(repo, ".anjir2")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestHeaderCacheBaseSync: the base sync compares the configured base branch
// with its remote-tracking ref at the same five-second tick as the other git
// reads. The branch and remote come from the project when it sets them, else
// from the raw branch and "origin"; a detached HEAD with no configured base has
// nothing to compare and makes no call. An unknown result, a failed read and a
// failed checkout read each leave only their own facts unknown.
func TestHeaderCacheBaseSync(t *testing.T) {
	t.Run("missing config uses origin and the branch", func(t *testing.T) {
		f := &fakeReader{syncAhead: 2, syncBehind: 1}
		h := NewHeaderCache(f).get(t.TempDir(), t0)
		if f.syncs != 1 || f.syncRemote != "origin" || f.syncBase != "main" {
			t.Fatalf("BaseSync calls = %d, (%q, %q); want once with (origin, main)", f.syncs, f.syncRemote, f.syncBase)
		}
		if !h.HasBaseSync || h.BaseAhead != 2 || h.BaseBehind != 1 {
			t.Errorf("sync facts = %+v, want known 2 ahead, 1 behind", h)
		}
	})
	t.Run("configured base and remote", func(t *testing.T) {
		repo := t.TempDir()
		projectToml(t, repo, "test_cmd = \"true\"\nbase_branch = \"trunk\"\nremote = \"up\"\n")
		f := &fakeReader{}
		NewHeaderCache(f).get(repo, t0)
		if f.syncs != 1 || f.syncRemote != "up" || f.syncBase != "trunk" {
			t.Fatalf("BaseSync calls = %d, (%q, %q); want once with (up, trunk)", f.syncs, f.syncRemote, f.syncBase)
		}
	})
	t.Run("detached without a configured base makes no call", func(t *testing.T) {
		f := &fakeReader{detached: true}
		h := NewHeaderCache(f).get(t.TempDir(), t0)
		if f.syncs != 0 || h.HasBaseSync {
			t.Errorf("detached, no base: %d calls, header %+v; want none and unknown", f.syncs, h)
		}
	})
	t.Run("detached with a configured base still compares", func(t *testing.T) {
		repo := t.TempDir()
		projectToml(t, repo, "test_cmd = \"true\"\nbase_branch = \"trunk\"\n")
		f := &fakeReader{detached: true}
		NewHeaderCache(f).get(repo, t0)
		if f.syncs != 1 || f.syncRemote != "origin" || f.syncBase != "trunk" {
			t.Fatalf("BaseSync calls = %d, (%q, %q); want once with (origin, trunk)", f.syncs, f.syncRemote, f.syncBase)
		}
	})
	t.Run("config error falls back to the raw branch and origin", func(t *testing.T) {
		repo := t.TempDir()
		projectToml(t, repo, "not = [valid toml\n")
		f := &fakeReader{}
		NewHeaderCache(f).get(repo, t0)
		if f.syncs != 1 || f.syncRemote != "origin" || f.syncBase != "main" {
			t.Fatalf("BaseSync calls = %d, (%q, %q); want once with (origin, main)", f.syncs, f.syncRemote, f.syncBase)
		}
	})
	t.Run("unknown result leaves the facts unknown", func(t *testing.T) {
		f := &fakeReader{syncUnknown: true}
		h := NewHeaderCache(f).get(t.TempDir(), t0)
		if !h.HasDirty || h.HasBaseSync || h.BaseAhead != 0 || h.BaseBehind != 0 {
			t.Errorf("unknown sync: %+v, want the checkout kept and no sync", h)
		}
	})
	t.Run("a failure at the next tick clears a stale success", func(t *testing.T) {
		f := &fakeReader{}
		c := NewHeaderCache(f)
		repo := t.TempDir()
		if h := c.get(repo, t0); !h.HasBaseSync || !h.HasDirty {
			t.Fatalf("first tick: %+v, want both known", h)
		}
		f.failSync = true
		h := c.get(repo, t0.Add(gitEvery))
		if h.HasBaseSync || h.BaseAhead != 0 || h.BaseBehind != 0 || f.syncs != 2 {
			t.Errorf("second tick: %d calls, header %+v; want the stale sync gone", f.syncs, h)
		}
		if !h.HasDirty || h.Dirty != 4 {
			t.Errorf("second tick lost the checkout: %+v", h)
		}
	})
	t.Run("a failed checkout read never says clean", func(t *testing.T) {
		f := &fakeReader{failDirty: true}
		h := NewHeaderCache(f).get(t.TempDir(), t0)
		if h.HasDirty || h.Dirty != 0 {
			t.Errorf("failed checkout: %+v, want unknown, not clean", h)
		}
		if !h.HasBaseSync {
			t.Errorf("a failed checkout read dropped the sync: %+v", h)
		}
	})
	t.Run("a failed sync read keeps the checkout", func(t *testing.T) {
		f := &fakeReader{failSync: true}
		h := NewHeaderCache(f).get(t.TempDir(), t0)
		if h.HasBaseSync {
			t.Errorf("failed sync: %+v, want unknown", h)
		}
		if !h.HasDirty || h.Dirty != 4 {
			t.Errorf("a failed sync read dropped the checkout: %+v", h)
		}
	})
}

// TestHeaderCacheNewRepoReadsAgain: a cache serves one repository; another
// path starts it over.
func TestHeaderCacheNewRepoReadsAgain(t *testing.T) {
	f := &fakeReader{}
	c := NewHeaderCache(f)
	c.get("/a", t0)
	c.get("/b", t0.Add(time.Second))
	if f.describes != 2 {
		t.Errorf("describes = %d, want 2", f.describes)
	}
}

// TestLoadWithHeaderSource: LoadWith fills the header through the source, with
// the project's floor (5 when the project sets none), reads git once for two
// loads inside five seconds, and a nil source leaves the git and disk fields
// empty. No error line appears when the reads fail.
func TestLoadWithHeaderSource(t *testing.T) {
	repo := t.TempDir()
	f := &fakeReader{}
	c := NewHeaderCache(f)
	for i := range 2 {
		snap, err := LoadWith(repo, Options{Header: c, Now: t0.Add(time.Duration(i) * time.Second)})
		if err != nil {
			t.Fatal(err)
		}
		h := snap.Header
		if h.Branch != "main" || h.Version != "v1.0.0+2" || !h.HasUpstream || h.Ahead != 2 || h.Behind != 1 ||
			h.Dirty != 4 || !h.HasDisk || h.MinFreeDiskGB != 5 {
			t.Fatalf("load %d: header %+v", i, h)
		}
	}
	if f.describes != 1 {
		t.Errorf("git read %d times for two loads, want 1", f.describes)
	}
	snap, err := LoadWith(repo, Options{Now: t0})
	if err != nil || snap.Header != (Header{}) || snap.Err != "" {
		t.Errorf("nil source: header %+v, err %v, Err %q; want the zero header", snap.Header, err, snap.Err)
	}
	bad := NewHeaderCache(&fakeReader{failGit: true, failDisk: true})
	snap, err = LoadWith(repo, Options{Header: bad, Now: t0})
	if err != nil || snap.Err != "" || snap.Header.Branch != "" || snap.Header.HasDisk {
		t.Errorf("failing source: %+v, %v", snap, err)
	}
}

func doneTask(id, finished string) ledger.Task {
	return ledger.Task{ID: id, Status: "done", FinishedAt: sql.NullString{String: finished, Valid: finished != ""}}
}

func testEvent(id int64, task, line string) ledger.Event {
	return ledger.Event{ID: id, Task: task, Kind: "test", Line: line}
}

// TestLastLandedTest: the test event of the task that reached done last decides.
func TestLastLandedTest(t *testing.T) {
	tasks := []ledger.Task{
		doneTask("T-1", "2026-11-13T09:00:00Z"),
		doneTask("T-2", "2026-11-13T09:30:00Z"),
		{ID: "T-3", Status: "working"},
	}
	events := map[string][]ledger.Event{
		"T-1": {testEvent(1, "T-1", "pass: go test ./...")},
		"T-2": {testEvent(2, "T-2", "fail: go test"), testEvent(3, "T-2", "pass: go test ./...")},
		"T-3": {testEvent(4, "T-3", "fail: go test")},
	}
	if got := Build("/r", tasks, nil, events).Header.Test; got != TestPass {
		t.Errorf("last landed T-2 passed its last test: %q", got)
	}
	events["T-2"] = []ledger.Event{testEvent(2, "T-2", "pass: x"), testEvent(3, "T-2", "scope: fail: a.go")}
	if got := Build("/r", tasks, nil, events).Header.Test; got != TestFail {
		t.Errorf("last landed T-2 failed its last test: %q", got)
	}
	// By end time, not by id: T-1 finished last.
	tasks[0].FinishedAt = sql.NullString{String: "2026-11-13T09:45:00Z", Valid: true}
	if got := Build("/r", tasks, nil, events).Header.Test; got != TestPass {
		t.Errorf("T-1 finished last and passed: %q", got)
	}
	// No landed task: no result.
	if got := Build("/r", []ledger.Task{{ID: "T-3", Status: "working"}}, nil, events).Header.Test; got != "" {
		t.Errorf("no landed task: %q", got)
	}
}

// TestLastLandedTestLastRun: the last-run lines on an unmoved base or head end
// in the passed suffix and read as pass, and their red lines read as fail.
func TestLastLandedTestLastRun(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{"land pass", "land: last run on this computer at main 1592216; the tests passed on the merge", TestPass},
		{"apply pass", "apply: last run on this computer at main 1592216; the tests passed on the merge", TestPass},
		{"land fail", "land: last run on this computer failed, main 1592216: go test ./...", TestFail},
		{"apply fail", "apply: last run on this computer failed on main at 1592216: go test ./...", TestFail},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tasks := []ledger.Task{doneTask("T-1", "2026-11-13T09:00:00Z")}
			events := map[string][]ledger.Event{"T-1": {testEvent(1, "T-1", tc.line)}}
			if got := Build("/r", tasks, nil, events).Header.Test; got != tc.want {
				t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

// TestLastLandedTestLand: land lines and reviewer notes decide as documented.
func TestLastLandedTestLand(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{"land pass, base main", []string{"land: main moved to 1592216; the tests passed on the merge"}, TestPass},
		{"land pass, base trunk", []string{"land: trunk moved to 1592216; the tests passed on the merge"}, TestPass},
		{"land fail", []string{"land: tests fail on the merge with main 1592216: go test ./..."}, TestFail},
		{"apply pass", []string{"apply: main at 1592216 is not the fork; the tests passed on the merge"}, TestPass},
		{"apply fail", []string{"apply: tests fail on main at 1592216: go test ./..."}, TestFail},
		{"pass before reviewer note", []string{"pass: go test ./...", "scope: tests for the reviewer: a_test.go"}, TestPass},
		{"fail before reviewer note", []string{"fail: go test", "scope: tests for the reviewer: a_test.go"}, TestFail},
		{"only reviewer note", []string{"scope: tests for the reviewer: a_test.go"}, ""},
	}
	for _, tc := range tests {
		var ev []ledger.Event
		for i, line := range tc.lines {
			ev = append(ev, testEvent(int64(i+1), "T-1", line))
		}
		tasks := []ledger.Task{doneTask("T-1", "2026-11-13T09:00:00Z")}
		got := Build("/r", tasks, nil, map[string][]ledger.Event{"T-1": ev}).Header.Test
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
