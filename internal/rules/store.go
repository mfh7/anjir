package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// claimKey is the ledger setting that serializes the writing commands.
	claimKey = "rules.write"
	// claimTTL bounds a claim, so a killed command cannot block forever.
	claimTTL = 30 * time.Second
	// claimRetry is how often a waiting writer tries the claim again.
	claimRetry = 25 * time.Millisecond
)

// claimWait is how long a writing command waits for another one. A test
// shortens it.
var claimWait = 3 * time.Second

// claimSeq makes the claim owner unique inside one process too.
var claimSeq atomic.Uint64

// Store is the user's rules file and its history in the user ledger.
type Store struct {
	File string
	DB   string
}

// NewStore returns the user layer paths: ~/.anjir2/rules.toml and
// ~/.anjir2/user.db.
func NewStore() (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find the home directory: %w", err)
	}
	dir := filepath.Join(home, ".anjir2")
	return &Store{File: filepath.Join(dir, "rules.toml"), DB: filepath.Join(dir, "user.db")}, nil
}

// claimOwner is unique per process and per call, so two goroutines do not
// mistake each other's claim for their own.
func claimOwner() string {
	return fmt.Sprintf("%d-%d-%d", os.Getpid(), time.Now().UnixNano(), claimSeq.Add(1))
}

// acquire holds the write claim on the user ledger. The caller releases it.
func (s *Store) acquire() (*ledger.Ledger, string, error) {
	dir := filepath.Dir(s.DB)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "", fmt.Errorf("create %s: %w", dir, err)
	}
	l, err := ledger.Open(s.DB)
	if err != nil {
		return nil, "", err
	}
	if err := os.Chmod(s.DB, 0o600); err != nil {
		l.Close()
		return nil, "", fmt.Errorf("set history file mode: %w", err)
	}
	secureHistoryFiles(s.DB)
	owner := claimOwner()
	deadline := time.Now().Add(claimWait)
	for {
		ok, err := l.Claim(claimKey, owner, claimTTL)
		if err != nil {
			l.Close()
			return nil, "", err
		}
		if ok {
			return l, owner, nil
		}
		if time.Now().After(deadline) {
			l.Close()
			return nil, "", errors.New("another anjir2 rule command is writing the rules; try again")
		}
		time.Sleep(claimRetry)
	}
}

// withWrite runs fn under the write claim, after reading the rules file. fn
// returns the action, the rule id, the state to record and the new file, or nil
// when the command changes no file. The history row is written first; the file
// follows only when the row is stored.
func (s *Store) withWrite(fn func(fileRules map[string]Rule) (action, id string, state State, newFile map[string]Rule, err error)) (int64, error) {
	l, owner, err := s.acquire()
	if err != nil {
		return 0, err
	}
	defer l.Close()
	defer l.ReleaseClaim(claimKey, owner)

	fileRules, err := LoadFile(s.File)
	if err != nil {
		return 0, err
	}
	action, id, state, newFile, err := fn(fileRules)
	if err != nil {
		return 0, err
	}
	answer, err := json.Marshal(state)
	if err != nil {
		return 0, fmt.Errorf("encode history state: %w", err)
	}
	row, err := insertHistoryFile(s.DB, "rule "+action+" "+id, string(answer))
	if err != nil {
		return 0, fmt.Errorf("record history: %w", err)
	}
	if newFile != nil {
		if err := WriteFile(s.File, newFile); err != nil {
			return row, fmt.Errorf("history recorded as U-%d, but %s was not updated: %w", row, s.File, err)
		}
	}
	return row, nil
}

// Add records a new rule.
func (s *Store) Add(rule Rule) (int64, error) {
	if err := ValidID(rule.ID); err != nil {
		return 0, err
	}
	if strings.TrimSpace(rule.Words) == "" {
		return 0, errors.New("words is empty")
	}
	return s.withWrite(func(fileRules map[string]Rule) (string, string, State, map[string]Rule, error) {
		if _, exists := fileRules[rule.ID]; exists {
			return "", "", State{}, nil, fmt.Errorf("rule %s already exists", rule.ID)
		}
		next := cloneRules(fileRules)
		next[rule.ID] = rule
		return "add", rule.ID, State{Rule: rule}, next, nil
	})
}

// Patch is the set of fields `rule change` may replace. A nil field stays as
// it is.
type Patch struct {
	Words       *string
	Text        *string
	Seats       *Seats
	Translation *string
	Source      *string
}

// Change replaces the fields a patch names.
func (s *Store) Change(id string, patch Patch) (int64, error) {
	return s.withWrite(func(fileRules map[string]Rule) (string, string, State, map[string]Rule, error) {
		rule, ok := fileRules[id]
		if !ok {
			return "", "", State{}, nil, fmt.Errorf("rule %s does not exist", id)
		}
		old := rule
		if patch.Words != nil {
			rule.Words = *patch.Words
		}
		if patch.Text != nil {
			rule.Text = *patch.Text
		}
		if patch.Seats != nil {
			rule.Seats = *patch.Seats
		}
		if patch.Translation != nil {
			rule.Translation = *patch.Translation
		}
		if patch.Source != nil {
			rule.Source = *patch.Source
		}
		if strings.TrimSpace(rule.Words) == "" {
			return "", "", State{}, nil, errors.New("words is empty")
		}
		if equalRule(old, rule) {
			return "", "", State{}, nil, fmt.Errorf("rule %s change changes nothing", id)
		}
		next := cloneRules(fileRules)
		next[id] = rule
		return "change", id, State{Rule: rule}, next, nil
	})
}

// SetLocked locks or unlocks a rule.
func (s *Store) SetLocked(id string, locked bool) (int64, error) {
	action := "lock"
	if !locked {
		action = "unlock"
	}
	return s.withWrite(func(fileRules map[string]Rule) (string, string, State, map[string]Rule, error) {
		rule, ok := fileRules[id]
		if !ok {
			return "", "", State{}, nil, fmt.Errorf("rule %s does not exist", id)
		}
		if rule.Locked == locked {
			if locked {
				return "", "", State{}, nil, fmt.Errorf("rule %s is already locked", id)
			}
			return "", "", State{}, nil, fmt.Errorf("rule %s is not locked", id)
		}
		rule.Locked = locked
		next := cloneRules(fileRules)
		next[id] = rule
		return action, id, State{Rule: rule}, next, nil
	})
}

// Retire removes a rule from the file; its history stays.
func (s *Store) Retire(id string) (int64, error) {
	return s.withWrite(func(fileRules map[string]Rule) (string, string, State, map[string]Rule, error) {
		rule, ok := fileRules[id]
		if !ok {
			return "", "", State{}, nil, fmt.Errorf("rule %s does not exist", id)
		}
		next := cloneRules(fileRules)
		delete(next, id)
		state := State{Rule: rule, Retired: true}
		return "retire", id, state, next, nil
	})
}

// RecordResult is one history row `rule record` wrote.
type RecordResult struct {
	Row int64
	ID  string
}

// Record writes one history row for every difference between the file and the
// history. It never changes the file. It returns the rows written, including
// the ones written before an error.
func (s *Store) Record() ([]RecordResult, error) {
	l, owner, err := s.acquire()
	if err != nil {
		return nil, err
	}
	defer l.Close()
	defer l.ReleaseClaim(claimKey, owner)

	fileRules, err := LoadFile(s.File)
	if err != nil {
		return nil, err
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		return nil, err
	}
	diffs := Differences(fileRules, entries)
	latest := Latest(entries)
	db, err := openHistory(s.DB)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var results []RecordResult
	for _, d := range diffs {
		var state State
		if rule, ok := fileRules[d.ID]; ok {
			state = State{Rule: rule}
		} else {
			state = latest[d.ID].State
			state.Retired = true
		}
		answer, err := json.Marshal(state)
		if err != nil {
			return results, fmt.Errorf("encode history state: %w", err)
		}
		row, err := insertHistory(db, "rule record "+d.ID, string(answer))
		if err != nil {
			return results, fmt.Errorf("record history: %w", err)
		}
		results = append(results, RecordResult{Row: row, ID: d.ID})
	}
	secureHistoryFiles(s.DB)
	return results, nil
}

// Listed is one rule of the file with its latest history row (Row 0 means no
// history row).
type Listed struct {
	Rule Rule
	Row  int64
}

// List returns every rule of the file with its latest history row, and the
// differences between the file and the history. It writes nothing.
func (s *Store) List() ([]Listed, []Difference, error) {
	fileRules, err := LoadFile(s.File)
	if err != nil {
		return nil, nil, err
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		return nil, nil, err
	}
	latest := Latest(entries)
	list := make([]Listed, 0, len(fileRules))
	for _, id := range sortedKeys(fileRules) {
		item := Listed{Rule: fileRules[id]}
		if e, ok := latest[id]; ok {
			item.Row = e.Row
		}
		list = append(list, item)
	}
	return list, Differences(fileRules, entries), nil
}

// cloneRules copies the map, so a refused command leaves the file as it was.
func cloneRules(in map[string]Rule) map[string]Rule {
	out := make(map[string]Rule, len(in))
	for id, rule := range in {
		out[id] = rule
	}
	return out
}
