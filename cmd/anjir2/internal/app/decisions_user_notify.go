package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// userNotifier shows one desktop notification.
type userNotifier interface {
	ShowNotification(ctx context.Context, title, body string) error
}

// decisionUserNotifier returns the sender of the user notification. A variable
// so a test records the call without herdr.
var decisionUserNotifier = func(a *App, repo string) userNotifier {
	return a.herdrClient(repo)
}

// decisionNotifiedKey is the ledger setting that marks a decision as notified.
func decisionNotifiedKey(id int64) string {
	return fmt.Sprintf("decision.notified.D-%d", id)
}

// notifyUserOfDecision sends the one desktop notification of the open decision
// id, best effort. The mark is set only after a send with no error, so a
// decision already marked sends nothing and a failed send can be tried again.
func (a *App) notifyUserOfDecision(repo string, l *ledger.Ledger, id int64, question string) {
	key := decisionNotifiedKey(id)
	if v, ok, err := l.Setting(key); err != nil || (ok && v != "") {
		return
	}
	line := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(question)
	if r := []rune(line); len(r) > openDecisionRunes {
		line = string(r[:openDecisionRunes])
	}
	title := fmt.Sprintf("anjir2 %s: a question waits for you", filepath.Base(repo))
	body := fmt.Sprintf("%s (answer: anjir2 decision answer D-%d \"<answer>\")", line, id)
	ctx, cancel := context.WithTimeout(context.Background(), openDecisionTimeout)
	defer cancel()
	if err := decisionUserNotifier(a, repo).ShowNotification(ctx, title, body); err != nil {
		return
	}
	_ = l.SetSetting(key, "1")
}
