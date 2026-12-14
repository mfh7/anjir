package app

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestStatusRefreshUnmeasured: the refresher's unmeasured state ends the seat's
// line with the model and the fix; a seat without it keeps today's line.
func TestStatusRefreshUnmeasured(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	withLedger(t, repo, func(l *ledger.Ledger) {
		if err := l.SetSetting("refresh.manager.unmeasured", "glm-5-3-flash"); err != nil {
			t.Fatal(err)
		}
	})
	got := runStatus(t, repo)
	for _, line := range []string{
		"manager  configured: not set  observed: not observed  refresh: unmeasured (model glm-5-3-flash: window unknown; anjir2 set refresh.manager.window <tokens>)\n",
		"architect  configured: not set  observed: not observed\n",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("status lacks %q:\n%s", line, got)
		}
	}
}
