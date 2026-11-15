package deliver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// clock is the time source of the inbox file name; a test replaces it.
var clock = time.Now

// viaInbox is the fallback: the whole message goes to a file of the seat's
// inbox and one line in the pane names the file.
func viaInbox(ctx context.Context, p Panes, t Target, from, text, why string) (Result, error) {
	if t.InboxDir == "" {
		return Result{}, fmt.Errorf("deliver: no inbox folder for the %s seat (%s)", t.Seat, why)
	}
	path, err := writeInbox(t.InboxDir, t.Seat, text)
	if err != nil {
		return Result{}, fmt.Errorf("deliver: %w", err)
	}
	res, err := p.Send(ctx, t.Pane, pointerLine(from, path))
	if err != nil {
		if cerr := ctx.Err(); cerr != nil && !errors.Is(err, cerr) {
			err = fmt.Errorf("%w: %w", err, cerr)
		}
		return Result{}, fmt.Errorf("deliver: the message is in %s but the pointer line was not sent: %w", path, err)
	}
	return Result{Path: path, Queued: res == herdr.Queued || res == herdr.QueuedTyping || res == herdr.QueuedHold, Held: res == herdr.QueuedHold, Typing: res == herdr.QueuedTyping, Why: why}, nil
}

// pointerLine is the one line typed into the pane.
func pointerLine(from, path string) string {
	if from == "" {
		return "anjir2: message, read " + path
	}
	return "anjir2: message from " + from + ", read " + path
}

// writeInbox stores text as <inbox>/<seat>/<UTC time>-<n>.md and returns the
// absolute path. The time is sortable; n counts up until the name is free, so
// two messages in one second get two files. The seat folder is 0700 and the
// file 0600, like the other private files of the inbox.
func writeInbox(inbox, seat, text string) (string, error) {
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		return "", fmt.Errorf("create inbox: %w", err)
	}
	dir := filepath.Join(inbox, seat)
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		return "", fmt.Errorf("create seat inbox: %w", err)
	}
	stamp := clock().UTC().Format("20060102T150405Z")
	for n := 1; ; n++ {
		path := filepath.Join(dir, fmt.Sprintf("%s-%d.md", stamp, n))
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("create message file: %w", err)
		}
		_, werr := f.WriteString(text + "\n")
		cerr := f.Close()
		if err := errors.Join(werr, cerr); err != nil {
			return "", fmt.Errorf("write message file: %w", err)
		}
		return filepath.Abs(path)
	}
}
