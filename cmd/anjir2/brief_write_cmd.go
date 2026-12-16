package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/briefwrite"
)

// briefWriteNoDetach refuses --detach until the detached start lands; the
// next BRIEFSEAT ticket deletes it.
const briefWriteNoDetach = "brief write: --detach is not available in this build; a later ticket adds it"

// briefWriteApp builds the App cmdBriefWrite runs on. A test replaces it, so
// the command runs in process on a fake herdr.
var briefWriteApp = func(opts app.Opts) briefWriter { return app.New(opts) }

// briefWriter is the one operation a brief-writing call needs from the App.
type briefWriter interface {
	BriefWrite(ctx context.Context, repo string, req briefwrite.Request, stdout, stderr io.Writer) error
}

// cmdBriefWrite writes a brief on the brief-writer seat's lane. A call refused
// before its task row (the arguments, an input, the output, the lock or the
// lane) prints its text and exits 2; a call that stopped returns its reason,
// which execute prints, and exits 1.
func cmdBriefWrite(ctx context.Context, args []string) error {
	req, err := briefwrite.Parse(args)
	if err == nil && req.Detach {
		err = errors.New(briefWriteNoDetach)
	}
	if err != nil {
		return briefWriteRefused(err)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	err = briefWriteApp(app.Opts{BuiltinQuota: builtinQuota()}).BriefWrite(ctx, repo, req, os.Stdout, os.Stderr)
	var refused *app.BriefWriteRefusal
	if errors.As(err, &refused) {
		return briefWriteRefused(err)
	}
	return err
}

// briefWriteRefused prints a refusal on stderr and exits 2.
func briefWriteRefused(err error) error {
	fmt.Fprintf(os.Stderr, "anjir2: %v\n", err)
	return exitCodeError{2}
}
