package quota

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

// failRequestTransport fails the test on any HTTP request.
type failRequestTransport struct{ t *testing.T }

func (f failRequestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Fatalf("unexpected HTTP request to %s", r.URL)
	return nil, errors.New("unexpected request")
}

// TestMachineExpiredCanceledLogin: an expired Claude login with a stored not
// usable profile answer reads ended in Machine on the harness path and on a
// named account, at any age; a usable entry, no entry and a broken liveness
// file leave it login-expired. The read changes no byte of the liveness file
// and asks no HTTP client.
func TestMachineExpiredCanceledLogin(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		writeFile bool
		content   func(key string) []byte
		ended     bool
	}{
		{
			name:      "not usable",
			writeFile: true,
			content: func(key string) []byte {
				return livenessJSON(t, key, false, testNow)
			},
			ended: true,
		},
		{
			name:      "not usable a month old",
			writeFile: true,
			content: func(key string) []byte {
				return livenessJSON(t, key, false, testNow.Add(-30*24*time.Hour))
			},
			ended: true,
		},
		{
			name:      "usable",
			writeFile: true,
			content: func(key string) []byte {
				return livenessJSON(t, key, true, testNow)
			},
		},
		{
			name:      "absent entry",
			writeFile: true,
			content: func(string) []byte {
				return []byte("{}")
			},
		},
		{
			name: "no liveness file",
		},
		{
			name:      "broken file",
			writeFile: true,
			content: func(string) []byte {
				return []byte(`{"claude:broken":`)
			},
		},
	}
	for _, path := range []string{"harness", "named account"} {
		for _, tc := range cases {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				home := t.TempDir()
				dir := filepath.Join(home, "profile")
				writeClaudeLogin(t, dir, "expired-token", time.Now().Add(-time.Hour))
				livePath := filepath.Join(home, ".anjir2", "lane-liveness.json")
				key := "claude:" + filepath.Clean(dir)
				if tc.writeFile {
					if err := os.MkdirAll(filepath.Dir(livePath), 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(livePath, tc.content(key), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				var before []byte
				if tc.writeFile {
					var err error
					if before, err = os.ReadFile(livePath); err != nil {
						t.Fatal(err)
					}
				}

				client := &http.Client{Transport: failRequestTransport{t}}
				kc := newClaudeKeychain()
				fetch := AnthropicGatedFetcher(client, "https://claude.invalid/usage",
					filepath.Join(home, ".claude"), kc.read,
					ClaudeGate{Client: client, URL: "https://claude.invalid/profile",
						Path: livePath, Now: func() time.Time { return testNow }})
				var s Settings
				account := "claude:a"
				if path == "harness" {
					s = Settings{Credentials: map[string]map[string]CredentialSource{
						"anthropic": {"claude": {ConfigDirs: []string{dir}}},
					}}
				} else {
					account = "A"
					s = Settings{Accounts: map[string]map[string]CredentialSource{
						"anthropic": {"A": {ConfigDirs: []string{dir}}},
					}}
				}
				b := &Builtin{
					Settings: s,
					Fetchers: map[string]Fetcher{"anthropic": fetch},
					Now:      func() time.Time { return testNow },
				}

				var lines []Line
				for _, l := range b.Machine(ctx) {
					if l.Lane == "claude" {
						lines = append(lines, l)
					}
				}
				if len(lines) != 1 {
					t.Fatalf("claude rows = %+v, want one", lines)
				}
				l := lines[0]
				want := "lane=claude account=" + account + " window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=login-expired"
				wantPlainOnly := false
				wantEnded := false
				if tc.ended {
					wantEnded = true
					if path == "harness" {
						want = "lane=claude account=" + account + " window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=not-subscribed"
						wantPlainOnly = true
					}
				}
				if got := l.String(); got != want {
					t.Errorf("row = %q, want %q", got, want)
				}
				if l.Ended != wantEnded {
					t.Errorf("Ended = %v, want %v", l.Ended, wantEnded)
				}
				if l.PlainOnly != wantPlainOnly {
					t.Errorf("PlainOnly = %v, want %v", l.PlainOnly, wantPlainOnly)
				}

				if tc.writeFile {
					after, err := os.ReadFile(livePath)
					if err != nil {
						t.Fatal(err)
					}
					if string(after) != string(before) {
						t.Errorf("liveness file changed from %q to %q", before, after)
					}
				} else if _, err := os.Stat(livePath); !os.IsNotExist(err) {
					t.Errorf("liveness file appeared: %v", err)
				}
			})
		}
	}
}

// livenessJSON builds a liveness file with one entry for key.
func livenessJSON(t *testing.T, key string, usable bool, checkedAt time.Time) []byte {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		key: map[string]any{
			"usable":     usable,
			"reason":     "subscription_status=canceled",
			"checked_at": checkedAt.Unix(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestReadExpiredCanceledLogin: Read and ReadHome of an expired login whose
// stored profile answer is not usable keep the login-expired error, not an
// ended reading at 0 percent and no note, and ask no HTTP client.
func TestReadExpiredCanceledLogin(t *testing.T) {
	ctx := context.Background()
	resetInactiveNotes()
	home := t.TempDir()
	dir := filepath.Join(home, "profile")
	writeClaudeLogin(t, dir, "expired-token", time.Now().Add(-time.Hour))
	livePath := filepath.Join(home, ".anjir2", "lane-liveness.json")
	if err := os.MkdirAll(filepath.Dir(livePath), 0o700); err != nil {
		t.Fatal(err)
	}
	key := "claude:" + filepath.Clean(dir)
	if err := os.WriteFile(livePath, livenessJSON(t, key, false, testNow), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Settings{Credentials: map[string]map[string]CredentialSource{
		"anthropic": {"claude": {ConfigDirs: []string{dir}}},
	}}
	newBuiltin := func(notes *[]string) *Builtin {
		client := &http.Client{Transport: failRequestTransport{t}}
		kc := newClaudeKeychain()
		fetch := AnthropicGatedFetcher(client, "https://claude.invalid/usage",
			filepath.Join(home, ".claude"), kc.read,
			ClaudeGate{Client: client, URL: "https://claude.invalid/profile",
				Path: livePath, Now: func() time.Time { return testNow }})
		b := &Builtin{
			Settings:  s,
			Fetchers:  map[string]Fetcher{"anthropic": fetch},
			Now:       func() time.Time { return testNow },
			StaleNote: func(note string) { *notes = append(*notes, note) },
		}
		return b
	}
	check := func(t *testing.T, r Reading, checked bool, err error, notes []string) {
		t.Helper()
		if r != (Reading{}) || !checked {
			t.Errorf("Read = %+v checked %v, want an unreadable read", r, checked)
		}
		if !errors.Is(err, ErrLoginExpired) || Reason(err) != "login-expired" {
			t.Errorf("err = %v, want ErrLoginExpired", err)
		}
		if !errors.Is(err, ErrLoginEnded) {
			t.Errorf("err = %v, want ErrLoginEnded too", err)
		}
		if errors.Is(err, ErrNotUsable) {
			t.Errorf("err = %v, want not ErrNotUsable", err)
		}
		if len(notes) != 0 {
			t.Errorf("notes = %q, want none", notes)
		}
	}

	t.Run("Read", func(t *testing.T) {
		var notes []string
		b := newBuiltin(&notes)
		r, checked, err := b.Read(ctx, config.Lane{Harness: "claude", Model: "sonnet"})
		check(t, r, checked, err, notes)
	})
	t.Run("ReadHome", func(t *testing.T) {
		var notes []string
		b := newBuiltin(&notes)
		r, checked, err := b.ReadHome(ctx, config.Lane{Harness: "claude", Model: "sonnet"}, dir)
		check(t, r, checked, err, notes)
	})
}
