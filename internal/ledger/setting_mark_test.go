package ledger

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMarkSetting: MarkSetting and UnmarkSetting write an existing ledger and
// never create one; UnmarkSetting deletes only its own value, so a newer value
// written in between stays.
func TestMarkSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".anjir2", "ledger.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := MarkSetting(path, "k", "v1"); err == nil {
		t.Error("MarkSetting on a missing ledger: no error")
	}
	if _, err := UnmarkSetting(path, "k", "v1"); err == nil {
		t.Error("UnmarkSetting on a missing ledger: no error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a missing ledger was created: %v", err)
	}
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	value := func() string {
		t.Helper()
		v, _, err := l.Setting("k")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if err := MarkSetting(path, "k", "v1"); err != nil || value() != "v1" {
		t.Fatalf("mark v1: err %v, value %q", err, value())
	}
	if err := MarkSetting(path, "k", "v2"); err != nil {
		t.Fatal(err)
	}
	if gone, err := UnmarkSetting(path, "k", "v1"); err != nil || gone || value() != "v2" {
		t.Errorf("unmark v1 after v2: deleted %v, err %v, value %q; want v2 kept", gone, err, value())
	}
	if gone, err := UnmarkSetting(path, "k", "v2"); err != nil || !gone || value() != "" {
		t.Errorf("unmark v2: deleted %v, err %v, value %q; want the row gone", gone, err, value())
	}
	if gone, err := UnmarkSetting(path, "k", "v2"); err != nil || gone {
		t.Errorf("unmark again: deleted %v, err %v; want nothing deleted", gone, err)
	}
}
