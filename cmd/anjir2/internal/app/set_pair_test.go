package app_test

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestSetIfUnchangedChecksEachKey: the pair goes through Set's checks first,
// so a pair with an unknown seat stores neither key; a valid unchanged pair
// stores both.
func TestSetIfUnchangedChecksEachKey(t *testing.T) {
	a, repo := setRepo(t)
	unset := []app.SettingState{{Key: "seat.code-writer.harness"}, {Key: "seat.code-writer.model"}}
	_, _, err := a.SetIfUnchanged(repo, unset, map[string]string{"seat.code-writer.harness": "pi", "seat.nobody.model": "m"})
	if err == nil || !strings.Contains(err.Error(), `unknown seat "nobody"`) {
		t.Fatalf("SetIfUnchanged = %v; want the unknown-seat refusal", err)
	}
	if _, ok, _ := a.Get(repo, "seat.code-writer.harness"); ok {
		t.Error("seat.code-writer.harness stored with a refused pair")
	}
	if _, ok, err := a.SetIfUnchanged(repo, unset, map[string]string{"seat.code-writer.harness": "pi", "seat.code-writer.model": "m"}); err != nil || !ok {
		t.Fatalf("SetIfUnchanged = %v, %v; want stored", ok, err)
	}
	for k, want := range map[string]string{"seat.code-writer.harness": "pi", "seat.code-writer.model": "m"} {
		if v, _, _ := a.Get(repo, k); v != want {
			t.Errorf("%s = %q; want %q", k, v, want)
		}
	}
}
