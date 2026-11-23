package claude

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Keychain reads one generic-password item and returns its secret. The
// production one is SystemKeychain; a test passes a fake.
type Keychain func(ctx context.Context, service string) ([]byte, error)

var (
	// ErrNoProfile means dir is not a directory, so that profile is not
	// configured (v1 claude_account_a counts an account only when its dir
	// exists).
	ErrNoProfile = errors.New("no Claude profile")
	// ErrNoLogin means neither the Keychain item nor the credentials file gave
	// a token.
	ErrNoLogin = errors.New("no Claude login")
	// ErrExpired means the token's own expiresAt has passed; the text is the
	// fix, because v1 checks no expiry at all.
	ErrExpired = errors.New("login expired; run claude once")
)

// underTest is true inside a test binary. It is a package-level variable so a
// test can switch it and prove both the refusal and the production path.
var underTest = testing.Testing

// errKeychainUnderTest refuses the real Keychain inside a test binary: no test
// reads the machine's Keychain, and a child of a test sets ANJIR_UNDER_TEST.
var errKeychainUnderTest = errors.New("claude: refusing to read the real Keychain inside a test binary (inject a fake Keychain)")

// errNoKeychain is the Keychain of a machine that has none, as v1 treats a box
// without the security CLI: the credentials file still has the token.
var errNoKeychain = errors.New("claude: no Keychain on this system")

// errKeychainRead is every failed security read, the timeout included. It never
// holds the item's secret nor what the CLI wrote to stderr.
var errKeychainRead = errors.New("keychain read failed")

// maxLoginFile is the largest credentials file Login reads: the cap
// readCredentialFile uses in package quota, which package claude cannot import.
const maxLoginFile = 1 << 20

// maxKeychain is the most of the security output SystemKeychain keeps.
const maxKeychain = 1 << 20

// keychainTimeout is v1's timeout for the security read (claude_oauth_token's
// 5 s): an access dialog, if macOS shows one, cannot hold the read longer.
const keychainTimeout = 5 * time.Second

// Service is the Keychain item of the profile in dir (v1
// claude_keychain_service): the default profile uses the plain item, and every
// other dir gets the first 8 hex digits of the sha256 of its absolute path, so
// two profiles never share an item.
func Service(dir string, isDefault bool) string {
	const item = "Claude Code-credentials"
	if isDefault {
		return item
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	sum := sha256.Sum256([]byte(abs))
	return item + "-" + hex.EncodeToString(sum[:])[:8]
}

// Login returns the login token of the profile in dir: the Keychain item first,
// then dir/.credentials.json (v1 claude_oauth_token). A dir that is not a
// directory is ErrNoProfile and the Keychain is not read; a token whose
// expiresAt has passed is ErrExpired, and an expired Keychain token does not
// fall through to the file. Nothing here refreshes, prints or writes the token,
// and no error text holds one.
func Login(ctx context.Context, dir string, isDefault bool, kc Keychain, now time.Time) (string, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w at %s", ErrNoProfile, dir)
	}
	service := Service(dir, isDefault)
	path := filepath.Join(dir, ".credentials.json")
	if kc != nil {
		out, err := kc(ctx, service)
		if err == nil {
			if token, expires, ok := oauthToken(out); ok {
				if expired(expires, now) {
					return "", ErrExpired
				}
				return token, nil
			}
		}
	}
	body, err := readLoginFile(path)
	if err != nil {
		return "", err
	}
	token, expires, ok := oauthToken(body)
	if !ok {
		return "", noLogin(service, path, kc != nil)
	}
	if expired(expires, now) {
		return "", ErrExpired
	}
	return token, nil
}

// readLoginFile returns the content of one credentials file, at most 1 MiB. A
// file it cannot open or read comes back as no content, which Login reports
// like a missing one (v1 lets every read failure fall through to no login);
// only a file over the cap has an error of its own, because that is a fix the
// user must make. No error text holds the file's content.
func readLoginFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, maxLoginFile+1))
	if err != nil {
		return nil, nil
	}
	if len(body) > maxLoginFile {
		return nil, &overCapError{path: path}
	}
	return body, nil
}

// oauthToken reads the OAuth block both sources share. ok is false when the
// body is not an object with a non-empty string token, which is how every
// Keychain outcome other than a token falls through to the file.
func oauthToken(body []byte) (token string, expires time.Time, ok bool) {
	var top struct {
		OAuth *struct {
			AccessToken string          `json:"accessToken"`
			ExpiresAt   json.RawMessage `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(body, &top); err != nil || top.OAuth == nil {
		return "", time.Time{}, false
	}
	if top.OAuth.AccessToken == "" {
		return "", time.Time{}, false
	}
	return top.OAuth.AccessToken, expiryTime(top.OAuth.ExpiresAt), true
}

// expiryTime reads an expiresAt value: a number is epoch milliseconds when it is
// at least 1e12 and epoch seconds otherwise (jsonTime's rule in package quota).
// Any other value, or none, is no expiry.
func expiryTime(raw json.RawMessage) time.Time {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return time.Time{}
	}
	n, ok := v.(float64)
	if !ok {
		return time.Time{}
	}
	if n >= 1e12 {
		return time.UnixMilli(int64(n))
	}
	return time.Unix(int64(n), 0)
}

// expired reports whether a token's expiry has been reached. A token with no
// expiresAt never expires: v1 checks none, and only a number counts.
func expired(at, now time.Time) bool {
	return !at.IsZero() && !at.After(now)
}

// noLogin names the two places Login looked, and nothing of what they held.
func noLogin(service, path string, keychain bool) error {
	if keychain {
		return fmt.Errorf("%w in the Keychain item %s or %s", ErrNoLogin, service, path)
	}
	return fmt.Errorf("%w in %s", ErrNoLogin, path)
}

// overCapError is the 1 MiB refusal of one credentials file. Its text is the
// fix the user must make, and it answers to ErrNoLogin so a caller treats it
// like any other missing login.
type overCapError struct{ path string }

func (e *overCapError) Error() string { return e.path + " is over 1 MiB" }

func (e *overCapError) Unwrap() error { return ErrNoLogin }

// SystemKeychain reads one item from the macOS Keychain with
// /usr/bin/security, the binary v1 runs, so an item's access list is the one
// v1 already uses. On a machine where that binary was never allowed for the
// item, macOS may show an access dialog; the 5 s timeout ends the read and
// Login falls through to the credentials file. Off macOS there is no Keychain.
// The returned bytes are the caller's to drop: nothing is logged or written.
func SystemKeychain(ctx context.Context, service string) ([]byte, error) {
	if underTest() || os.Getenv("ANJIR_UNDER_TEST") == "1" {
		return nil, errKeychainUnderTest
	}
	if runtime.GOOS != "darwin" {
		return nil, errNoKeychain
	}
	ctx, cancel := context.WithTimeout(ctx, keychainTimeout)
	defer cancel()
	out := &cappedBuffer{max: maxKeychain}
	cmd := exec.CommandContext(ctx, "/usr/bin/security", "find-generic-password", "-s", service, "-w")
	cmd.Stdout = out // stderr stays nil: discarded, and never part of an error.
	if err := cmd.Run(); err != nil {
		return nil, errKeychainRead
	}
	if out.buf.Len() >= maxKeychain {
		return nil, errKeychainRead // at the cap: an item's secret is far shorter.
	}
	return out.buf.Bytes(), nil
}

// cappedBuffer keeps the first max bytes written to it and drops the rest, so a
// runaway child cannot grow the buffer.
type cappedBuffer struct {
	buf bytes.Buffer
	max int
}

func (w *cappedBuffer) Write(p []byte) (int, error) {
	if room := w.max - w.buf.Len(); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		w.buf.Write(p[:room])
	}
	return len(p), nil
}
