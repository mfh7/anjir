package deliver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// piPanes is fakePanes with the optional process list of a real herdr. Its
// PaneSession can replay a sequence of reads, so a test can change the binding
// between the two reads of one proof, and it records every read with its
// deadline.
type piPanes struct {
	*fakePanes
	info         herdr.ProcessInfo
	infoErr      error
	infoBlock    bool
	infoPane     string
	infoCalls    int
	infoDeadline time.Time
	sessions     []herdr.PaneSession
	reads        []piPaneRead
}

type piPaneRead struct {
	pane     string
	deadline time.Time
}

func (p *piPanes) ProcessInfo(ctx context.Context, pane string) (herdr.ProcessInfo, error) {
	p.infoCalls++
	p.infoPane = pane
	p.infoDeadline, _ = ctx.Deadline()
	if p.infoBlock {
		<-ctx.Done()
		return herdr.ProcessInfo{}, ctx.Err()
	}
	if p.infoErr != nil {
		return herdr.ProcessInfo{}, p.infoErr
	}
	info := p.info
	if info.PaneID == "" {
		info.PaneID = pane
	}
	if info.Foreground == nil {
		info.Foreground = []herdr.ForegroundProc{{PID: 4242, Name: "node", Argv0: "pi"}}
	}
	return info, nil
}

func (p *piPanes) PaneSession(ctx context.Context, pane string) (herdr.PaneSession, error) {
	dl, _ := ctx.Deadline()
	p.reads = append(p.reads, piPaneRead{pane: pane, deadline: dl})
	if len(p.sessions) == 0 {
		return p.fakePanes.session, nil
	}
	i := len(p.reads) - 1
	if i >= len(p.sessions) {
		i = len(p.sessions) - 1
	}
	return p.sessions[i], nil
}

// pinnedEndpoint is the native-v2 formula written out independently of the
// production helper: p- plus the first 16 hex characters of sha256 over the
// domain, the verified terminal and the normalized session file.
func pinnedEndpoint(dir, terminal, session string) string {
	sum := sha256.Sum256([]byte("anjir2-pi-native-v2\n" + terminal + "\n" + session))
	return filepath.Join(dir, "p-"+hex.EncodeToString(sum[:])[:16]+".sock")
}

// TestPiNativeIdentityEffects drives the verified binding through Deliver and
// pins the actual effects: one listener or none, one exact frame or none, and a
// queue-only pointer on every refusal.
func TestPiNativeIdentityEffects(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	other := filepath.Join(dir, "other.jsonl")
	good := herdr.PaneSession{Exists: true, Agent: "pi", SessionPath: file, CanonicalPane: "w8:p1", TerminalID: piTestTerminal}

	type identityCase struct {
		name           string
		pane           string
		snapshot       herdr.PaneSession
		again          []herdr.PaneSession
		info           herdr.ProcessInfo
		infoErr        error
		noProcessSeam  bool
		listenTerminal string
		listenSession  string
		wantNative     bool
	}
	cases := []identityCase{
		{
			// An alias and the canonical pane reach the one endpoint the
			// terminal and the session name.
			name: "alias reaches the one listener", pane: "wC:p9", snapshot: good,
			listenTerminal: piTestTerminal, listenSession: file, wantNative: true,
		},
		{
			name: "no terminal id", pane: "w8:p1",
			snapshot:       herdr.PaneSession{Exists: true, Agent: "pi", SessionPath: file, CanonicalPane: "w8:p1"},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "no canonical pane", pane: "w8:p1",
			snapshot:       herdr.PaneSession{Exists: true, Agent: "pi", SessionPath: file, TerminalID: piTestTerminal},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "client without process info", pane: "w8:p1", snapshot: good, noProcessSeam: true,
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "process list names another pane", pane: "w8:p1", snapshot: good,
			info:           herdr.ProcessInfo{PaneID: "w8:other", Foreground: []herdr.ForegroundProc{{PID: 7, Name: "pi"}}},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "no pi process", pane: "w8:p1", snapshot: good,
			info:           herdr.ProcessInfo{Foreground: []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "node"}}},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "two pi processes", pane: "w8:p1", snapshot: good,
			info: herdr.ProcessInfo{Foreground: []herdr.ForegroundProc{
				{PID: 7, Name: "pi"}, {PID: 8, Argv0: "/usr/local/bin/pi"},
			}},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "invalid pid", pane: "w8:p1", snapshot: good,
			info:           herdr.ProcessInfo{Foreground: []herdr.ForegroundProc{{PID: 0, Name: "pi"}}},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			// A cmdline that mentions pi is not a pi process.
			name: "pi in the cmdline only", pane: "w8:p1", snapshot: good,
			info:           herdr.ProcessInfo{Foreground: []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "node", Cmdline: "node pi --session x"}}},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "process list fails", pane: "w8:p1", snapshot: good, infoErr: errors.New("herdr: no reply"),
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "session changes between reads", pane: "w8:p1", snapshot: good,
			again:          []herdr.PaneSession{good, {Exists: true, Agent: "pi", SessionPath: other, CanonicalPane: "w8:p1", TerminalID: piTestTerminal}},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "terminal changes between reads", pane: "w8:p1", snapshot: good,
			again:          []herdr.PaneSession{good, {Exists: true, Agent: "pi", SessionPath: file, CanonicalPane: "w8:p1", TerminalID: "term_other"}},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			// The listener belongs to another session, so the snapshot's own
			// endpoint does not exist and the other one receives nothing.
			name: "another session receives nothing", pane: "w8:p1",
			snapshot:       herdr.PaneSession{Exists: true, Agent: "pi", SessionPath: other, CanonicalPane: "w8:p1", TerminalID: piTestTerminal},
			listenTerminal: piTestTerminal, listenSession: file,
		},
		{
			name: "another terminal receives nothing", pane: "w8:p1",
			snapshot:       herdr.PaneSession{Exists: true, Agent: "pi", SessionPath: file, CanonicalPane: "w8:p1", TerminalID: "term_other"},
			listenTerminal: piTestTerminal, listenSession: file,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(PiDirEnv, dir)
			recv := newPiAckServerAt(t, pinnedEndpoint(dir, tc.listenTerminal, tc.listenSession))

			var p Panes = &fakePanes{session: tc.snapshot}
			var pp *piPanes
			if !tc.noProcessSeam {
				pp = &piPanes{fakePanes: &fakePanes{session: tc.snapshot}, info: tc.info, infoErr: tc.infoErr, sessions: tc.again}
				p = pp
			}
			res, err := Deliver(context.Background(), p, target(t, ""), "", "the whole message")
			if err != nil {
				t.Fatalf("Deliver: %v", err)
			}
			if tc.wantNative {
				if !res.Native || res.Path != "" {
					t.Fatalf("result = %+v, want native", res)
				}
				line := recv.next()
				if line == "" {
					t.Fatal("the verified listener received no frame")
				}
				var req piRequest
				if err := json.Unmarshal([]byte(line), &req); err != nil {
					t.Fatalf("parse %q: %v", line, err)
				}
				if req.Text != "the whole message" {
					t.Errorf("frame text = %q, want the whole message", req.Text)
				}
				if len(pp.fakePanes.sent) != 0 || len(pp.fakePanes.queued) != 0 {
					t.Errorf("a native success typed or queued a line: %v %v", pp.fakePanes.sent, pp.fakePanes.queued)
				}
				// One proof, one deadline, one target read, no retry.
				if pp.infoCalls != 1 || pp.infoPane != tc.snapshot.CanonicalPane {
					t.Fatalf("process reads = %d on %q, want one on the canonical pane", pp.infoCalls, pp.infoPane)
				}
				if len(pp.reads) != 2 || pp.reads[1].pane != tc.snapshot.CanonicalPane {
					t.Fatalf("pane reads = %+v, want the snapshot and one re-read of the canonical pane", pp.reads)
				}
				if !pp.reads[1].deadline.Equal(pp.infoDeadline) {
					t.Errorf("process and re-read deadlines differ: %v and %v", pp.infoDeadline, pp.reads[1].deadline)
				}
				return
			}
			// A refusal never types into the Pi pane: the pointer is queued.
			if res.Native || res.Path == "" {
				t.Fatalf("result = %+v, want the inbox file", res)
			}
			if !res.Queued {
				t.Error("the pointer line was not queued")
			}
			if !recv.none() {
				t.Error("a refused binding reached the listener")
			}
			var fp *fakePanes
			if pp != nil {
				fp = pp.fakePanes
			} else {
				fp = p.(*fakePanes)
			}
			if typed := fp.sent; len(typed) != 0 {
				t.Errorf("a Pi refusal typed %v, want nothing", typed)
			}
			if queued := fp.queued; len(queued) != 1 || !strings.HasPrefix(queued[0], "anjir2: message, read ") {
				t.Errorf("queued = %v, want the one pointer line", queued)
			}
		})
	}

	t.Run("two terminals sharing one session reach two listeners", func(t *testing.T) {
		t.Setenv(PiDirEnv, dir)
		const termA, termB = "term_a", "term_b"
		recvA := newPiAckServerAt(t, pinnedEndpoint(dir, termA, file))
		recvB := newPiAckServerAt(t, pinnedEndpoint(dir, termB, file))
		for _, c := range []struct {
			terminal, text string
			recv           *piAckServer
		}{{termA, "for A", recvA}, {termB, "for B", recvB}} {
			session := herdr.PaneSession{Exists: true, Agent: "pi", SessionPath: file, CanonicalPane: "w8:p1", TerminalID: c.terminal}
			p := &piPanes{fakePanes: &fakePanes{session: session}}
			res, err := Deliver(context.Background(), p, target(t, ""), "", c.text)
			if err != nil || !res.Native {
				t.Fatalf("%s: Deliver = %+v, %v; want native", c.terminal, res, err)
			}
			var req piRequest
			if err := json.Unmarshal([]byte(c.recv.next()), &req); err != nil {
				t.Fatalf("%s: parse the frame: %v", c.terminal, err)
			}
			if req.Text != c.text {
				t.Errorf("%s: frame text = %q, want %q", c.terminal, req.Text, c.text)
			}
		}
	})

	t.Run("a canceled caller refuses before a frame", func(t *testing.T) {
		t.Setenv(PiDirEnv, dir)
		recv := newPiAckServerAt(t, pinnedEndpoint(dir, piTestTerminal, file))
		p := &piPanes{fakePanes: &fakePanes{session: good}, infoBlock: true}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := Deliver(ctx, p, target(t, ""), "", "hello"); err != nil {
			t.Fatalf("Deliver: %v", err)
		}
		if !recv.none() {
			t.Error("a canceled proof reached the listener")
		}
		if len(p.fakePanes.queued) != 1 {
			t.Errorf("queued = %v, want the one pointer line", p.fakePanes.queued)
		}
	})

	t.Run("an expired proof refuses before a frame", func(t *testing.T) {
		old := piProofTimeout
		piProofTimeout = 40 * time.Millisecond
		t.Cleanup(func() { piProofTimeout = old })
		t.Setenv(PiDirEnv, dir)
		recv := newPiAckServerAt(t, pinnedEndpoint(dir, piTestTerminal, file))
		p := &piPanes{fakePanes: &fakePanes{session: good}, infoBlock: true}
		if _, err := Deliver(context.Background(), p, target(t, ""), "", "hello"); err != nil {
			t.Fatalf("Deliver: %v", err)
		}
		if !recv.none() {
			t.Error("an expired proof reached the listener")
		}
		if len(p.fakePanes.queued) != 1 {
			t.Errorf("queued = %v, want the one pointer line", p.fakePanes.queued)
		}
	})
}

// plainPanes is a Panes client with no queue-only capability, as a client that
// can only type.
type plainPanes struct {
	session herdr.PaneSession
	sent    []string
}

func (p *plainPanes) Admit(context.Context, string) (herdr.Admission, error) {
	return herdr.Admission{}, nil
}

func (p *plainPanes) PaneSession(context.Context, string) (herdr.PaneSession, error) {
	return p.session, nil
}

func (p *plainPanes) Send(_ context.Context, _, text string) (herdr.Result, error) {
	p.sent = append(p.sent, text)
	return herdr.Sent, nil
}

// TestPiNativeQueueOnlyRefusals: a Pi refusal never falls back to a typed line.
// A client that cannot queue, and a failed enqueue, are errors that name the
// stored inbox file, and nothing is typed.
func TestPiNativeQueueOnlyRefusals(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	t.Setenv(PiDirEnv, dir)

	t.Run("no queue capability", func(t *testing.T) {
		p := &plainPanes{session: herdr.PaneSession{Exists: true, Agent: "pi", SessionPath: file, CanonicalPane: "p1"}}
		_, err := Deliver(context.Background(), p, target(t, ""), "", "the whole message")
		if err == nil {
			t.Fatal("Deliver: want an error when the client cannot queue")
		}
		if !strings.Contains(err.Error(), "inbox") && !strings.Contains(err.Error(), ".md") {
			t.Errorf("error = %v, want it to name the stored file", err)
		}
		if len(p.sent) != 0 {
			t.Errorf("typed %v into a Pi pane, want nothing", p.sent)
		}
	})

	t.Run("failed enqueue", func(t *testing.T) {
		p := &fakePanes{session: piSession(file), queueErr: errors.New("ledger is busy")}
		_, err := Deliver(context.Background(), p, target(t, ""), "", "the whole message")
		if err == nil || !strings.Contains(err.Error(), "ledger is busy") {
			t.Fatalf("Deliver error = %v, want the failed enqueue", err)
		}
		if len(p.sent) != 0 {
			t.Errorf("typed %v into a Pi pane, want nothing", p.sent)
		}
	})
}
