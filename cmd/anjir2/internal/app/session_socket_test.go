package app

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// socketEnv gives a test its own HOME and CLAUDE_CONFIG_DIR and sets the
// socket variable of the session.
func socketEnv(t *testing.T, socket string) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	t.Setenv("CLAUDE_CODE_MESSAGING_SOCKET", socket)
}

// socketSettings returns the three recorded settings of a seat.
func socketSettings(t *testing.T, repo, seat string) [3]string {
	t.Helper()
	var got [3]string
	withLedger(t, repo, func(l *ledger.Ledger) {
		for i, key := range []string{seat + ".socket", seat + ".socket-pane", seat + ".socket-session"} {
			v, _, err := l.Setting(key)
			if err != nil {
				t.Fatal(err)
			}
			got[i] = v
		}
	})
	return got
}

func TestSessionStartRecordsTheSocketOnEverySource(t *testing.T) {
	for _, seat := range []struct{ name, pane string }{{"manager", "w8:pMGR"}, {"architect", "w8:pEX"}} {
		for _, source := range []string{"startup", "resume", "clear", "compact"} {
			t.Run(seat.name+"/"+source, func(t *testing.T) {
				socketEnv(t, "/tmp/sock-"+source)
				repo := sessionLedger(t, hookSettings())
				r := &paneListRunner{out: paneListWith(seat.pane, "sess-1")}
				stdin := `{"source":"` + source + `","session_id":"sess-1"}`
				if _, err := startWith(t, repo, "wC:p1", r, stdin); err != nil {
					t.Fatal(err)
				}
				want := [3]string{"/tmp/sock-" + source, seat.pane, "sess-1"}
				if got := socketSettings(t, repo, seat.name); got != want {
					t.Errorf("settings = %v, want %v", got, want)
				}
				other := map[string]string{"manager": "architect", "architect": "manager"}[seat.name]
				if got := socketSettings(t, repo, other); got != [3]string{} {
					t.Errorf("the other seat got settings %v", got)
				}
			})
		}
	}
}

func TestSessionStartIgnoresAnotherPane(t *testing.T) {
	socketEnv(t, "/tmp/sock-x")
	repo := sessionLedger(t, hookSettings())
	r := &paneListRunner{out: paneListWith("w8:pWORKER", "sess-9")}
	if _, err := startWith(t, repo, "wC:p1", r, `{"source":"startup","session_id":"sess-9"}`); err != nil {
		t.Fatal(err)
	}
	for _, seat := range []string{"manager", "architect"} {
		if got := socketSettings(t, repo, seat); got != [3]string{} {
			t.Errorf("%s settings = %v, want none for another pane", seat, got)
		}
	}
}

func TestSessionStartClearsTheSocketWhenItIsMissing(t *testing.T) {
	for name, tt := range map[string]struct{ socket, stdin string }{
		"no socket variable": {"", `{"source":"startup","session_id":"sess-2"}`},
		"no session id":      {"/tmp/sock-new", `{"source":"startup"}`},
	} {
		t.Run(name, func(t *testing.T) {
			socketEnv(t, tt.socket)
			repo := sessionLedger(t, map[string]string{
				managerPaneKey: "w8:pMGR", architectPaneKey: "w8:pEX",
				"manager.socket": "/tmp/sock-old", "manager.socket-pane": "w8:pMGR", "manager.socket-session": "sess-1",
			})
			r := &paneListRunner{out: paneListWith("w8:pMGR", "sess-2")}
			if _, err := startWith(t, repo, "w8:pMGR", r, tt.stdin); err != nil {
				t.Fatal(err)
			}
			if got := socketSettings(t, repo, "manager"); got != [3]string{} {
				t.Errorf("settings = %v, want all three cleared", got)
			}
		})
	}
}

func TestSessionStartNeverCreatesALedgerForTheSocket(t *testing.T) {
	socketEnv(t, "/tmp/sock-x")
	repo := t.TempDir()
	r := &paneListRunner{out: paneListWith("w8:pMGR", "sess-1")}
	if _, err := startWith(t, repo, "w8:pMGR", r, `{"source":"startup","session_id":"sess-1"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2")); err == nil {
		t.Error("the hook created .anjir2")
	}
}

// The hook stores the stdin session id and a Say with a herdr that reports the
// same id goes native; a different id goes to the inbox and the listener of
// the old session receives nothing.
func TestHookThenSayGoesNativeOnlyForTheSameSession(t *testing.T) {
	path, got := listenFake(t)
	socketEnv(t, path)
	repo := sessionLedger(t, hookSettings())
	r := &paneListRunner{out: paneListWith("w8:pMGR", "sess-1")}
	if _, err := startWith(t, repo, "w8:pMGR", r, `{"source":"startup","session_id":"sess-1"}`); err != nil {
		t.Fatal(err)
	}
	// say reads the pane from the ledger setting, here "w8:pMGR".
	fake := &fakeSayPanes{session: herdr.PaneSession{Exists: true, Agent: "claude", SessionID: "sess-1"}}
	installSayFake(t, fake)
	res, err := New(Opts{}).Say(context.Background(), repo, "manager", "pm", "hello\nworld")
	if err != nil || !res.Native {
		t.Fatalf("Say = %+v, %v; want native", res, err)
	}
	if line := got(); !strings.Contains(line, `"content":"pm: hello\nworld"`) {
		t.Errorf("socket got %q", line)
	}
	if len(fake.notified) != 0 {
		t.Errorf("a native send also typed %v", fake.notified)
	}

	// The session in the pane changed: the recorded socket is old.
	fake.session.SessionID = "sess-2"
	res, err = New(Opts{}).Say(context.Background(), repo, "manager", "", "again")
	if err != nil || res.Native || res.Path == "" {
		t.Fatalf("Say = %+v, %v; want the inbox file", res, err)
	}
	if line := got(); line != "" {
		t.Errorf("the old listener received %q, want nothing", line)
	}
}

// A seat whose recorded or current session id is empty still gets the whole
// message, in the inbox, with one pointer line.
func TestSayWithEmptySessionIdsLosesNothing(t *testing.T) {
	path, got := listenFake(t)
	for name, tt := range map[string]struct{ recorded, current string }{
		"recorded empty": {"", "sess-1"},
		"current empty":  {"sess-1", ""},
		"both empty":     {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			socketEnv(t, path)
			repo := sayRepo(t, map[string]string{
				architectPaneKey: "arch-pane", managerPaneKey: "mgr-pane",
				"manager.socket": path, "manager.socket-pane": "mgr-pane", "manager.socket-session": tt.recorded,
			})
			fake := &fakeSayPanes{session: herdr.PaneSession{Exists: true, Agent: "claude", SessionID: tt.current}}
			installSayFake(t, fake)
			text := strings.Repeat("whole ", 300)
			res, err := New(Opts{}).Say(context.Background(), repo, "manager", "", text)
			if err != nil || res.Native {
				t.Fatalf("Say = %+v, %v", res, err)
			}
			onePointer(t, fake, "mgr-pane", "anjir2: message, read ")
			if body := readFile(t, res.Path); body != text+"\n" {
				t.Error("the file does not hold the whole message")
			}
			if line := got(); line != "" {
				t.Errorf("listener received %q", line)
			}
		})
	}
}

func TestSayToAForeignPaneRefusesBeforeAnything(t *testing.T) {
	path, got := listenFake(t)
	socketEnv(t, path)
	repo := sayRepo(t, map[string]string{
		architectPaneKey: "arch-pane", managerPaneKey: "mgr-pane",
		"manager.socket": path, "manager.socket-pane": "mgr-pane", "manager.socket-session": "sess-1",
	})
	fake := &fakeSayPanes{
		session: herdr.PaneSession{Exists: true, Agent: "claude", SessionID: "sess-1"},
		ownsErr: os.ErrPermission,
	}
	installSayFake(t, fake)
	if _, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hi"); err == nil {
		t.Fatal("want a refusal")
	}
	if line := got(); line != "" || len(fake.notified) != 0 || len(inboxFiles(t, repo, "manager")) != 0 {
		t.Errorf("socket %q, sent %v, files %v; want nothing", line, fake.notified, inboxFiles(t, repo, "manager"))
	}
}

// A refused write of one setting must not leave a new session id beside an old
// socket: the binding is written in one transaction, and after a failure no
// binding stays (a Say then takes the inbox).
func TestSessionStartFailedWriteLeavesNoMixedBinding(t *testing.T) {
	socketEnv(t, "/tmp/sock-new")
	repo := sessionLedger(t, map[string]string{
		managerPaneKey: "w8:pMGR", architectPaneKey: "w8:pEX",
		"manager.socket": "/tmp/sock-old", "manager.socket-pane": "w8:pMGR", "manager.socket-session": "sess-old",
	})
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TRIGGER refuse_socket BEFORE INSERT ON settings WHEN NEW.key = 'manager.socket' BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	r := &paneListRunner{out: paneListWith("w8:pMGR", "sess-new")}
	if _, err := startWith(t, repo, "wC:p1", r, `{"source":"startup","session_id":"sess-new"}`); err == nil {
		t.Fatal("want the write error")
	}
	got := socketSettings(t, repo, "manager")
	if got[2] == "sess-new" || (got[0] == "/tmp/sock-old" && got[2] != "sess-old") {
		t.Errorf("mixed binding after a failed write: %v", got)
	}
	if got != [3]string{} && got != [3]string{"/tmp/sock-old", "w8:pMGR", "sess-old"} {
		t.Errorf("binding = %v, want the old one whole or none", got)
	}
}
