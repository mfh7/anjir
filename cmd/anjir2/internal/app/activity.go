package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// activitySeq makes the token of each mark unique within the process.
var activitySeq atomic.Int64

// MarkActivity records text as what the manager or architect whose herdr pane
// runs this process (HERDR_PANE_ID) does from now, in the setting
// board.ActivityKey, so the board's now box names it (D-1668). The value
// carries a token unique to this mark (start nanoseconds, process id and a
// counter). It returns the function that ends the mark: one conditional delete
// of exactly this value, so a later mark of the same seat stays. It only opens
// an existing ledger and never creates one. A process outside a seat pane, a
// missing ledger and every ledger error record nothing, and the returned
// function then does nothing; a failed end leaves the mark (a stated limit).
func MarkActivity(repo, text string, now time.Time) func() {
	none := func() {}
	pane := os.Getenv("HERDR_PANE_ID")
	if pane == "" {
		return none
	}
	path := filepath.Join(repo, ledgerPath)
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		return none
	}
	seat, err := seatOfPane(l, pane)
	l.Close()
	if err != nil || seat == "" {
		return none
	}
	token := fmt.Sprintf("%d-%d-%d", now.UnixNano(), os.Getpid(), activitySeq.Add(1))
	key, value := board.ActivityKey(seat), board.ActivityValue(now, token, text)
	if ledger.MarkSetting(path, key, value) != nil {
		return none
	}
	return func() { _, _ = ledger.UnmarkSetting(path, key, value) }
}
