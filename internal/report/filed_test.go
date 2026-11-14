package report

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// filedInbox writes the given file names into the inbox folder of task and
// returns the directory.
func filedInbox(t *testing.T, task string, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	folder := filepath.Join(dir, task)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("x"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

// TestFiled is the table of the inbox rule a resume and the watchdog share: a
// report counts for its role whether it is consumed or not, only when its
// stamp is at or after the start, and a name that does not parse is ignored.
func TestFiled(t *testing.T) {
	start := time.Unix(0, 2000)
	before := "1000"
	after := "3000"
	at := "2000"

	cases := []struct {
		name  string
		task  string
		names []string
		role  string
		since time.Time
		want  bool
	}{
		{name: "unconsumed worker report after the start", names: []string{after + ".txt"}, want: true},
		{name: "consumed worker report after the start", names: []string{after + ".read"}, want: true},
		{name: "worker report before the start", names: []string{before + ".txt"}, want: false},
		{name: "consumed worker report before the start", names: []string{before + ".read"}, want: false},
		{name: "stamp exactly at the start", names: []string{at + ".txt"}, want: true},
		{name: "unconsumed reviewer report", names: []string{after + ".reviewer.txt"}, role: "reviewer", want: true},
		{name: "consumed reviewer report", names: []string{after + ".reviewer.read"}, role: "reviewer", want: true},
		{name: "reviewer report before the start", names: []string{before + ".reviewer.txt"}, role: "reviewer", want: false},
		{name: "worker report is not a reviewer report", names: []string{after + ".txt"}, role: "reviewer", want: false},
		{name: "reviewer report is not a worker report", names: []string{after + ".reviewer.txt"}, want: false},
		{name: "another role is not a reviewer report", names: []string{after + ".other.txt"}, role: "reviewer", want: false},
		{name: "unparsable stamp", names: []string{"abc.txt"}, want: false},
		{name: "unparsable consumed stamp", names: []string{"abc.read"}, want: false},
		{name: "negative stamp", names: []string{"-5.txt"}, want: false},
		{name: "no extension", names: []string{after}, want: false},
		{name: "a directory is ignored", names: []string{after + ".txt"}, want: false},
		{name: "no report at all", want: false},
		{name: "missing task folder", task: "T-missing", names: []string{after + ".txt"}, want: false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			task := c.task
			if task == "" {
				task = "T-1"
			}
			names := c.names
			if c.name == "a directory is ignored" {
				names = nil
			}
			dir := filedInbox(t, task, names...)
			if c.name == "missing task folder" {
				if err := os.RemoveAll(filepath.Join(dir, task)); err != nil {
					t.Fatalf("RemoveAll: %v", err)
				}
			}
			if c.name == "a directory is ignored" {
				if err := os.Mkdir(filepath.Join(dir, task, after+".txt"), 0o755); err != nil {
					t.Fatalf("Mkdir: %v", err)
				}
			}
			if got := Filed(dir, task, c.role, start); got != c.want {
				t.Fatalf("Filed(%q, %q, %v) = %v, want %v", task, c.role, start, got, c.want)
			}
		})
	}
}
