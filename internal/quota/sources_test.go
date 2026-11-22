package quota

import (
	"os"
	"path/filepath"
	"testing"
)

// writePiModels writes pi's models.json under home and returns its path.
func writePiModels(t *testing.T, home, doc string) string {
	t.Helper()
	path := filepath.Join(home, ".pi", "agent", "models.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	return writeFixture(t, path, doc)
}

func TestPiSourcesShape(t *testing.T) {
	home := "/h"
	got := PiSources(home)
	if len(got) != 2 {
		t.Fatalf("got %d providers, want kenari and zai only: %v", len(got), got)
	}
	file := filepath.Join(home, ".pi", "agent", "models.json")
	for _, provider := range []string{"kenari", "zai"} {
		harnesses, ok := got[provider]
		if !ok {
			t.Fatalf("no built-in source for %s", provider)
		}
		if len(harnesses) != 1 {
			t.Fatalf("%s: got %v, want pi only", provider, harnesses)
		}
		src, ok := harnesses["pi"]
		if !ok {
			t.Fatalf("%s: no pi source: %v", provider, harnesses)
		}
		wantToken := "providers." + provider + ".apiKey"
		if src.File != file || src.Token != wantToken || !src.PiKey {
			t.Fatalf("%s: got %+v, want file %s, token %s and PiKey", provider, src, file, wantToken)
		}
		if src.KeyFile != "" || src.Env != "" || src.Expires != "" || len(src.ConfigDirs) != 0 {
			t.Fatalf("%s: got %+v, want the file and token kind only", provider, src)
		}
	}
}
