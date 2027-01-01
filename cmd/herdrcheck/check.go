package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/proc"
)

const (
	// subscribeTimeout covers the pane, the start and the wait for the event.
	subscribeTimeout = 150 * time.Second
	// startTimeout equals the flow's defaultStartTimeout.
	startTimeout    = 90 * time.Second
	eventTimeout    = 30 * time.Second
	agentTimeout    = 45 * time.Second
	boardTimeout    = 90 * time.Second
	frameTimeout    = 45 * time.Second
	paneTextTimeout = 5 * time.Second
	pollEvery       = 250 * time.Millisecond

	logoText = "AnjiR!"
)

// The first prompt is several lines with ASCII, typographic and backtick
// quotes, and a space before its first double quote. The second is the
// T-1741 review case: a double quote, a word, a newline, a word, a double
// quote, with no space or tab.
const (
	promptMultiline = "first line has 'single' quotes\n" +
		"second line says a \"double\" and “curly double” and ‘curly single’ and `backtick`\n" +
		"third line ends it's fine"
	promptQuotedNewline = "\"first\nsecond\""
)

type checker struct {
	client     *herdr.Client
	owned      *herdr.Owned
	runner     herdr.Runner
	anchor     string
	herdrPath  string
	anjirPath  string
	repoDir    string
	tmpDir     string
	claudePath string
	recordPath string
	roots      map[int]string
}

type stepFailure struct {
	step   string
	detail string
}

func (f *stepFailure) Error() string {
	return f.step + ": " + f.detail
}

func (c *checker) failure(step, pane, format string, args ...any) *stepFailure {
	detail := fmt.Sprintf(format, args...)
	if pane != "" {
		text, err := c.readPane(pane)
		if err != nil {
			detail += fmt.Sprintf("; pane text unavailable: %v", err)
		} else {
			detail += fmt.Sprintf("; pane text: %q", text)
		}
	}
	return &stepFailure{step: step, detail: detail}
}

func (c *checker) failureWithText(step, pane, text, format string, args ...any) *stepFailure {
	detail := fmt.Sprintf(format, args...)
	if pane != "" {
		detail += fmt.Sprintf("; pane text: %q", text)
	}
	return &stepFailure{step: step, detail: detail}
}

func (c *checker) readPane(pane string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), paneTextTimeout)
	defer cancel()
	return c.client.Read(ctx, pane, 0)
}

func runChecks(c *checker, out io.Writer) *stepFailure {
	subCtx, cancelSub := context.WithTimeout(context.Background(), subscribeTimeout)
	defer cancelSub()

	pane, err := c.client.NewPane(subCtx, c.repoDir)
	if err != nil {
		return c.failure("subscribe", "", "NewPane: %v", err)
	}
	recordPaneRoot(subCtx, c.runner, pane, c.roots)
	events, err := c.client.Subscribe(subCtx, herdr.EventAgentStatusChanged+":"+pane)
	if err != nil {
		return c.failure("subscribe", pane, "Subscribe: %v", err)
	}
	drainEvents(events)

	startBegan := time.Now()
	if f := c.stepStart(pane); f != nil {
		return f
	}
	startTook := time.Since(startBegan)
	if f := c.awaitEvent(subCtx, events, pane); f != nil {
		return f
	}
	fmt.Fprintf(out, "subscribe: ok (pane %s)\n", pane)
	fmt.Fprintf(out, "start: ok (%s)\n", startTook.Round(100*time.Millisecond))
	if f := c.stepAgent(pane, out); f != nil {
		return f
	}
	boardPane, f := c.stepBoard(c.anchor, out)
	if f != nil {
		return f
	}
	return c.stepFrame(boardPane, out)
}

// drainEvents discards events buffered before the stand-in starts, so only an
// event raised after step b begins the stand-in can satisfy step a.
func drainEvents(events <-chan herdr.Event) {
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

func (c *checker) awaitEvent(ctx context.Context, events <-chan herdr.Event, pane string) *stepFailure {
	timer := time.NewTimer(eventTimeout)
	defer timer.Stop()
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return c.failure("subscribe", pane, "event stream closed before %s for pane %s", herdr.EventAgentStatusChanged, pane)
			}
			if ev.Kind == herdr.EventStreamResumed {
				continue
			}
			if ev.Kind == herdr.EventAgentStatusChanged && ev.PaneID == pane {
				return nil
			}
		case <-timer.C:
			return c.failure("subscribe", pane, "no %s event for pane %s within %s", herdr.EventAgentStatusChanged, pane, eventTimeout)
		case <-ctx.Done():
			return c.failure("subscribe", pane, "no %s event for pane %s: %v", herdr.EventAgentStatusChanged, pane, ctx.Err())
		}
	}
}

func (c *checker) stepStart(pane string) *stepFailure {
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	argv := []string{
		"env", "TMPDIR=" + c.tmpDir, c.claudePath,
		promptMultiline, promptQuotedNewline,
	}
	if err := c.client.RunCommand(ctx, pane, argv); err != nil {
		return c.failure("start", pane, "RunCommand: %v", err)
	}
	rec, err := waitStandinRecord(ctx, c.recordPath)
	if err != nil {
		return c.failure("start", pane, "%v; launcher: %s", err, c.launcherState())
	}
	wantArgs := []string{promptMultiline, promptQuotedNewline}
	if len(rec.Args) != len(wantArgs) {
		return c.failure("start", pane, "arguments count %d, want %d: got %q, want %q", len(rec.Args), len(wantArgs), rec.Args, wantArgs)
	}
	for i := range wantArgs {
		if rec.Args[i] != wantArgs[i] {
			return c.failure("start", pane, "argument %d differs: got %q, want %q", i, rec.Args[i], wantArgs[i])
		}
	}
	for _, v := range []struct{ name, got, want string }{
		{"TMPDIR", rec.TMPDIR, c.tmpDir},
		{"TMP", rec.TMP, c.tmpDir},
		{"TEMP", rec.TEMP, c.tmpDir},
	} {
		if v.got != v.want {
			return c.failure("start", pane, "%s differs: got %q, want %q", v.name, v.got, v.want)
		}
	}
	return nil
}

func (c *checker) launcherState() string {
	ctx, cancel := context.WithTimeout(context.Background(), paneTextTimeout)
	defer cancel()
	all, err := proc.List(ctx, proc.ExecRunner)
	if err != nil {
		return fmt.Sprintf("process list unavailable: %v", err)
	}
	return launcherState(all)
}

func launcherState(all []proc.Proc) string {
	var found []string
	for _, p := range all {
		if strings.Contains(strings.ToLower(p.Command), "powershell") &&
			strings.Contains(p.Command, "anjir2-prompts") {
			found = append(found, fmt.Sprintf("pid %d elapsed %s", p.PID, p.Elapsed))
		}
	}
	if len(found) == 0 {
		return "no launcher process"
	}
	return strings.Join(found, "; ")
}

func waitStandinRecord(ctx context.Context, path string) (standinRecord, error) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		data, err := os.ReadFile(path)
		if err == nil {
			var rec standinRecord
			if err := json.Unmarshal(data, &rec); err != nil {
				return standinRecord{}, fmt.Errorf("read stand-in record %s: %v", path, err)
			}
			return rec, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return standinRecord{}, fmt.Errorf("no stand-in record at %s within %s: %v", path, startTimeout, lastErr)
		case <-ticker.C:
		}
	}
}

// recordPaneRoot records a pane's shell pid and command line, so cleanup can
// stop that shell's tree even when the server has already exited.
func recordPaneRoot(parent context.Context, r herdr.Runner, pane string, roots map[int]string) {
	if roots == nil || pane == "" {
		return
	}
	ctx, cancel := context.WithTimeout(parent, paneTextTimeout)
	defer cancel()
	out, err := r.Run(ctx, "pane", "process-info", "--pane", pane)
	if err != nil {
		return
	}
	var reply struct {
		Result struct {
			ProcessInfo struct {
				ShellPID int `json:"shell_pid"`
			} `json:"process_info"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(out), &reply) != nil {
		return
	}
	pid := reply.Result.ProcessInfo.ShellPID
	if pid <= 0 {
		return
	}
	all, err := proc.List(ctx, proc.ExecRunner)
	if err != nil {
		return
	}
	for _, p := range all {
		if p.PID == pid {
			roots[pid] = p.Command
			return
		}
	}
}

func (c *checker) stepAgent(pane string, out io.Writer) *stepFailure {
	ctx, cancel := context.WithTimeout(context.Background(), agentTimeout)
	defer cancel()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	last := "no reply yet"
	for {
		st, err := c.client.PaneState(ctx, pane)
		if err != nil {
			last = fmt.Sprintf("PaneState error: %v", err)
		} else if st.HasAgent {
			fmt.Fprintf(out, "agent: ok (status %s)\n", st.Status)
			return nil
		} else {
			last = fmt.Sprintf("Exists=%v HasAgent=%v Status=%q", st.Exists, st.HasAgent, st.Status)
		}
		select {
		case <-ctx.Done():
			return c.failure("agent", pane, "PaneState did not report HasAgent within %s: got %s", agentTimeout, last)
		case <-ticker.C:
		}
	}
}

func (c *checker) stepBoard(anchor string, out io.Writer) (string, *stepFailure) {
	ctx, cancel := context.WithTimeout(context.Background(), boardTimeout)
	defer cancel()
	argv := []string{c.anjirPath, "board", "--repo", c.repoDir}
	boardPane, err := c.owned.NewBoardPane(ctx, argv, 23)
	if boardPane != "" {
		recordPaneRoot(context.Background(), c.runner, boardPane, c.roots)
	}
	if err != nil {
		pane := boardPane
		if pane == "" {
			pane = anchor
		}
		return "", c.failure("board", pane, "NewBoardPane: %v", err)
	}
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	for !c.owned.BoardPaneOpen(ctx, boardPane) {
		select {
		case <-ctx.Done():
			return "", c.failure("board", boardPane, "BoardPaneOpen(%s) stayed false within %s", boardPane, boardTimeout)
		case <-ticker.C:
		}
	}
	var got string
	for {
		p, ok := c.owned.FindBoardPane(ctx, anchor)
		if ok {
			got = p
			if p == boardPane {
				break
			}
			return "", c.failure("board", boardPane, "FindBoardPane(%s) = %q, want %q", anchor, p, boardPane)
		}
		select {
		case <-ctx.Done():
			return "", c.failure("board", boardPane, "FindBoardPane(%s) did not return %q within %s; got %q", anchor, boardPane, boardTimeout, got)
		case <-ticker.C:
		}
	}
	anchorCtx, cancelAnchor := context.WithTimeout(context.Background(), paneTextTimeout)
	anchorOpen := c.owned.BoardPaneOpen(anchorCtx, anchor)
	cancelAnchor()
	if anchorOpen {
		return "", c.failure("board", anchor, "BoardPaneOpen(%s) = true for the plain anchor pane, want false", anchor)
	}
	fmt.Fprintf(out, "board: ok (pane %s)\n", boardPane)
	return boardPane, nil
}

func (c *checker) stepFrame(pane string, out io.Writer) *stepFailure {
	ctx, cancel := context.WithTimeout(context.Background(), frameTimeout)
	defer cancel()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	var last string
	var lastErr error
	for {
		text, err := c.owned.Read(ctx, pane, 0)
		if err != nil {
			lastErr = err
		} else {
			last, lastErr = text, nil
			if strings.Contains(text, logoText) {
				if err := checkPlainFrame(text); err != nil {
					return c.failureWithText("frame", pane, text, "%v", err)
				}
				fmt.Fprintln(out, "frame: ok")
				return nil
			}
		}
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return c.failure("frame", pane, "Read did not succeed within %s: %v", frameTimeout, lastErr)
			}
			return c.failureWithText("frame", pane, last, "pane text lacks %s within %s", logoText, frameTimeout)
		case <-ticker.C:
		}
	}
}

func checkPlainFrame(text string) error {
	if !strings.Contains(text, logoText) {
		return fmt.Errorf("pane text lacks %s", logoText)
	}
	if strings.ContainsRune(text, '\x1b') {
		return errors.New("pane text holds an ESC byte")
	}
	for _, code := range []string{"[1;38;2;", "[38;2;", "[0m"} {
		if strings.Contains(text, code) {
			return fmt.Errorf("pane text holds literal colour code %q", code)
		}
	}
	return nil
}
