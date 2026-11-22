package board

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fakeReader is a HeaderReader that counts its reads and can fail them.
type fakeReader struct {
	describes, branches, aheads, dirties, frees int
	failGit, failDisk                           bool
	detached                                    bool
	noTag                                       bool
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
	if f.failGit {
		return 0, errors.New("status failed")
	}
	return 4, nil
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
		if h.Branch != "main" || h.Dirty != 4 || !h.HasDisk {
			t.Fatalf("frame %d: header %+v", i, h)
		}
	}
	if f.describes != 1 || f.dirties != 1 || f.aheads != 1 || f.branches != 1 {
		t.Fatalf("5 frames in 4 s: git read %d/%d/%d/%d times, want once", f.describes, f.branches, f.aheads, f.dirties)
	}
	c.get("/r", t0.Add(5*time.Second))
	if f.describes != 2 || f.dirties != 2 {
		t.Fatalf("after 5 s: describes %d, dirties %d, want 2", f.describes, f.dirties)
	}
	c.get("/r", t0.Add(9*time.Second))
	if f.describes != 2 {
		t.Fatalf("4 s after the second read: describes %d, want 2", f.describes)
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
	if h.Version != "" || h.Branch != "" || h.HasUpstream || h.Dirty != 0 || !h.HasDisk || h.DiskFree != 18<<30 {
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
