// Package push pushes the base branch of a repository to its remote on the
// authority of a decision approval, or with none (D-40).
package push

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// minShaDigits is the shortest sha an approval may name.
const minShaDigits = 7

// shaWord finds the words of an answer that could be a commit sha.
var shaWord = regexp.MustCompile(`(?i)\b[0-9a-f]{7,40}\b`)

// Result is what a successful Run did.
type Result struct {
	SHA      string // the full sha of the pushed head
	Remote   string
	Branch   string
	Approval int64 // 0 for a push that needed none
}

// Deps are the edges of the push path that belong to the caller: the ledger,
// the status of a gate row and the place the gate line goes.
type Deps struct {
	// OpenLedger opens the repository's ledger, creating it when missing.
	OpenLedger func(repo string) (*ledger.Ledger, error)
	// GateStatus is the stored status of a gate row, with a running row whose
	// process is gone read as lost.
	GateStatus func(ledger.Gate) string
	// Stderr receives the gate line.
	Stderr io.Writer
}

// Run pushes the base branch to the project's remote on the authority of the
// decision approval, once. The decision must be answered by the user and name
// the exact head of the base branch; the repository must be the main worktree,
// on the base branch, clean. The push is a plain fast-forward `git push`. The
// approval is claimed in the ledger before the push runs and finished after;
// only a push the remote took keeps it used, and a failed one frees it.
// approval 0 means no approval: only checkApproval and the claim of the
// approval are skipped.
func Run(repo string, approval int64, d Deps) (Result, error) {
	if err := RequireMainWorktree(repo); err != nil {
		return Result{}, err
	}
	p, err := config.Load(repo)
	if err != nil {
		return Result{}, err
	}
	if p.Land.Mode == config.LandApply {
		return Result{}, errors.New("push: land mode apply: the repo's own tool pushes")
	}
	base := p.BaseBranch
	current, err := gitx.CurrentBranch(repo)
	if err != nil {
		return Result{}, fmt.Errorf("push: %w", err)
	}
	if base == "" {
		base = current
	}
	if err := Preconditions(repo, base, current); err != nil {
		return Result{}, err
	}
	head, err := gitx.Head(repo, base)
	if err != nil {
		return Result{}, fmt.Errorf("push: %w", err)
	}

	l, err := d.OpenLedger(repo)
	if err != nil {
		return Result{}, err
	}
	defer l.Close()
	status, display := "none", ""
	if latest, found, err := l.LatestGate(head); err != nil {
		return Result{}, err
	} else if found {
		status = d.GateStatus(latest)
		switch status {
		case ledger.GatePass:
			display = "pass"
		case ledger.GateFail:
			display = "FAIL"
		default:
			display = status
		}
	}
	if display == "" {
		fmt.Fprintf(d.Stderr, "gate: none for %s\n", head[:7])
	} else {
		fmt.Fprintf(d.Stderr, "gate: %s %s\n", display, head[:7])
	}
	if p.Gate.Required && status != ledger.GatePass {
		return Result{}, fmt.Errorf("push: gate of %s is %s; [gate] required is true", head[:7], status)
	}
	var id int64
	if approval == 0 {
		id, err = l.RecordPush(head, p.Remote, base)
		if err != nil {
			return Result{}, err
		}
	} else {
		if err := checkApproval(l, approval, head); err != nil {
			return Result{}, err
		}
		// Claim the approval before the push runs, so two pushes with one
		// approval cannot both reach the remote.
		id, err = l.ClaimPush(approval, head, p.Remote, base)
		if errors.Is(err, ledger.ErrApprovalUsed) {
			return Result{}, fmt.Errorf("push: approval D-%d is already used or its push is running", approval)
		}
		if err != nil {
			return Result{}, err
		}
	}
	who := "approval D-" + strconv.FormatInt(approval, 10)

	pushErr := gitx.Push(repo, p.Remote, base)
	reason := ""
	if pushErr != nil {
		reason = pushErr.Error()
	}
	if err := l.FinishPush(id, pushErr == nil, reason); err != nil {
		if pushErr == nil {
			if approval == 0 {
				return Result{}, fmt.Errorf("push: pushed %s to %s/%s, but not recorded in the ledger: %w", head[:7], p.Remote, base, err)
			}
			return Result{}, fmt.Errorf("push: pushed %s to %s/%s, but not recorded in the ledger (%s stays pending): %w", head[:7], p.Remote, base, who, err)
		}
		return Result{}, errors.Join(pushErr, err)
	}
	if pushErr != nil {
		if approval == 0 {
			return Result{}, fmt.Errorf("push of %s to %s/%s failed: %w", head[:7], p.Remote, base, pushErr)
		}
		return Result{}, fmt.Errorf("push of %s to %s/%s failed (%s is not used): %w", head[:7], p.Remote, base, who, pushErr)
	}
	return Result{SHA: head, Remote: p.Remote, Branch: base, Approval: approval}, nil
}

// List returns the repository's recorded pushes, oldest first. It reads the
// ledger read-only: a repository with no ledger file is an error and nothing is
// created. It does not touch git or the network. ledgerFile is the path of the
// ledger inside the repository.
func List(ledgerFile string) ([]ledger.Push, error) {
	if _, err := os.Stat(ledgerFile); errors.Is(err, fs.ErrNotExist) {
		return []ledger.Push{}, nil
	}
	l, err := ledger.OpenReadOnly(ledgerFile)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	return l.Pushes()
}

// RequireMainWorktree refuses a repository that is a linked worktree.
func RequireMainWorktree(repo string) error {
	main, err := gitx.MainWorktree(repo)
	if err != nil {
		return fmt.Errorf("push: %w", err)
	}
	here, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return fmt.Errorf("push: %w", err)
	}
	if main != here {
		return fmt.Errorf("push: %s is not the main worktree (that is %s)", repo, main)
	}
	return nil
}

// Preconditions refuses a repository that is not on the base branch or not
// clean.
func Preconditions(repo, base, current string) error {
	if current != base {
		return fmt.Errorf("push: the main worktree is on %q, not on the base branch %q", current, base)
	}
	clean, err := gitx.Clean(repo)
	if err != nil {
		return fmt.Errorf("push: %w", err)
	}
	if !clean {
		return errors.New("push: the repository has uncommitted changes")
	}
	return nil
}

// checkApproval checks the decision approval against the current head: it
// exists, is answered by the user, is not used, and names the head.
func checkApproval(l *ledger.Ledger, approval int64, head string) error {
	decisions, err := l.Decisions()
	if err != nil {
		return err
	}
	var d *ledger.Decision
	for i := range decisions {
		if decisions[i].ID == approval {
			d = &decisions[i]
		}
	}
	switch {
	case d == nil:
		return fmt.Errorf("push: decision D-%d does not exist", approval)
	case d.Open:
		return fmt.Errorf("push: decision D-%d is not answered yet", approval)
	case d.DecidedBy != "user":
		return fmt.Errorf("push: decision D-%d was answered by %s; a push needs the user's own answer", approval, d.DecidedBy)
	}
	used, err := l.PushUsed(approval)
	if err != nil {
		return err
	}
	if used {
		return fmt.Errorf("push: approval D-%d is already used", approval)
	}
	return checkNamesHead(approval, d.Answer, head)
}

// checkNamesHead reports an error unless the answer contains the full head sha
// or a prefix of it of at least minShaDigits digits.
func checkNamesHead(approval int64, answer, head string) error {
	words := shaWord.FindAllString(answer, -1)
	for _, w := range words {
		if len(w) >= minShaDigits && strings.HasPrefix(head, strings.ToLower(w)) {
			return nil
		}
	}
	if len(words) == 0 {
		return fmt.Errorf("push: approval D-%d names no commit (a sha of at least %d digits); the head is %s", approval, minShaDigits, head)
	}
	return fmt.Errorf("push: approval D-%d names %s, but the head is %s", approval, strings.Join(words, ", "), head)
}
