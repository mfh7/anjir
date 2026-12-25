package live

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/draw"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// DetailFunc is the detail function of the board; it is draw.DetailFunc, kept
// here so cmd/anjir2 names it through this package.
type DetailFunc = draw.DetailFunc

// ErrUpdated is returned by RunLive when the executable changed and the board
// must be restarted.
var ErrUpdated = errors.New("board: executable updated")

// Run shows the board of repo on the terminal until q or Ctrl-C. It redraws
// every second, and at once on a resize. It uses the alternate screen, hides
// the cursor, and restores the screen, the cursor and the line mode when it
// returns. Run is shorthand for RunWith(repo, nil).
func Run(repo string) error {
	return RunWith(repo, nil)
}

// RunWith is RunWithDetail with no detail view: Enter does nothing.
func RunWith(repo string, probe board.PaneProbe) error {
	return RunWithDetail(repo, probe, nil)
}

// RunWithDetail shows the board of repo on the terminal until q or Ctrl-C. It
// redraws every second, at once on a resize, and at once on every key: the
// arrows, PageUp and PageDown, Home and End move the selection and scroll the
// body (see draw.View). Enter opens the detail of the selected task: the text the
// detail function returns for it, reloaded every second while it is open. Esc
// goes back from the detail, and q quits from there or from the list; in the
// list Esc does nothing. It uses the alternate screen, hides the cursor, and
// restores the screen, the cursor and the line mode when it returns. The probe
// reads pane states for the seat strip; nil means no herdr. A nil detail means
// Enter does nothing.
func RunWithDetail(repo string, probe board.PaneProbe, detail DetailFunc) error {
	return RunLive(repo, probe, detail, nil)
}

// RunLive is RunWithDetail with an update check: when updated reports true on a
// tick, the loop returns ErrUpdated instead of drawing. A nil updated is off.
func RunLive(repo string, probe board.PaneProbe, detail DetailFunc, updated func() bool) error {
	defer term.MuteStderr(os.Stderr)()
	restore := term.RawMode(os.Stdin)
	defer restore()
	fmt.Fprint(os.Stdout, "\x1b[?1049h\x1b[?25l\x1b[2J")
	defer fmt.Fprint(os.Stdout, "\x1b[?25h\x1b[?1049l")

	keys := term.ReadKeys(os.Stdin, term.EscWait)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)

	resize := make(chan os.Signal, 1)
	if sigs := term.ResizeSignals(); len(sigs) > 0 {
		signal.Notify(resize, sigs...)
		defer signal.Stop(resize)
	}

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	// The watchdog's green dot blinks: every 500 ms the frame is drawn again
	// from the snapshot it has, with no read (blink).
	blink := time.NewTicker(blinkPeriod)
	defer blink.Stop()

	// The loop goroutine owns the loop: keys, ticks and resizes all run here.
	// One cache for the whole run: it keeps git and the disk off most reloads.
	header := board.NewHeaderCache(board.GitDisk{})
	// The quota usage is read in the background, so no frame waits for it.
	usage := board.NewUsageCache(board.HomeUsage{}, false)
	l := &liveLoop{
		read:    func() board.Snapshot { return loadFrame(repo, probe, header, usage) },
		detail:  detail,
		color:   term.ColorOn(os.LookupEnv),
		size:    func() (int, int) { return term.Size(os.Stdout) },
		out:     os.Stdout,
		now:     time.Now,
		updated: updated,
		v:       draw.View{CanDetail: detail != nil, Pane: os.Getenv("HERDR_PANE_ID")},
	}
	l.reload()
	l.show()
	for {
		select {
		case <-tick.C:
			if err := l.tick(); err != nil {
				return err
			}
		case <-blink.C:
			l.blink()
		case <-resize:
			l.reload()
			l.show()
		case k, ok := <-keys:
			if !ok {
				// The input ended: no more keys, but the board goes on.
				keys = nil
				continue
			}
			if l.key(k) {
				return nil
			}
		case <-stop:
			return nil
		}
	}
}

// liveLoop is the state of the live board and its three events: a key, a tick
// and a resize. It draws to out after each of them.
type liveLoop struct {
	read    func() board.Snapshot
	detail  DetailFunc
	color   bool
	size    func() (width, height int)
	out     io.Writer
	now     func() time.Time
	updated func() bool

	snap board.Snapshot
	// text is the detail text of the open task, or "error: ..." when the
	// detail function failed. It is kept here, not in the view.
	text string
	v    draw.View
}

// reload reads the ledger and the panes into the snapshot.
func (l *liveLoop) reload() {
	l.snap = l.read()
}

// load calls the detail function for the open task and keeps its text, or the
// error as "error: <message>".
func (l *liveLoop) load() {
	if l.detail == nil {
		l.text = ""
		return
	}
	t, err := l.detail(l.v.Open)
	if err != nil {
		t = "error: " + err.Error()
	}
	l.text = t
}

// tick is the one-second event: an update ends the loop, else the snapshot is
// read again, and in the detail view the text is loaded again.
func (l *liveLoop) tick() error {
	if l.updated != nil && l.updated() {
		return ErrUpdated
	}
	l.reload()
	if l.v.Mode == draw.ModeDetail {
		l.load()
	}
	l.show()
	return nil
}

// blinkPeriod is one phase of the watchdog's blinking dot.
const blinkPeriod = 500 * time.Millisecond

// blink flips the dot of an on-time watchdog and draws the frame again from the
// snapshot it has; it reads nothing. A watchdog that is late, stale or stopped
// has a steady dot: the phase goes back to on and nothing is drawn.
func (l *liveLoop) blink() {
	if _, level := l.snap.WatchdogState.HeartbeatAge(l.now()); level != watchdogstate.HeartGreen {
		l.v.Blink = false
		return
	}
	l.v.Blink = !l.v.Blink
	l.show()
}

// key applies one key and redraws. It reports whether the key quits. Enter
// that opens a detail, from the list or the history, loads its text once, here.
func (l *liveLoop) key(k term.Key) bool {
	w, h := l.size()
	room := draw.BodyRoom(l.snap, w, h)
	switch l.v.Mode {
	case draw.ModeDetail:
		room = draw.DetailRoom(h)
	case draw.ModeHistory:
		room = draw.HistoryRoom(h)
	}
	was := l.v.Mode
	next, quit := l.v.Place(l.snap, w, h).Apply(k, l.snap, room)
	l.v = next
	if quit {
		return true
	}
	if was != draw.ModeDetail && l.v.Mode == draw.ModeDetail {
		l.load()
	}
	l.show()
	return false
}

// show draws the frame: the board, the history, or the detail of the open
// task. The detail line count is set for the frame's width, and DetailTop is
// kept within it.
func (l *liveLoop) show() {
	w, h := l.size()
	l.v = l.v.Place(l.snap, w, h)
	if l.v.Mode == draw.ModeDetail {
		l.v = l.v.WithText(len(draw.WrapDetail(l.text, draw.LineWidth(w))), draw.DetailRoom(h))
		io.WriteString(l.out, paintFrame(draw.RenderDetail(l.v.Open, l.text, l.v.DetailTop, w, h, l.color)))
		return
	}
	if l.v.Mode == draw.ModeHistory {
		io.WriteString(l.out, paintFrame(draw.RenderHistory(l.snap, l.v, w, h, l.now(), l.color)))
		return
	}
	io.WriteString(l.out, paintView(l.snap, l.v, w, h, l.now(), l.color))
}

// ModelsOf returns the project's [models] tables of repo, read once per load
// like the board's stall bound. A config that cannot be read gives nil (no cap,
// no window); unknown-key warnings are dropped, as stallFor drops them.
func ModelsOf(repo string) map[string]config.ModelOverride {
	p, _, err := config.LoadForRead(repo)
	if err != nil {
		return nil
	}
	return p.Models
}

// loadFrame reads the ledger of repo with the probe, the header cache (nil: no
// git and disk fields) and the usage cache (nil: no quota usage). A read error
// is the snapshot's Err, shown in the frame.
func loadFrame(repo string, probe board.PaneProbe, header *board.HeaderCache, usage *board.UsageCache) board.Snapshot {
	snap, err := board.LoadWith(repo, board.Options{Probe: probe, Header: header, Usage: usage, Models: ModelsOf(repo)})
	if err != nil {
		snap.Err = err.Error()
	}
	return snap
}

// paintView is the bytes of one redraw of the frame of s under v.
func paintView(s board.Snapshot, v draw.View, w, h int, now time.Time, color bool) string {
	return paintFrame(draw.RenderView(s, v, w, h, now, color))
}

// paintFrame is the bytes of one redraw of a frame: the cursor goes home, each
// line is erased before it is written, and the rest of the screen is cleared.
// The erase goes before the line because an erase after a line that fills the
// pane's last cell would wipe that cell (D-59).
func paintFrame(frame string) string {
	lines := strings.Split(frame, "\n")
	for i, line := range lines {
		lines[i] = "\x1b[2K" + line
	}
	return "\x1b[H" + strings.Join(lines, "\n") + "\x1b[J"
}
