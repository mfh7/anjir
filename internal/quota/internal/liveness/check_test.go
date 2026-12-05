package liveness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// askCounter is an Ask that counts its calls and always gives the same answer.
type askCounter struct {
	usable bool
	reason string
	plan   string
	org    string
	ok     bool
	calls  int
}

func (a *askCounter) ask() (bool, string, string, string, bool) {
	a.calls++
	return a.usable, a.reason, a.plan, a.org, a.ok
}

// checkPath is a liveness file path in a fresh temp dir.
func checkPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "lane-liveness.json")
}

// sameEntry reports whether two entries hold the same verdict and instant.
func sameEntry(got, want Entry) bool {
	return got.Usable == want.Usable && got.Reason == want.Reason && got.CheckedAt.Equal(want.CheckedAt)
}

func TestLivenessCheckCached(t *testing.T) {
	path := checkPath(t)
	cached := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow.Add(-5 * time.Hour)}
	if err := Put(path, "claude:a", cached); err != nil {
		t.Fatalf("Put: %v", err)
	}
	ask := &askCounter{usable: true, ok: true}
	if got := Check(path, "claude:a", testNow, ask.ask); !sameEntry(got, cached) {
		t.Errorf("Check = %+v, want the cached %+v", got, cached)
	}
	if ask.calls != 0 {
		t.Errorf("ask called %d times, want none inside the TTL", ask.calls)
	}

	// Exactly TTL old is stale: v1 tests now - checked_at < LIVENESS_TTL.
	path = checkPath(t)
	stale := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow.Add(-TTL)}
	if err := Put(path, "claude:a", stale); err != nil {
		t.Fatalf("Put: %v", err)
	}
	ask = &askCounter{usable: true, ok: true}
	fresh := Entry{Usable: true, CheckedAt: testNow}
	if got := Check(path, "claude:a", testNow, ask.ask); !sameEntry(got, fresh) {
		t.Errorf("Check = %+v, want the asked %+v", got, fresh)
	}
	if ask.calls != 1 {
		t.Errorf("ask called %d times at exactly the TTL, want once", ask.calls)
	}
	if got := Load(path)["claude:a"]; !sameEntry(got, fresh) {
		t.Errorf("Load = %+v, want the new entry %+v", got, fresh)
	}
}

func TestLivenessCheckAsks(t *testing.T) {
	path := checkPath(t)
	// The clock carries a sub-second part, which the entry drops.
	now := testNow.Add(500 * time.Millisecond)
	want := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow}
	ask := &askCounter{usable: want.Usable, reason: want.Reason, ok: true}

	if got := Check(path, "claude:a", now, ask.ask); !sameEntry(got, want) {
		t.Errorf("Check = %+v, want %+v", got, want)
	}
	if ask.calls != 1 {
		t.Errorf("ask called %d times with no cache, want once", ask.calls)
	}
	if got := Load(path)["claude:a"]; !sameEntry(got, want) {
		t.Errorf("Load = %+v, want the written entry %+v", got, want)
	}

	// An hour later the entry stands and nothing asks again.
	if got := Check(path, "claude:a", now.Add(time.Hour), ask.ask); !sameEntry(got, want) {
		t.Errorf("Check an hour later = %+v, want %+v", got, want)
	}
	if ask.calls != 1 {
		t.Errorf("ask called %d times inside the TTL, want once", ask.calls)
	}
}

func TestLivenessCheckFailOpen(t *testing.T) {
	path := checkPath(t)
	ask := &askCounter{ok: false}

	// No answer and no cache: usable with no instant, and nothing written.
	got := Check(path, "claude:a", testNow, ask.ask)
	if ask.calls != 1 {
		t.Errorf("ask called %d times, want once", ask.calls)
	}
	if !got.Usable || got.Reason != "" || !got.CheckedAt.IsZero() {
		t.Errorf("Check = %+v, want usable with no reason and no instant", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("stat of the file = %v, want not-exist: no answer writes nothing", err)
	}

	// A cached answer of any age stands when the ask gives no answer.
	old := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow.Add(-30 * time.Hour)}
	if err := Put(path, "claude:a", old); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if got := Check(path, "claude:a", testNow, ask.ask); !sameEntry(got, old) {
		t.Errorf("Check = %+v, want the cached %+v", got, old)
	}
	if ask.calls != 2 {
		t.Errorf("ask called %d times, want twice", ask.calls)
	}
	if got := Load(path)["claude:a"]; !sameEntry(got, old) {
		t.Errorf("Load = %+v, want the cached entry %+v", got, old)
	}
}

// TestLivenessCheckWriteFails pins that a write which cannot happen costs the
// answer nothing: Check returns the asked entry, as v1 skips a failed write.
func TestLivenessCheckWriteFails(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular")
	writeFile(t, regular, "x")
	path := filepath.Join(regular, "lane-liveness.json")

	ask := &askCounter{usable: false, reason: "subscription_status=canceled", ok: true}
	want := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow}
	if got := Check(path, "claude:a", testNow, ask.ask); !sameEntry(got, want) {
		t.Errorf("Check = %+v, want the asked %+v", got, want)
	}
	if ask.calls != 1 {
		t.Errorf("ask called %d times, want once", ask.calls)
	}
	if got := Load(path); len(got) != 0 {
		t.Errorf("Load = %+v, want empty", got)
	}
}

// TestLivenessPlan: an asked plan is cached with the verdict and comes back from
// the cache; an entry without a plan, or with a plan that is not a string, is
// valid and has none, and an empty plan writes no plan key.
func TestLivenessPlan(t *testing.T) {
	path := checkPath(t)
	ask := &askCounter{usable: true, plan: "max_5x", ok: true}
	if got := Check(path, "claude:a", testNow, ask.ask); got.Plan != "max_5x" {
		t.Fatalf("Check = %+v, want plan max_5x", got)
	}
	ask = &askCounter{usable: true, plan: "other", ok: true}
	if got := Check(path, "claude:a", testNow.Add(time.Hour), ask.ask); got.Plan != "max_5x" || ask.calls != 0 {
		t.Fatalf("cached Check = %+v after %d asks, want plan max_5x and no ask", got, ask.calls)
	}
	data, err := os.ReadFile(path)
	want := fmt.Sprintf(`{"claude:a":{"usable":true,"reason":"","checked_at":%d,"plan":"max_5x"}}`, testNow.Unix())
	if err != nil || string(data) != want {
		t.Fatalf("file = %s, %v; want %s", data, err, want)
	}

	// A plan over maxPlan bytes is stored as "", and the other verdicts stay.
	ask = &askCounter{usable: true, plan: strings.Repeat("<", maxPlan+1), ok: true}
	if got := Check(path, "claude:b", testNow, ask.ask); got.Plan != "" || !got.Usable {
		t.Fatalf("oversized Check = %+v, want usable with no plan", got)
	}
	ask = &askCounter{usable: true, plan: strings.Repeat("p", maxPlan), ok: true}
	if got := Check(path, "claude:c", testNow, ask.ask); got.Plan != strings.Repeat("p", maxPlan) {
		t.Fatalf("Check at maxPlan = %+v, want the plan kept", got)
	}
	all := Load(path)
	if len(all) != 3 || all["claude:a"].Plan != "max_5x" || all["claude:b"].Plan != "" || !all["claude:b"].Usable {
		t.Fatalf("Load = %+v, want three entries, b with no plan", all)
	}

	writeFile(t, path, `{"old":{"usable":true,"reason":"","checked_at":1},`+
		`"num":{"usable":true,"reason":"","checked_at":1,"plan":5}}`)
	got := Load(path)
	if e, ok := got["old"]; !ok || e.Plan != "" {
		t.Errorf("old = %+v ok %v, want valid with no plan", e, ok)
	}
	if e, ok := got["num"]; !ok || e.Plan != "" {
		t.Errorf("num = %+v ok %v, want valid with no plan", e, ok)
	}

	path = checkPath(t)
	if err := Put(path, "z", Entry{Usable: true, CheckedAt: testNow}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "plan") {
		t.Errorf("file = %s, want no plan key for an empty plan", data)
	}
}

// TestLivenessOrg: an asked organization name is cached after the plan and
// comes back from the cache; one over maxPlan bytes is stored as ""; an entry
// without org, or with an org that is not a string, is valid and has none.
func TestLivenessOrg(t *testing.T) {
	path := checkPath(t)
	ask := &askCounter{usable: true, plan: "max_5x", org: "Team 1", ok: true}
	if got := Check(path, "claude:a", testNow, ask.ask); got.Org != "Team 1" || got.Plan != "max_5x" {
		t.Fatalf("Check = %+v, want org Team 1 and plan max_5x", got)
	}
	ask = &askCounter{usable: true, org: "Other", ok: true}
	if got := Check(path, "claude:a", testNow.Add(time.Hour), ask.ask); got.Org != "Team 1" || ask.calls != 0 {
		t.Fatalf("cached Check = %+v after %d asks, want org Team 1 and no ask", got, ask.calls)
	}
	data, err := os.ReadFile(path)
	want := fmt.Sprintf(`{"claude:a":{"usable":true,"reason":"","checked_at":%d,"plan":"max_5x","org":"Team 1"}}`, testNow.Unix())
	if err != nil || string(data) != want {
		t.Fatalf("file = %s, %v; want %s", data, err, want)
	}
	ask = &askCounter{usable: true, org: strings.Repeat("<", maxPlan+1), ok: true}
	if got := Check(path, "claude:b", testNow, ask.ask); got.Org != "" || !got.Usable {
		t.Fatalf("oversized Check = %+v, want usable with no org", got)
	}
	writeFile(t, path, `{"old":{"usable":true,"reason":"","checked_at":1},`+
		`"num":{"usable":true,"reason":"","checked_at":1,"org":5}}`)
	for key, e := range Load(path) {
		if e.Org != "" {
			t.Errorf("%s = %+v, want no org", key, e)
		}
	}
	if n := len(Load(path)); n != 2 {
		t.Errorf("Load kept %d entries, want 2", n)
	}
}
