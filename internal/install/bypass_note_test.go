package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// bypassNoteLine is the note of an unaccepted profile, with the prefix the
// printed command needs.
func bypassNoteLine(prefix string) string {
	return "note: anjir2 starts Claude workers with --dangerously-skip-permissions. " +
		"Claude asks once per profile to accept that mode, and a worker pane waits on that question. " +
		"Accept it before your first run: " + prefix + "claude --dangerously-skip-permissions, " +
		"answer 'Yes, I accept', then /exit.\n"
}

// settingsProfile makes a Claude profile folder with the given settings.json
// content, and returns the Dirs install would use.
func settingsProfile(t *testing.T, content string) (Dirs, string) {
	t.Helper()
	d := Dirs{Home: t.TempDir()}
	profile := claudeTarget(d)
	if err := makeDirs(profile); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(profile, "settings.json")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return d, path
}

// TestInstallBypassNote: the note names the command that records the
// acceptance, prints nothing when the profile records it, and writes no file.
func TestInstallBypassNote(t *testing.T) {
	t.Run("key missing, absent file", func(t *testing.T) {
		d, path := settingsProfile(t, "")
		before := dirTimes(t, d.Home)
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		if got, want := out.String(), bypassNoteLine(""); got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("the note created %s: %v", path, err)
		}
		checkTimes(t, before, dirTimes(t, d.Home))
	})

	t.Run("fresh profile, no folder and no settings", func(t *testing.T) {
		d := Dirs{Home: t.TempDir()}
		before := dirTimes(t, d.Home)
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}, DryRun: true}, &out)
		if got, want := out.String(), bypassNoteLine(""); got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
		if _, err := os.Lstat(claudeTarget(d)); !os.IsNotExist(err) {
			t.Errorf("the note created %s: %v", claudeTarget(d), err)
		}
		checkTimes(t, before, dirTimes(t, d.Home))
	})

	t.Run("key missing, empty object", func(t *testing.T) {
		d, _ := settingsProfile(t, "{}")
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		if got, want := out.String(), bypassNoteLine(""); got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
	})

	t.Run("key true prints nothing", func(t *testing.T) {
		d, path := settingsProfile(t, `{"skipDangerousModePermissionPrompt": true}`)
		before := dirTimes(t, d.Home)
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		if out.String() != "" {
			t.Errorf("output = %q, want nothing for an accepted profile", out.String())
		}
		checkTimes(t, before, dirTimes(t, d.Home))
		if b, err := os.ReadFile(path); err != nil || string(b) != `{"skipDangerousModePermissionPrompt": true}` {
			t.Errorf("settings changed: %q, %v", b, err)
		}
	})

	t.Run("key false prints the note", func(t *testing.T) {
		d, _ := settingsProfile(t, `{"skipDangerousModePermissionPrompt": false}`)
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		if got, want := out.String(), bypassNoteLine(""); got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
	})

	t.Run("invalid JSON is not checked", func(t *testing.T) {
		d, path := settingsProfile(t, "not json")
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		want := "note: Claude bypass-mode acceptance not checked (" + ShellPath(path) + ": "
		if got := out.String(); !strings.HasPrefix(got, want) {
			t.Errorf("output = %q, want it to start with %q", got, want)
		}
	})

	t.Run("null top level is not checked", func(t *testing.T) {
		d, path := settingsProfile(t, "null")
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		want := "note: Claude bypass-mode acceptance not checked (" + ShellPath(path) + ": the top level is not a JSON object)\n"
		if got := out.String(); got != want {
			t.Errorf("output = %q, want it to start with %q", got, want)
		}
	})

	t.Run("symlinked settings are followed", func(t *testing.T) {
		d, path := settingsProfile(t, "")
		elsewhere := filepath.Join(t.TempDir(), "real-settings.json")
		if err := os.WriteFile(elsewhere, []byte(`{"skipDangerousModePermissionPrompt": true}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, path); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		if out.String() != "" {
			t.Errorf("output = %q, want nothing when the linked file records the acceptance", out.String())
		}

		if err := os.WriteFile(elsewhere, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		if got, want := out.String(), bypassNoteLine(""); got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
	})

	t.Run("dry-run reads the same", func(t *testing.T) {
		d, _ := settingsProfile(t, "{}")
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}, DryRun: true}, &out)
		if got, want := out.String(), bypassNoteLine(""); got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
	})

	t.Run("dest", func(t *testing.T) {
		d, _ := settingsProfile(t, "{}")
		var out strings.Builder
		OfferBypassNote(d, Options{Dest: t.TempDir()}, &out)
		if out.String() != "" {
			t.Errorf("output = %q, want nothing for --dest", out.String())
		}
	})

	t.Run("inherited CLAUDE_CONFIG_DIR on the default target", func(t *testing.T) {
		d, _ := settingsProfile(t, "{}")
		d.InheritedConfigDir = filepath.Join(t.TempDir(), "bench")
		var out strings.Builder
		OfferBypassNote(d, Options{Names: []string{"claude"}}, &out)
		prefix := "CLAUDE_CONFIG_DIR=" + ShellPath(claudeTarget(d)) + " "
		if got, want := out.String(), bypassNoteLine(prefix); got != want {
			t.Errorf("output = %q, want %q", got, want)
		}
	})
}

// dirTimes records the modification time of every entry under dir, the folder
// itself included, so a test can prove a read wrote nothing.
func dirTimes(t *testing.T, dir string) map[string]time.Time {
	t.Helper()
	times := map[string]time.Time{}
	err := filepath.Walk(dir, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		times[path] = fi.ModTime()
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return times
}

// checkTimes compares two snapshots of dirTimes.
func checkTimes(t *testing.T, before, after map[string]time.Time) {
	t.Helper()
	for path, was := range before {
		now, ok := after[path]
		if !ok {
			t.Errorf("%s is gone", path)
			continue
		}
		if !now.Equal(was) {
			t.Errorf("%s changed at %v, was %v", path, now, was)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("%s was created", path)
		}
	}
}
