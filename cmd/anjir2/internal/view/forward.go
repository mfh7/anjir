package view

import (
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/live"

	"github.com/mfh7/anjir/v2/internal/board"
)

// DetailFunc is the detail function of the board; it is draw.DetailFunc, kept
// here so cmd/anjir2 names it through this package.
type DetailFunc = live.DetailFunc

// ErrUpdated is returned by RunLive when the executable changed and the board
// must be restarted.
var ErrUpdated = live.ErrUpdated

// Run shows the board of repo on the terminal until q, Esc or Ctrl-C; it is
// live.Run.
func Run(repo string) error {
	return live.Run(repo)
}

// RunWith is RunWithDetail with no detail view: Enter does nothing.
func RunWith(repo string, probe board.PaneProbe) error {
	return live.RunWith(repo, probe)
}

// RunWithDetail shows the board of repo on the terminal until q, Esc or Ctrl-C,
// with the detail view of the selected task; nil means Enter does nothing. It
// is live.RunWithDetail.
func RunWithDetail(repo string, probe board.PaneProbe, detail DetailFunc) error {
	return live.RunWithDetail(repo, probe, detail)
}

// RunLive is RunWithDetail with an update check, which ends the loop with
// ErrUpdated; a nil updated is off. It is live.RunLive.
func RunLive(repo string, probe board.PaneProbe, detail DetailFunc, updated func() bool) error {
	return live.RunLive(repo, probe, detail, updated)
}
