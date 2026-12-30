package deliver

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// piCureText is the remedy a Pi seat reads when its socket directory or its
// endpoint is not there. The seat name is the one Delivery sends to.
func piCureText(seat string) string {
	return "(install the receiver with `anjir2 install pi`, then restart the pi session in the " + seat + " pane)"
}

// shortHome gives a test a HOME short enough for the default socket path, and
// points HOME at it.
func shortHome(t *testing.T) string {
	t.Helper()
	home, err := os.MkdirTemp("/tmp", "pihome")
	if err != nil {
		t.Skipf("no short temp directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	testenv.Home(t, home)
	return home
}

// defaultPiDir is the socket directory of a home with no environment set.
func defaultPiDir(home string) string {
	return filepath.Join(home, ".anjir2", "pi")
}

// makePrivateDir creates dir and every missing parent owner-only, as the
// receiver does for the default directory.
func makePrivateDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("make %s: %v", dir, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod %s: %v", dir, err)
	}
}

// TestPiSocketDirDefault: the environment names the directory when it is set,
// and an unset one falls back to <home>/.anjir2/pi.
func TestPiSocketDirDefault(t *testing.T) {
	home := shortHome(t)
	t.Setenv(PiDirEnv, "")
	got, err := PiSocketDir()
	if err != nil {
		t.Fatalf("PiSocketDir: %v", err)
	}
	if want := defaultPiDir(home); got != want {
		t.Errorf("PiSocketDir = %q, want %q", got, want)
	}

	envDir := piDir(t)
	t.Setenv(PiDirEnv, envDir)
	got, err = PiSocketDir()
	if err != nil {
		t.Fatalf("PiSocketDir: %v", err)
	}
	if got != envDir {
		t.Errorf("PiSocketDir = %q, want the environment's %q", got, envDir)
	}

	// A home that cannot be read is a refusal, never a guess.
	t.Setenv(PiDirEnv, "")
	testenv.Home(t, "")
	if _, err := PiSocketDir(); err == nil {
		t.Error("PiSocketDir succeeded with no home, want a refusal")
	}
}

// TestPiNativeDefaultDirNoEnv: with no environment at all, a Pi seat whose
// receiver listens in <home>/.anjir2/pi is reached natively.
func TestPiNativeDefaultDirNoEnv(t *testing.T) {
	home := shortHome(t)
	t.Setenv(PiDirEnv, "")
	dir := defaultPiDir(home)
	makePrivateDir(t, filepath.Join(home, ".anjir2"))
	makePrivateDir(t, dir)
	file := filepath.Join(home, "session.jsonl")
	recv := newPiAckServer(t, dir, piTestTerminal, file)

	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
	sent, err := PiNative(context.Background(), fp, "p1", "hello")
	if !sent || err != nil {
		t.Fatalf("PiNative = %v, %v; want true, nil", sent, err)
	}
	if recv.next() == "" {
		t.Error("the receiver under the default directory got no frame")
	}
	if len(fp.sent) != 0 {
		t.Errorf("typed %v, want nothing", fp.sent)
	}
}

// TestPiSocketDirMissingNoCreate: a missing default directory is a refusal with
// the receiver cure, and the sender creates nothing.
func TestPiSocketDirMissingNoCreate(t *testing.T) {
	home := shortHome(t)
	t.Setenv(PiDirEnv, "")
	file := filepath.Join(home, "session.jsonl")
	ps := piSession(file)
	fp := &fakePanes{session: ps}

	sent, err := PiNative(context.Background(), fp, "p1", "hello")
	if sent || err != nil {
		t.Fatalf("PiNative = %v, %v; want false, nil", sent, err)
	}
	_, why := PiQueueBindingFor(ps, "p1")
	if why == "" || !strings.Contains(why, "not usable") {
		t.Fatalf("PiQueueBindingFor reason = %q, want the missing directory", why)
	}

	res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if res.Native || res.Path == "" {
		t.Fatalf("Deliver = %+v, want the inbox fallback", res)
	}
	if !strings.HasSuffix(res.Why, " "+piCureText("manager")) {
		t.Errorf("Why = %q, want it to end with the receiver cure", res.Why)
	}
	if _, err := os.Lstat(filepath.Join(home, ".anjir2")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the sender created %s or failed to read it: %v", filepath.Join(home, ".anjir2"), err)
	}
}

// TestPiSocketDirExplicitMissingNoCure: a directory the environment names that
// is not there is the user's to create, so the receiver cure is not offered and
// still nothing is created.
func TestPiSocketDirExplicitMissingNoCure(t *testing.T) {
	home := shortHome(t)
	missing := filepath.Join(piDir(t), "absent")
	t.Setenv(PiDirEnv, missing)
	ps := piSession(filepath.Join(home, "session.jsonl"))

	if sent, err := PiNative(context.Background(), &fakePanes{session: ps}, "p1", "hello"); sent || err != nil {
		t.Fatalf("PiNative = %v, %v; want false, nil", sent, err)
	}
	_, why := PiQueueBindingFor(ps, "p1")
	if why == "" || !strings.Contains(why, "not usable") {
		t.Fatalf("PiQueueBindingFor reason = %q, want the missing directory", why)
	}
	if strings.Contains(why, "anjir2 install pi") {
		t.Errorf("reason = %q, want no receiver cure for a directory the environment names", why)
	}

	res, err := Deliver(context.Background(), &fakePanes{session: ps}, target(t, ""), "", "hello")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if res.Native || !strings.Contains(res.Why, "not usable") {
		t.Fatalf("result = %+v, want the missing directory", res)
	}
	if strings.Contains(res.Why, "anjir2 install pi") {
		t.Errorf("Why = %q, want no receiver cure for a directory the environment names", res.Why)
	}
	if _, err := os.Lstat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the sender created %s or failed to read it: %v", missing, err)
	}
}

// TestPiSocketDirExistingUnsafeRefused: an existing default directory that is
// open to others or a symlink is refused as before, and is not changed.
func TestPiSocketDirExistingUnsafeRefused(t *testing.T) {
	t.Run("open to others", func(t *testing.T) {
		home := shortHome(t)
		t.Setenv(PiDirEnv, "")
		dir := defaultPiDir(home)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		ps := piSession(filepath.Join(home, "session.jsonl"))
		if sent, err := PiNative(context.Background(), &fakePanes{session: ps}, "p1", "hello"); sent || err != nil {
			t.Fatalf("PiNative = %v, %v; want false, nil", sent, err)
		}
		_, why := PiQueueBindingFor(ps, "p1")
		if !strings.Contains(why, "the Pi socket directory is not usable") || !strings.Contains(why, "owner-only") {
			t.Errorf("reason = %q, want today's owner-only refusal", why)
		}
		if strings.Contains(why, "anjir2 install pi") {
			t.Errorf("reason = %q, want no cure for an unsafe directory", why)
		}
		fi, err := os.Lstat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != 0o755 {
			t.Errorf("mode = %v, want it unchanged at 0755", got)
		}
	})

	t.Run("symlink", func(t *testing.T) {
		home := shortHome(t)
		t.Setenv(PiDirEnv, "")
		real := piDir(t)
		link := defaultPiDir(home)
		if err := os.MkdirAll(filepath.Join(home, ".anjir2"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, link); err != nil {
			t.Fatal(err)
		}
		ps := piSession(filepath.Join(home, "session.jsonl"))
		if sent, err := PiNative(context.Background(), &fakePanes{session: ps}, "p1", "hello"); sent || err != nil {
			t.Fatalf("PiNative = %v, %v; want false, nil", sent, err)
		}
		_, why := PiQueueBindingFor(ps, "p1")
		if !strings.Contains(why, "symlink") {
			t.Errorf("reason = %q, want today's symlink refusal", why)
		}
		fi, err := os.Lstat(link)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			t.Error("the default directory symlink was replaced")
		}
	})
}

// TestPiNativeEnvStillWins: a set environment keeps the directory it names, and
// nothing of the default directory is created.
func TestPiNativeEnvStillWins(t *testing.T) {
	home := shortHome(t)
	envDir := piDir(t)
	t.Setenv(PiDirEnv, envDir)
	file := filepath.Join(envDir, "session.jsonl")
	recv := newPiAckServer(t, envDir, piTestTerminal, file)
	if got, err := PiSocketDir(); err != nil || got != envDir {
		t.Fatalf("PiSocketDir = %q, %v; want the environment's %q", got, err, envDir)
	}

	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
	sent, err := PiNative(context.Background(), fp, "p1", "hello")
	if !sent || err != nil {
		t.Fatalf("PiNative = %v, %v; want true, nil", sent, err)
	}
	if recv.next() == "" {
		t.Error("the receiver under the environment's directory got no frame")
	}
	if _, err := os.Lstat(filepath.Join(home, ".anjir2")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the default directory was created or unreadable: %v", err)
	}
}

// TestSayPiCureWhenEndpointMissing: a missing endpoint names the receiver that
// creates it; another refusal keeps its own reason and no cure.
func TestSayPiCureWhenEndpointMissing(t *testing.T) {
	t.Run("endpoint missing", func(t *testing.T) {
		home := shortHome(t)
		t.Setenv(PiDirEnv, "")
		makePrivateDir(t, defaultPiDir(home))
		fp := &fakePanes{session: piSession(filepath.Join(home, "session.jsonl"))}
		res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
		if err != nil {
			t.Fatalf("Deliver: %v", err)
		}
		if res.Native || !strings.Contains(res.Why, "not there") {
			t.Fatalf("result = %+v, want the missing endpoint", res)
		}
		if !strings.HasSuffix(res.Why, piCureText("manager")) {
			t.Errorf("Why = %q, want it to end with %q", res.Why, piCureText("manager"))
		}
	})

	t.Run("endpoint missing under the environment's directory", func(t *testing.T) {
		home := shortHome(t)
		dir := piDir(t)
		t.Setenv(PiDirEnv, dir)
		fp := &fakePanes{session: piSession(filepath.Join(home, "session.jsonl"))}
		res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
		if err != nil {
			t.Fatalf("Deliver: %v", err)
		}
		if res.Native || !strings.Contains(res.Why, "not there") {
			t.Fatalf("result = %+v, want the missing endpoint", res)
		}
		if !strings.HasSuffix(res.Why, piCureText("manager")) {
			t.Errorf("Why = %q, want it to end with %q", res.Why, piCureText("manager"))
		}
	})

	t.Run("unsafe directory", func(t *testing.T) {
		home := shortHome(t)
		t.Setenv(PiDirEnv, "")
		dir := defaultPiDir(home)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		fp := &fakePanes{session: piSession(filepath.Join(home, "session.jsonl"))}
		res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
		if err != nil {
			t.Fatalf("Deliver: %v", err)
		}
		if res.Native || !strings.Contains(res.Why, "owner-only") {
			t.Fatalf("result = %+v, want the unsafe directory", res)
		}
		if strings.Contains(res.Why, "anjir2 install pi") {
			t.Errorf("Why = %q, want no cure for an unsafe directory", res.Why)
		}
	})
}
