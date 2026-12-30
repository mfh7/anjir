package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// blockRunner is a herdr fake: every pane is in repo with an agent, and
// "agent prompt" fails with the agent_blocked body while blocked is set.
type blockRunner struct {
	repo    string
	mu      sync.Mutex
	blocked bool
	prompts []string
}

func (b *blockRunner) Run(ctx context.Context, args ...string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(args) >= 3 && args[0] == "pane" && args[1] == "get" {
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q,"agent":"claude","agent_status":"blocked"}}}`, args[2], b.repo), nil
	}
	if len(args) >= 2 && args[0] == "pane" && args[1] == "read" {
		return "❯ ", nil // an empty input line: the input guard lets a send through
	}
	if len(args) >= 4 && args[0] == "agent" && args[1] == "prompt" {
		b.prompts = append(b.prompts, args[3])
		if b.blocked {
			return "", errors.New(`herdr: {"error":{"code":"agent_blocked","message":"agent is blocked and requires interactive input"},"id":"cli:agent:prompt"}`)
		}
	}
	return `{"result":{"type":"ok"}}`, nil
}

// literalRepo returns a temp directory and makes the owner check treat every
// directory as its own main worktree, so no git process runs.
func literalRepo(t *testing.T) string {
	t.Helper()
	saved := mainWorktree
	mainWorktree = func(dir string) (string, error) { return dir, nil }
	t.Cleanup(func() { mainWorktree = saved })
	return t.TempDir()
}

func blockedFixture(t *testing.T, blocked bool) (*App, *blockRunner, string) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	repo := literalRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	turnSettings(t, repo, map[string]string{managerPaneKey: "mgr-pane", architectPaneKey: "arch-pane"})
	r := &blockRunner{repo: repo, blocked: blocked}
	var stderr bytes.Buffer
	return New(Opts{Herdr: r, Stderr: &stderr}), r, repo
}

func pendingTexts(t *testing.T, repo, pane string) []string {
	t.Helper()
	l, err := ledger.OpenReadOnly(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	msgs, err := l.PendingPaneMessages(pane)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range msgs {
		out = append(out, m.Text)
	}
	return out
}

func TestSeatOfMapsOnlyTheSeatPanes(t *testing.T) {
	_, _, repo := blockedFixture(t, false)
	q := ledgerPaneQueue{repo: repo}
	for pane, want := range map[string]string{"mgr-pane": "manager", "arch-pane": "architect", "worker-1": "", "": ""} {
		if got := q.seatOf(pane); got != want {
			t.Errorf("seatOf(%q) = %q, want %q", pane, got, want)
		}
	}
	// No ledger: not a seat, and nothing is created.
	bare := literalRepo(t)
	if got := (ledgerPaneQueue{repo: bare}).seatOf("mgr-pane"); got != "" {
		t.Errorf("seatOf without a ledger = %q", got)
	}
	if _, err := os.Stat(filepath.Join(bare, ledgerPath)); err == nil {
		t.Error("seatOf created a ledger")
	}
}

func TestSayBlockedSeatPaneIsQueued(t *testing.T) {
	for _, to := range []string{"manager", "architect"} {
		t.Run(to, func(t *testing.T) {
			a, r, repo := blockedFixture(t, true)
			text := runeText(1500)
			res, err := a.Say(context.Background(), repo, to, "", text)
			if err != nil || !res.Queued {
				t.Fatalf("Say = %+v, %v; want queued, nil", res, err)
			}
			pane := map[string]string{"manager": "mgr-pane", "architect": "arch-pane"}[to]
			got := pendingTexts(t, repo, pane)
			if len(got) != 1 || !strings.HasPrefix(got[0], "anjir2: message, read ") {
				t.Fatalf("queue = %v, want the one pointer line", got)
			}
			if body := readFile(t, res.Path); body != text+"\n" {
				t.Errorf("the file holds %d bytes, want the whole text", len(body))
			}
			if len(r.prompts) != 1 {
				t.Errorf("herdr got %d prompts, want 1", len(r.prompts))
			}
		})
	}
}

func TestSayNotBlockedIsUnchanged(t *testing.T) {
	a, r, repo := blockedFixture(t, false)
	res, err := a.Say(context.Background(), repo, "manager", "", "hello")
	if err != nil || res.Queued || res.Path == "" || len(r.prompts) != 1 {
		t.Fatalf("Say = %+v, %v; prompts %v", res, err, r.prompts)
	}
	if got := pendingTexts(t, repo, "mgr-pane"); len(got) != 0 {
		t.Errorf("queue = %v, want empty", got)
	}
}

func TestSayMissingLedgerMeansNoQueue(t *testing.T) {
	// herdrClient on a repository without a ledger: the blocked error comes
	// back, nothing is created.
	repo := literalRepo(t)
	r := &blockRunner{repo: repo, blocked: true}
	a := New(Opts{Herdr: r, Stderr: &bytes.Buffer{}})
	err := a.herdrClient(repo).Prompt(context.Background(), "mgr-pane", "hi")
	if !errors.Is(err, herdr.ErrAgentBlocked) {
		t.Fatalf("Prompt = %v, want the blocked error", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ledgerPath)); err == nil {
		t.Error("a ledger was created")
	}
	// Enqueue itself without a ledger fails and creates nothing.
	if err := (ledgerPaneQueue{repo: repo}).Enqueue("mgr-pane", "manager", "x"); err == nil {
		t.Error("Enqueue without a ledger returned nil")
	}
	if _, err := os.Stat(filepath.Join(repo, ledgerPath)); err == nil {
		t.Error("Enqueue created a ledger")
	}
}

func TestBlockedWorkerPaneIsNotQueuedByTheApp(t *testing.T) {
	a, _, repo := blockedFixture(t, true)
	err := a.herdrClient(repo).Prompt(context.Background(), "worker-1", "stall")
	if !errors.Is(err, herdr.ErrAgentBlocked) {
		t.Fatalf("Prompt = %v, want the blocked error", err)
	}
	if got := pendingTexts(t, repo, "worker-1"); len(got) != 0 {
		t.Errorf("worker queue = %v", got)
	}
}
