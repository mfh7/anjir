package deliver

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// The verified Pi target. A public pane id names a view, not a terminal: herdr
// may answer an alias or a moved id with the canonical pane, and two terminals
// can share one session file. The native send therefore binds the endpoint to
// the terminal and the session, and proves the pane is the session it claims
// before a byte leaves.
//
// The proof is a bounded observation, not an atomic herdr transaction: the
// supplied pane session is checked, the processes of its canonical pane are
// read once, and the pane session is read again, all under one deadline.

// piProofTimeout bounds one identity proof, every command it issues together.
// The caller's own deadline still ends the proof first when it is earlier.
var piProofTimeout = 2 * time.Second

// piTerminalMaxBytes bounds the opaque terminal id. A longer value is not a
// terminal herdr reports, so it cannot authorize a send.
const piTerminalMaxBytes = 128

// ResolvePiTarget proves that pane is the Pi session ps describes and returns
// the native target bound to the verified terminal and session file. The reason
// is empty when the target is usable. Every production native send calls it
// before a byte, so a target is never dialed from a snapshot alone.
func ResolvePiTarget(ctx context.Context, p Panes, ps herdr.PaneSession, pane string) (PiQueueTarget, string) {
	target, why, _ := resolvePiTarget(ctx, p, ps, pane)
	return target, why
}

// resolvePiTarget is ResolvePiTarget with the cause of the refusal, which the
// sender needs to name the right cure for a Pi pane. One deadline bounds every
// read it issues, and a value that changes between two reads refuses: this is a
// bounded observation, not an atomic herdr transaction.
func resolvePiTarget(ctx context.Context, p Panes, ps herdr.PaneSession, pane string) (PiQueueTarget, string, piRefusalCause) {
	ctx, cancel := context.WithTimeout(ctx, piProofTimeout)
	defer cancel()
	b, why, cause := piBindingFor(ps, nil, pane)
	if why != "" {
		return PiQueueTarget{}, why, cause
	}
	if ps.CanonicalPane == "" {
		return PiQueueTarget{}, "herdr reports no canonical pane for the pane", piBindingOther
	}
	pl, ok := p.(processLister)
	if !ok {
		return PiQueueTarget{}, "this client cannot report the pane's processes", piBindingOther
	}
	info, err := pl.ProcessInfo(ctx, ps.CanonicalPane)
	if err != nil {
		return PiQueueTarget{}, "herdr could not read the pane's processes: " + err.Error(), piBindingOther
	}
	if info.PaneID != ps.CanonicalPane {
		return PiQueueTarget{}, fmt.Sprintf("the process list names pane %q, not the canonical pane %q", info.PaneID, ps.CanonicalPane), piBindingOther
	}
	procs := piProcesses(info.Foreground)
	switch len(procs) {
	case 0:
		return PiQueueTarget{}, "the pane has no pi process in the foreground", piBindingOther
	case 1:
	default:
		return PiQueueTarget{}, fmt.Sprintf("the pane has %d pi processes in the foreground, want one", len(procs)), piBindingOther
	}
	if procs[0].PID <= 0 {
		return PiQueueTarget{}, "herdr reports no valid pid for the pi process", piBindingOther
	}
	again, err := p.PaneSession(ctx, ps.CanonicalPane)
	if err != nil {
		return PiQueueTarget{}, "herdr could not re-read the pane session: " + err.Error(), piBindingOther
	}
	if why := changedBinding(ps, b.SessionFile, again); why != "" {
		return PiQueueTarget{}, why, piBindingOther
	}
	return PiQueueTarget{SessionFile: b.SessionFile, b: b}, "", piBindingUsable
}

// changedBinding is the reason the second read of the pane session is no longer
// the binding the first read named, or "" when the two agree.
func changedBinding(ps herdr.PaneSession, sessionFile string, again herdr.PaneSession) string {
	switch {
	case !again.Exists || again.Agent != "pi":
		return "the pane is no longer the pi session it was"
	case again.CanonicalPane != ps.CanonicalPane:
		return "the canonical pane changed between the two reads"
	case again.TerminalID != ps.TerminalID:
		return "the terminal changed between the two reads"
	}
	file, err := normalizeSessionFile(again.SessionPath)
	if err != nil {
		return err.Error()
	}
	if file != sessionFile {
		return "the Pi session file changed between the two reads"
	}
	return ""
}

// piProcesses returns the foreground processes that are pi: one named pi, or
// one whose argv0 names pi. A node process, or a cmdline that mentions pi, is
// not a pi process.
func piProcesses(procs []herdr.ForegroundProc) []herdr.ForegroundProc {
	var out []herdr.ForegroundProc
	for _, f := range procs {
		if f.Name == "pi" || filepath.Base(f.Argv0) == "pi" {
			out = append(out, f)
		}
	}
	return out
}

// checkPiTerminal checks the opaque terminal id: present, valid UTF-8, at most
// piTerminalMaxBytes bytes, and free of a newline or NUL. No prefix is assumed:
// the id is hashed as it is.
func checkPiTerminal(id string) error {
	switch {
	case id == "":
		return errors.New("herdr reports no terminal id for the pane")
	case !utf8.ValidString(id):
		return errors.New("the terminal id is not valid UTF-8")
	case len(id) > piTerminalMaxBytes:
		return fmt.Errorf("the terminal id is over %d bytes", piTerminalMaxBytes)
	case strings.ContainsAny(id, "\n\x00"):
		return errors.New("the terminal id holds a newline or NUL")
	}
	return nil
}
