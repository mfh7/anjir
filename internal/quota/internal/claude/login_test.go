package claude

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeKeychain is the Keychain of a test: it answers every read with the same
// output and error, and records the services it was asked for.
type fakeKeychain struct {
	out      []byte
	err      error
	services []string
}

func (f *fakeKeychain) read(ctx context.Context, service string) ([]byte, error) {
	f.services = append(f.services, service)
	return f.out, f.err
}

// testNow is the clock every Login test passes, so an expiry is a literal.
func testNow() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) }

// epochMillis is an expiresAt in the milliseconds form macOS writes.
func epochMillis(at time.Time) string { return strconv.FormatInt(at.UnixMilli(), 10) }

// profile makes a profile dir and, when body is not empty, the
// .credentials.json inside it.
func profile(t *testing.T, body string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".claude")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir profile: %v", err)
	}
	if body != "" {
		writeLoginFile(t, dir, []byte(body))
	}
	return dir
}

// writeLoginFile writes the .credentials.json of dir.
func writeLoginFile(t *testing.T, dir string, body []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), body, 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}
}

// loginPath is the file both Login and the tests name in an error.
func loginPath(dir string) string { return filepath.Join(dir, ".credentials.json") }

// oauthBody is the OAuth block both a Keychain item and a credentials file
// hold; the zero time leaves expiresAt out, which is what v1 writes before a
// plan is used.
func oauthBody(token string, expires time.Time) []byte {
	if expires.IsZero() {
		return []byte(`{"claudeAiOauth":{"accessToken":"` + token + `"}}`)
	}
	return []byte(`{"claudeAiOauth":{"accessToken":"` + token + `","expiresAt":` + epochMillis(expires) + `}}`)
}

// wantError checks that err answers to want and that its text is exactly text.
func wantError(t *testing.T, err, want error, text string) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want one that is %v", err, want)
	}
	if err.Error() != text {
		t.Errorf("error text = %q, want %q", err.Error(), text)
	}
}

func TestKeychainService(t *testing.T) {
	if got := Service("/h/.claude", true); got != "Claude Code-credentials" {
		t.Errorf("default Service = %q, want the plain item", got)
	}
	// The suffix is the first 8 hex digits of the sha256 of the absolute dir
	// (v1 :139; the literal string checked, no real path hashed). Windows puts
	// a drive in front of /h/.claude-b before Abs, so the hash differs there.
	if runtime.GOOS != "windows" {
		if got := Service("/h/.claude-b", false); got != "Claude Code-credentials-67d696c2" {
			t.Errorf("Service(/h/.claude-b) = %q, want the known suffix", got)
		}
	}
	// A relative dir hashes its absolute path, not the text the caller passed.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if got, want := Service(".claude-b", false), Service(filepath.Join(wd, ".claude-b"), false); got != want {
		t.Errorf("relative Service = %q, want %q", got, want)
	}
	// The default profile ignores the dir altogether.
	if got := Service("/h/.claude-b", true); got != "Claude Code-credentials" {
		t.Errorf("default Service of another dir = %q, want the plain item", got)
	}
}

func TestLoginKeychainFirst(t *testing.T) {
	now := testNow()
	dir := profile(t, `{"claudeAiOauth":{"accessToken":"f-test"}}`)
	kc := &fakeKeychain{out: oauthBody("k-test", now.Add(time.Hour))}
	token, err := Login(context.Background(), dir, false, kc.read, now)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if token != "k-test" {
		t.Errorf("token = %q, want the Keychain one", token)
	}
	if want := Service(dir, false); len(kc.services) != 1 || kc.services[0] != want {
		t.Errorf("Keychain asked for %q, want one %q", kc.services, want)
	}
	// Every other Keychain outcome falls through to the file (v1 :156-163).
	for _, c := range []struct {
		name string
		kc   *fakeKeychain
	}{
		{"an error", &fakeKeychain{err: errors.New("no such item")}},
		{"empty output", &fakeKeychain{}},
		{"not JSON", &fakeKeychain{out: []byte("not json")}},
		{"no token", &fakeKeychain{out: []byte(`{"claudeAiOauth":{}}`)}},
		{"a token that is not a string", &fakeKeychain{out: []byte(`{"claudeAiOauth":{"accessToken":7}}`)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			token, err := Login(context.Background(), dir, false, c.kc.read, now)
			if err != nil {
				t.Fatalf("Login: %v", err)
			}
			if token != "f-test" {
				t.Errorf("token = %q, want the file one", token)
			}
			if len(c.kc.services) != 1 {
				t.Errorf("Keychain asked %d times, want once", len(c.kc.services))
			}
		})
	}
}

func TestLoginCredentialsFile(t *testing.T) {
	now := testNow()

	// No Keychain at all: the file is the one source.
	dir := profile(t, `{"claudeAiOauth":{"accessToken":"f-test"}}`)
	token, err := Login(context.Background(), dir, true, nil, now)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if token != "f-test" {
		t.Errorf("token = %q, want the file one", token)
	}

	// No file and no Keychain: one place is named.
	empty := profile(t, "")
	_, err = Login(context.Background(), empty, true, nil, now)
	wantError(t, err, ErrNoLogin, "no Claude login in "+loginPath(empty))

	// No file and a failed Keychain read: both places are named.
	kc := &fakeKeychain{err: errors.New("no such item")}
	_, err = Login(context.Background(), empty, false, kc.read, now)
	wantError(t, err, ErrNoLogin, "no Claude login in the Keychain item "+Service(empty, false)+" or "+loginPath(empty))

	// A file with no usable token is no login either.
	for _, c := range []struct{ name, body string }{
		{"empty object", `{}`},
		{"no OAuth block", `{"other":1}`},
		{"empty token", `{"claudeAiOauth":{"accessToken":""}}`},
		{"token not a string", `{"claudeAiOauth":{"accessToken":7}}`},
		{"not JSON", `{"claudeAiOauth":`},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := profile(t, c.body)
			_, err := Login(context.Background(), d, true, nil, now)
			wantError(t, err, ErrNoLogin, "no Claude login in "+loginPath(d))
		})
	}

	// Over the cap the file has an error of its own, and its text is the fix.
	big := profile(t, "")
	writeLoginFile(t, big, make([]byte, maxLoginFile+1))
	_, err = Login(context.Background(), big, true, nil, now)
	wantError(t, err, ErrNoLogin, loginPath(big)+" is over 1 MiB")
}

func TestLoginNoProfileNoKeychain(t *testing.T) {
	now := testNow()
	regular := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(regular, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	for _, dir := range []string{filepath.Join(t.TempDir(), "absent"), regular} {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			kc := &fakeKeychain{out: oauthBody("k-test", time.Time{})}
			_, err := Login(context.Background(), dir, true, kc.read, now)
			wantError(t, err, ErrNoProfile, "no Claude profile at "+dir)
			if len(kc.services) != 0 {
				t.Errorf("Keychain asked for %q, want no read", kc.services)
			}
		})
	}
}

func TestLoginExpired(t *testing.T) {
	now := testNow()
	ctx := context.Background()

	// An expired Keychain token stops there: a valid file beside it is not used.
	dir := profile(t, `{"claudeAiOauth":{"accessToken":"f-test"}}`)
	kc := &fakeKeychain{out: oauthBody("k-test", now.Add(-time.Minute))}
	_, err := Login(ctx, dir, true, kc.read, now)
	wantError(t, err, ErrExpired, "login expired; run claude once")

	// Epoch seconds in the future is a live token.
	secs := `{"claudeAiOauth":{"accessToken":"k-test","expiresAt":` +
		strconv.FormatInt(now.Add(time.Hour).Unix(), 10) + `}}`
	kc = &fakeKeychain{out: []byte(secs)}
	if token, err := Login(ctx, dir, true, kc.read, now); err != nil || token != "k-test" {
		t.Errorf("epoch-seconds token = %q, %v, want k-test and no error", token, err)
	}

	// An expiry that is absent or not a number is no check at all.
	for _, c := range []struct{ name, extra string }{
		{"absent", ""},
		{"not a number", `,"expiresAt":"x"`},
		{"null", `,"expiresAt":null`},
	} {
		t.Run(c.name, func(t *testing.T) {
			kc := &fakeKeychain{out: []byte(`{"claudeAiOauth":{"accessToken":"k-test"` + c.extra + `}}`)}
			if token, err := Login(ctx, dir, true, kc.read, now); err != nil || token != "k-test" {
				t.Errorf("token = %q, %v, want k-test and no error", token, err)
			}
		})
	}

	// The file's own expiry is checked the same way.
	expiredFile := profile(t, string(oauthBody("f-test", now.Add(-time.Minute))))
	_, err = Login(ctx, expiredFile, true, nil, now)
	wantError(t, err, ErrExpired, "login expired; run claude once")
}

func TestLoginErrorHidesToken(t *testing.T) {
	now := testNow()
	ctx := context.Background()
	overCap := profile(t, "")
	writeLoginFile(t, overCap, make([]byte, maxLoginFile+1))
	for _, c := range []struct {
		name string
		dir  string
		kc   *fakeKeychain
	}{
		{"no profile", filepath.Join(t.TempDir(), "absent"), &fakeKeychain{out: oauthBody("k-test", time.Time{})}},
		{"no login", profile(t, ""), &fakeKeychain{out: []byte("k-test")}},
		{"keychain error", profile(t, ""), &fakeKeychain{err: errors.New("security: k-test")}},
		{"expired keychain token", profile(t, ""), &fakeKeychain{out: oauthBody("k-test", now.Add(-time.Minute))}},
		{"expired file token", profile(t, string(oauthBody("f-test", now.Add(-time.Minute)))), nil},
		{"file over the cap", overCap, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			var kc Keychain
			if c.kc != nil {
				kc = c.kc.read
			}
			_, err := Login(ctx, c.dir, true, kc, now)
			if err == nil {
				t.Fatalf("Login: no error, want one")
			}
			for _, secret := range []string{"k-test", "f-test"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error text %q holds %q", err.Error(), secret)
				}
			}
		})
	}
}

func TestSystemKeychainRefusedUnderTest(t *testing.T) {
	const service = "Claude Code-credentials"
	if _, err := SystemKeychain(context.Background(), service); !errors.Is(err, errKeychainUnderTest) {
		t.Fatalf("SystemKeychain in a test binary = %v, want the refusal", err)
	}
	// The variable alone refuses too: a child of a test is not a test binary.
	// The guard is the first statement, so neither path builds an exec.
	underTest = func() bool { return false }
	t.Cleanup(func() { underTest = testing.Testing })
	t.Setenv("ANJIR_UNDER_TEST", "1")
	if _, err := SystemKeychain(context.Background(), service); !errors.Is(err, errKeychainUnderTest) {
		t.Fatalf("SystemKeychain with ANJIR_UNDER_TEST=1 = %v, want the refusal", err)
	}
}
