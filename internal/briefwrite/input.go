package briefwrite

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
)

// MaxBytes is the most an input file may hold: the same cap brief check
// applies as briefcheck.MaxBytes
// (cmd/anjir2/internal/app/internal/briefcheck, re-exported as
// app.BriefMaxBytes). A brief becomes one command-line argument of anjir2 run,
// and one argument stops at 128 KiB.
const MaxBytes = 128 << 10

// Decision is one ledger decision, as Read needs it: its id, its answer text
// and whether the user has not answered it yet.
type Decision struct {
	ID     int64
	Answer string
	Open   bool
}

// Lookup returns the ledger's decisions. The caller adapts the ledger; this
// package never opens one.
type Lookup func() ([]Decision, error)

// Inputs is what Read returns: the text of From in Note, the text of Brief and
// FixList in fix mode, and the decision a decision-id --fix names.
type Inputs struct {
	Note     string
	Brief    string
	FixList  string
	Decision *Decision
}

// Read reads the input files of one call and refuses every input fault before
// a task or a pane exists. New mode reads From; fix mode reads Brief, then
// either the decision Fix names or the fix-list file. A Request from Parse
// always has a known mode and, for a decision id, a non-nil Lookup; Read still
// refuses an unknown Mode and a nil Lookup.
func Read(req Request, lookup Lookup) (Inputs, error) {
	switch req.Mode {
	case ModeNew, ModeFix:
	default:
		return Inputs{}, fmt.Errorf("brief write: unknown mode %q", req.Mode)
	}
	if req.Mode == ModeFix && isDecisionID(req.Fix) && lookup == nil {
		return Inputs{}, errors.New("brief write: no decision lookup")
	}

	var in Inputs
	if req.Mode == ModeNew {
		note, err := readInputFile(req.From)
		if err != nil {
			return Inputs{}, err
		}
		in.Note = note
		return in, nil
	}

	brief, err := readInputFile(req.Brief)
	if err != nil {
		return Inputs{}, err
	}
	in.Brief = brief

	if isDecisionID(req.Fix) {
		decision, err := lookupDecision(req.Fix, lookup)
		if err != nil {
			return Inputs{}, err
		}
		in.Decision = decision
		return in, nil
	}

	fixList, err := readFixListFile(req.Fix)
	if err != nil {
		return Inputs{}, err
	}
	in.FixList = fixList
	return in, nil
}

// isDecisionID reports whether value is D, a hyphen and one or more ASCII
// digits, and nothing else. Any other --fix value is a file path.
func isDecisionID(value string) bool {
	digits, ok := strings.CutPrefix(value, "D-")
	if !ok || digits == "" {
		return false
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// lookupDecision finds the decision id names. An id whose number does not fit
// in int64 cannot exist, so it is refused before Lookup runs.
func lookupDecision(id string, lookup Lookup) (*Decision, error) {
	n, err := strconv.ParseInt(id[2:], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("brief write: there is no decision %s", id)
	}
	decisions, err := lookup()
	if err != nil {
		return nil, fmt.Errorf("brief write: read the decisions: %v", err)
	}
	for _, decision := range decisions {
		if decision.ID != n {
			continue
		}
		if decision.Open {
			return nil, fmt.Errorf("brief write: decision %s is still open; the user has not answered it", id)
		}
		found := decision
		return &found, nil
	}
	return nil, fmt.Errorf("brief write: there is no decision %s", id)
}

// readInputFile reads one input file and refuses an empty one.
func readInputFile(path string) (string, error) {
	data, err := readInputBytes(path)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", fmt.Errorf("brief write: the input file %s is empty", path)
	}
	return string(data), nil
}

// readFixListFile reads the fix-list file; an empty list has its own refusal.
func readFixListFile(path string) (string, error) {
	data, err := readInputBytes(path)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", fmt.Errorf("brief write: the fix list %s is empty", path)
	}
	return string(data), nil
}

// readInputBytes opens path once without blocking, checks that same open file
// is regular, then reads one byte past the cap so a larger file is refused
// rather than cut.
func readInputBytes(path string) ([]byte, error) {
	f, err := openInputFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("brief write: the input file %s does not exist", path)
	}
	if err != nil {
		return nil, fmt.Errorf("brief write: read the input file %s: %v", path, err)
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("brief write: read the input file %s: %v", path, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("brief write: the input file %s is not a regular file", path)
	}

	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("brief write: read the input file %s: %v", path, err)
	}
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("brief write: the input file %s is over 128 KiB (131072 bytes)", path)
	}
	return data, nil
}
