package ledger

import (
	"testing"
	"time"
)

// TestDeleteUnclaimed: a live claim is kept and its expiry reported; an
// expired claim, a plain value with a colon and a plain value without one are
// removed; a missing key is not found; an empty key is an error.
func TestDeleteUnclaimed(t *testing.T) {
	l := openTestLedger(t)
	if won, err := l.Claim("live", "a", time.Minute); err != nil || !won {
		t.Fatalf("claim live = %v, %v", won, err)
	}
	if won, err := l.Claim("old", "a", -time.Second); err != nil || !won {
		t.Fatalf("claim old = %v, %v", won, err)
	}
	for k, v := range map[string]string{"pane": "w8:pEX", "plain": "10"} {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	deleted, found, expiry, err := l.DeleteUnclaimed("live")
	if err != nil || deleted || !found || expiry <= time.Now().Unix() {
		t.Errorf("DeleteUnclaimed live = %v, %v, %d, %v; want kept with a future expiry", deleted, found, expiry, err)
	}
	if _, ok, _ := l.Setting("live"); !ok {
		t.Error("the live claim was removed")
	}
	for _, k := range []string{"old", "pane", "plain"} {
		if deleted, found, _, err := l.DeleteUnclaimed(k); err != nil || !deleted || !found {
			t.Errorf("DeleteUnclaimed %s = %v, %v, %v; want removed", k, deleted, found, err)
		}
		if _, ok, _ := l.Setting(k); ok {
			t.Errorf("%s still stored", k)
		}
	}
	if deleted, found, _, err := l.DeleteUnclaimed("missing"); err != nil || deleted || found {
		t.Errorf("DeleteUnclaimed missing = %v, %v, %v; want not found", deleted, found, err)
	}
	if _, _, _, err := l.DeleteUnclaimed(""); err == nil {
		t.Error("DeleteUnclaimed empty key = nil error")
	}
}
