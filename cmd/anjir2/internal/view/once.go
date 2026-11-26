package view

import (
	"io"
	"os"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/draw"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/live"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// Size is the terminal size of f; it is term.Size, kept here so cmd/anjir2
// keeps calling board.Size.
func Size(f *os.File) (width, height int) {
	return term.Size(f)
}

// Once writes one frame without escape codes, followed by a newline. The
// error of a failed read is shown in the frame and returned. Once is shorthand
// for OnceWith(repo, out, width, height, nil).
func Once(repo string, out io.Writer, width, height int) error {
	return OnceWith(repo, out, width, height, nil)
}

// OnceWith writes one frame without escape codes, followed by a newline. The
// error of a failed read is shown in the frame and returned. The probe reads
// pane states for the seat strip; nil means no herdr. The frame's footer names
// HERDR_PANE_ID, the pane the board runs in, as the live view's does.
func OnceWith(repo string, out io.Writer, width, height int, probe board.PaneProbe) error {
	snap, err := board.LoadWith(repo, board.Options{Probe: probe, Header: board.NewHeaderCache(board.GitDisk{}), Usage: board.NewUsageCache(board.HomeUsage{}, true), Models: live.ModelsOf(repo)})
	if err != nil {
		snap.Err = err.Error()
	}
	v := draw.View{Pane: os.Getenv("HERDR_PANE_ID")}
	frame := draw.RenderView(snap, v, width, height, time.Now(), false)
	if _, werr := io.WriteString(out, frame+"\n"); werr != nil {
		return werr
	}
	return err
}
