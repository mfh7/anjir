package usage

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Span is one run's measurement request: the calls by Harness, and by Model when it is set, with timestamps
// from From through To, both inclusive. Model is compared on the part after the last slash, lower-cased, so
// the ledger's "zai/glm-5.3-flash" matches the harness's "glm-5.3-flash".
type Span struct {
	Harness  string
	Model    string
	From, To time.Time
}

// MeasureSpans measures every span for the worktree cwd and returns the usage and the error of each span, in
// the order of spans. A call counts once across all spans of one measurement: it goes to the first span, in
// order, that matches its harness, model and window, so runs that overlap in time (a worker still open while
// its reviewer runs) never count the same call twice. A span with an unsupported harness or an empty cwd
// reports its error and zeros; a harness whose session directory cannot be read fails its spans only.
func (l Locator) MeasureSpans(cwd string, spans []Span) ([]Tokens, []error) {
	tokens := make([]Tokens, len(spans))
	errs := make([]error, len(spans))
	byHarness := map[string][]int{}
	var names []string
	for i, s := range spans {
		if _, ok := harnesses[s.Harness]; !ok {
			errs[i] = fmt.Errorf("usage: harness %q is not supported yet (supported: claude, pi)", s.Harness)
			continue
		}
		if cwd == "" {
			errs[i] = errNoCwd
			continue
		}
		if _, seen := byHarness[s.Harness]; !seen {
			names = append(names, s.Harness)
		}
		byHarness[s.Harness] = append(byHarness[s.Harness], i)
	}
	if len(names) == 0 {
		return tokens, errs
	}
	loc, err := l.resolve()
	if err != nil {
		for _, idx := range byHarness {
			for _, i := range idx {
				errs[i] = err
			}
		}
		return tokens, errs
	}
	cwd = filepath.Clean(cwd)
	for _, name := range names {
		idx := byHarness[name]
		if err := measureHarness(loc, name, cwd, spans, idx, tokens); err != nil {
			for _, i := range idx {
				errs[i] = err
				tokens[i] = Tokens{}
			}
		}
	}
	return tokens, errs
}

// measureHarness scans the session files of one harness for cwd once and adds each call to the first of the
// spans idx that takes it. The seen set is shared by every span of the harness.
func measureHarness(loc Locator, name, cwd string, spans []Span, idx []int, tokens []Tokens) error {
	h := harnesses[name]
	dir, err := h.sessionDir(loc, cwd)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("usage: no readable %s session directory %s: %w", name, dir, err)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return fmt.Errorf("usage: %w", err)
		}
		recs, err := scanFile(filepath.Join(dir, e.Name()), h.decode)
		if err != nil {
			return err
		}
		for _, rec := range recs {
			countCall(rec, info.ModTime(), spans, idx, seen, tokens)
		}
	}
	return nil
}

// countCall adds rec to the first span in idx that takes it. A call with a key counts once: the seen set
// remembers it, and a call that matched no span is not remembered, so a later span may still take it.
func countCall(rec record, mtime time.Time, spans []Span, idx []int, seen map[string]bool, tokens []Tokens) {
	if rec.key != "" && seen[rec.key] {
		return
	}
	for _, i := range idx {
		if !spans[i].takes(rec, mtime) {
			continue
		}
		if rec.key != "" {
			seen[rec.key] = true
		}
		tokens[i].add(rec.tokens)
		return
	}
}

// takes reports whether the span counts rec. A record without a timestamp is judged by the modification time
// of its file. A span with a model takes only calls by that model.
func (s Span) takes(rec record, mtime time.Time) bool {
	if s.Model != "" && !sameModel(rec.model, s.Model) {
		return false
	}
	win := window{from: s.From, to: s.To}
	if rec.at.IsZero() {
		return win.contains(mtime)
	}
	return win.contains(rec.at)
}

// sameModel reports whether a record's model is the model a run was started with. Names compare without the
// provider and without case. A Claude Code alias (haiku, sonnet, opus, fable) also matches the full model id
// the session file carries, such as claude-haiku-5-5; nothing else matches by prefix or substring, so
// glm-5.3 never matches glm-5.3-flash.
func sameModel(recorded, want string) bool {
	r, w := modelName(recorded), modelName(want)
	if r == w {
		return true
	}
	switch w {
	case "haiku", "sonnet", "opus", "fable":
		return strings.HasPrefix(r, "claude-"+w+"-") || r == "claude-"+w
	}
	return false
}

// modelName is a model's name without its provider: the part after the last slash, lower-cased.
func modelName(model string) string {
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:]
	}
	return strings.ToLower(model)
}

// window is the inclusive time range of a measurement.
type window struct {
	from, to time.Time
}

// contains reports whether t is inside the window, both ends included.
func (w window) contains(t time.Time) bool {
	return !t.Before(w.from) && !t.After(w.to)
}

// scanFile decodes the usage records of one session file, in file order. Malformed lines are skipped.
func scanFile(path string, decode decoder) ([]record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("usage: %w", err)
	}
	defer f.Close()
	var recs []record
	r := bufio.NewReader(f)
	for {
		line, readErr := r.ReadBytes('\n')
		if rec, ok := decode(line); ok {
			recs = append(recs, rec)
		}
		if errors.Is(readErr, io.EOF) {
			return recs, nil
		}
		if readErr != nil {
			return nil, fmt.Errorf("usage: read %s: %w", path, readErr)
		}
	}
}
