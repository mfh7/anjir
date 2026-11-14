package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/internal/app"
)

func init() {
	commands["close"] = cmdClose
}

// cmdClose closes a task with a reason. Usage: anjir2 close T-n "<reason>"
func cmdClose(_ context.Context, args []string) error {
	if len(args) < 2 {
		return errors.New(`usage: anjir2 close T-n "<reason>"`)
	}
	taskID := args[0]
	// Join remaining args as the reason, in case it has spaces
	reason := strings.Join(args[1:], " ")
	if reason == "" {
		return errors.New("reason is empty")
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	if err := app.New(app.Opts{}).Close(repo, taskID, reason); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "anjir2: closed %s\n", taskID)
	return nil
}
