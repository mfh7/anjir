package gitx

import (
	"fmt"
	"strings"
)

// Stages at which landHook may run.
const (
	landAfterWait    = "after-wait"
	landBeforeCommit = "before-commit"
)

// landHook is a test seam, nil in production: tests use it to act at a named
// point of the land retry loops instead of racing a goroutine.
var landHook func(stage string)

func landCheck(stage string) {
	if landHook != nil {
		landHook(stage)
	}
}

// checkLandedCommit compares the new commit's tree with the pre-commit tree.
// A foreign change is undone by a soft reset when the commit sits on baseHead.
func checkLandedCommit(repo, baseHead, wantTree string) error {
	gotTree, err := run(repo, "rev-parse", "HEAD^{tree}")
	if err != nil {
		return err
	}
	if gotTree == wantTree {
		return nil
	}
	extra, err := run(repo, "diff", "--name-only", wantTree, "HEAD^{tree}")
	if err != nil {
		return err
	}
	paths := strings.Join(strings.Fields(extra), ", ")
	parent, err := run(repo, "rev-parse", "HEAD^")
	if err != nil {
		return err
	}
	if parent != baseHead {
		return fmt.Errorf("land: the commit held changes other than the verified ones (%s); its parent %s is not the base head %s, so it was left in place", paths, parent, baseHead)
	}
	if _, err := run(repo, "reset", "--soft", "HEAD^"); err != nil {
		return err
	}
	return fmt.Errorf("land: the commit held changes other than the verified ones (%s); the commit was undone and every change is still staged", paths)
}
