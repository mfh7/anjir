package ledger

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestReplaceSettingsIsAtomicAndSettingsIsOneSnapshot(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	keys := []string{"a", "b", "c"}

	// A refused write rolls the whole replacement back.
	if err := l.ReplaceSettings(map[string]string{"a": "1", "b": "1", "c": "1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := l.db.Exec(`CREATE TRIGGER refuse_b BEFORE INSERT ON settings WHEN NEW.key = 'b' AND NEW.value = 'bad' BEGIN SELECT RAISE(ABORT, 'refused'); END`); err != nil {
		t.Fatal(err)
	}
	if err := l.ReplaceSettings(map[string]string{"a": "2", "b": "bad", "c": "2"}, nil); err == nil {
		t.Fatal("want the refused write to fail")
	}
	got, err := l.Settings(keys...)
	if err != nil || got["a"] != "1" || got["b"] != "1" || got["c"] != "1" {
		t.Fatalf("after a failed replace: %v, %v; want all old values", got, err)
	}

	// Concurrent replacement: a reader never sees a mix.
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			v := string(rune('x' + i%2))
			_ = l.ReplaceSettings(map[string]string{"a": v, "b": v, "c": v}, nil)
		}
	}()
	for i := 0; i < 300; i++ {
		s, err := l.Settings(keys...)
		if err != nil {
			t.Fatal(err)
		}
		if s["a"] != s["b"] || s["b"] != s["c"] {
			t.Fatalf("mixed snapshot %v", s)
		}
	}
	close(stop)
	wg.Wait()

	if err := l.ReplaceSettings(nil, keys); err != nil {
		t.Fatal(err)
	}
	if s, _ := l.Settings(keys...); len(s) != 0 {
		t.Errorf("after delete: %v", s)
	}
}
