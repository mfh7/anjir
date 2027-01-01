// Package dashboard runs anjir2 dashboard: it reads the quota of every machine
// lane through internal/quota, off the frame path, and draws it with the
// layout package until q or Ctrl-C. It reads every 5 minutes; r reads at once,
// at most once a minute (D-1904).
package dashboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/dashboard/internal/layout"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// Read intervals (D-1904): a read every readEvery, and r reads at once when
// no read runs and the last one started forceEvery or more before.
const (
	readEvery  = 5 * time.Minute
	forceEvery = time.Minute
)

// readTimeout bounds one read's context; the engine's HTTP reads have their
// own 15 s bound, so a read rarely meets it.
const readTimeout = 30 * time.Second

// Options are the flags of anjir2 dashboard (decision 5).
type Options struct {
	Compact bool // the narrow form at any width
	Full    bool // bars of 30 cells at every width
}

// Reader reads the quota lines of every machine lane.
type Reader func(ctx context.Context) []quota.Line

// readHome reads the quota lines of the user's home. A home or settings file
// that cannot be read gives no lines. A PlainOnly line is dropped unless it
// has ended, so the dashboard hides a canceled Claude login and gains no other
// PlainOnly row.
func readHome(ctx context.Context) []quota.Line {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	s, _, err := quota.LoadSettings(home)
	if err != nil {
		return nil
	}
	var out []quota.Line
	for _, l := range quota.NewBuiltin(home, s).Machine(ctx) {
		if l.PlainOnly && !l.Ended {
			continue
		}
		out = append(out, l)
	}
	return out
}

// events are the inputs of the loop besides its context: the one-second tick,
// a resize and the keys.
type events struct {
	tick   <-chan time.Time
	resize <-chan os.Signal
	keys   <-chan term.Input
}

// running is set while a Run owns the terminal.
var running atomic.Bool

// Run draws the dashboard on the terminal until q, Ctrl-C or the end of ctx
// (the command's context ends on SIGINT and SIGTERM). It uses the alternate
// screen, hides the cursor, and restores the screen, the cursor and the line
// mode when it returns. A second Run while one runs returns an error and
// leaves the terminal alone.
func Run(ctx context.Context, opts Options) error {
	if !running.CompareAndSwap(false, true) {
		return errors.New("dashboard: already running")
	}
	defer running.Store(false)
	defer term.MuteStderr(os.Stderr)()
	restore := term.RawMode(os.Stdin)
	defer restore()
	fmt.Fprint(os.Stdout, "\x1b[?1049h\x1b[?25l\x1b[2J")
	defer fmt.Fprint(os.Stdout, "\x1b[?25h\x1b[?1049l")

	resize := make(chan os.Signal, 1)
	if sigs := term.ResizeSignals(); len(sigs) > 0 {
		signal.Notify(resize, sigs...)
		defer signal.Stop(resize)
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	l := &loop{
		read:  readHome,
		now:   time.Now,
		size:  func() (int, int) { return term.Size(os.Stdout) },
		out:   os.Stdout,
		color: term.ColorOn(os.LookupEnv),
		opts:  opts,
	}
	return l.run(ctx, events{tick: tick.C, resize: resize, keys: term.ReadInput(os.Stdin, term.EscWait)})
}

// loop is the state of the running dashboard. Only the goroutine of run
// touches it; a read runs in its own goroutine and hands its lines back.
type loop struct {
	read  Reader
	now   func() time.Time
	size  func() (width, height int)
	out   io.Writer
	color bool
	opts  Options
	spawn func(func()) // runs a read; nil runs it in a new goroutine

	lines   []quota.Line
	updated time.Time // when the last read ended; zero: none has
	started time.Time // when the last read started; zero: none has
	reading bool
}

// run draws at once, starts the first read, and then handles the events until
// a quit key or the end of ctx.
func (l *loop) run(ctx context.Context, ev events) error {
	done := make(chan result, 1)
	l.due(ctx, done, readEvery)
	l.show()
	keys := ev.keys
	for {
		select {
		case <-ctx.Done():
			return nil
		case res := <-done:
			l.got(res)
			l.show()
		case <-ev.tick:
			l.due(ctx, done, readEvery)
			l.show()
		case <-ev.resize:
			l.show()
		case k, ok := <-keys:
			if !ok {
				keys = nil // the input ended; the dashboard goes on
				continue
			}
			switch {
			case k.Key == term.KeyQuit, k.Key == term.KeyRune && k.Rune == 'q':
				return nil
			case k.Key == term.KeyRune && k.Rune == 'r':
				l.due(ctx, done, forceEvery)
			}
		}
	}
}

// result is a finished read: its lines and the time it ended.
type result struct {
	lines []quota.Line
	at    time.Time
}

// due starts a read when none runs and none started within every before now.
// time.Now carries a monotonic reading, so a wall-clock change does not move
// the intervals. The read's result comes back on done.
func (l *loop) due(ctx context.Context, done chan<- result, every time.Duration) {
	now := l.now()
	if l.reading || (!l.started.IsZero() && now.Sub(l.started) < every) {
		return
	}
	l.reading, l.started = true, now
	read := func() {
		rctx, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		lines := l.read(rctx)
		done <- result{lines, l.now()}
	}
	if l.spawn != nil {
		l.spawn(read)
		return
	}
	go read()
}

// got shows a read's lines through carry; "updated" is when the read ended,
// not when the loop took its result.
func (l *loop) got(res result) {
	l.lines = carry(l.lines, res.lines)
	l.updated = res.at
	l.reading = false
}

// carry is the lines of a new read, where an account whose new lines all
// failed (state unknown) keeps its last lines that had a reading, marked
// stale, as v1 kept them (scripts/quota:396-397). A read with no lines at all
// keeps every last line that way. Lines that were expired or failed stay so.
// An account whose new lines hold an Ended line is not a failed read: its new
// lines replace the old ones, so the account disappears with the read that
// says it ended. An account whose last lines are Ended and whose new lines all
// failed without Ended keeps its Ended lines, so one failed read does not
// bring it back as waiting…; a new line with a reading shows it again. A kept
// line takes the display name and plan of the account's new failed line when
// that has them, so the header keeps the newest names.
func carry(last, next []quota.Line) []quota.Line {
	if len(next) == 0 {
		return staled(last)
	}
	byAccount := map[[2]string][]quota.Line{}
	for _, l := range last {
		k := [2]string{l.Lane, l.Account}
		byAccount[k] = append(byAccount[k], l)
	}
	failed := map[[2]string]bool{}
	ended := map[[2]string]bool{}
	for _, l := range next {
		k := [2]string{l.Lane, l.Account}
		if _, seen := failed[k]; !seen {
			failed[k] = true
		}
		failed[k] = failed[k] && l.State == "unknown"
		if l.Ended {
			ended[k] = true
		}
	}
	for k := range ended {
		failed[k] = false
	}
	out := make([]quota.Line, 0, len(next))
	kept := map[[2]string]bool{}
	for _, l := range next {
		k := [2]string{l.Lane, l.Account}
		old := staled(byAccount[k])
		if !failed[k] || (!hasReading(old) && !hasEnded(old)) {
			out = append(out, l)
			continue
		}
		if !kept[k] {
			kept[k] = true
			for i := range old {
				if l.Name != "" {
					old[i].Name = l.Name
				}
				if l.Plan != "" {
					old[i].Plan = l.Plan
				}
			}
			out = append(out, old...)
		}
	}
	return out
}

// staled returns a copy of lines where every ok line is stale.
func staled(lines []quota.Line) []quota.Line {
	out := make([]quota.Line, len(lines))
	for i, l := range lines {
		if l.State == "ok" {
			l.State = "stale"
		}
		out[i] = l
	}
	return out
}

// hasReading reports whether a line of lines has a reading to keep.
func hasReading(lines []quota.Line) bool {
	for _, l := range lines {
		if l.State == "ok" || l.State == "stale" {
			return true
		}
	}
	return false
}

// hasEnded reports whether a line of lines has Ended set.
func hasEnded(lines []quota.Line) bool {
	for _, l := range lines {
		if l.Ended {
			return true
		}
	}
	return false
}

// visible returns lines without every account whose lines hold an Ended one.
// The loop keeps those lines in its state; only the frame lacks them.
func visible(lines []quota.Line) []quota.Line {
	ended := map[[2]string]bool{}
	for _, l := range lines {
		if l.Ended {
			ended[[2]string{l.Lane, l.Account}] = true
		}
	}
	out := make([]quota.Line, 0, len(lines))
	for _, l := range lines {
		if ended[[2]string{l.Lane, l.Account}] {
			continue
		}
		out = append(out, l)
	}
	return out
}

// show draws the frame: the cursor goes home, each line is erased before it
// is written (D-59), and the rest of the screen is cleared.
func (l *loop) show() {
	w, _ := l.size()
	frame := layout.Frame(layout.Input{
		Lines: visible(l.lines), Width: w, Updated: l.updated, Now: l.now(),
		Color: l.color, Compact: l.opts.Compact, Full: l.opts.Full,
	})
	rows := strings.Split(frame, "\n")
	for i, r := range rows {
		rows[i] = "\x1b[2K" + r
	}
	io.WriteString(l.out, "\x1b[H"+strings.Join(rows, "\n")+"\x1b[J")
}
