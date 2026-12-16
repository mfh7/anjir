package briefwrite

import (
	"errors"
	"fmt"
	"strings"
)

// Mode is the mode of one brief-writing call: a new brief, or a fix round on
// an existing one.
type Mode string

const (
	// ModeNew writes a new brief from a design note or facts file (--from).
	ModeNew Mode = "new"
	// ModeFix fixes an existing brief from a decision id or a fix-list file
	// (--fix and --brief).
	ModeFix Mode = "fix"
)

// Request is the arguments of one brief-writing call, as Parse reads them. It
// holds paths only: Parse opens no file and touches no output path.
type Request struct {
	Mode Mode
	// From is the design note or facts file of new mode.
	From string
	// Brief is the input brief of fix mode.
	Brief string
	// Fix is the decision id or the fix-list file path of fix mode.
	Fix string
	// Out is the path the brief is written to.
	Out string
	// Detach is set by --detach.
	Detach bool
}

// valueFlags are the flags that take a value, in the space form and the
// equals form.
var valueFlags = map[string]bool{
	"from":  true,
	"brief": true,
	"fix":   true,
	"out":   true,
}

// Parse reads the flags of anjir2 brief write:
//
//	--from <file> --out <file> [--detach]
//	--fix <D-n|file> --brief <file> --out <file> [--detach]
//
// --from sets new mode and --fix sets fix mode; --brief alone sets no mode.
// A value flag takes the next token only when that token does not start with
// "--", so a flag name is never read as a path. Every refusal starts with
// "brief write: ". Token errors win in argument order, then the mix of the two
// modes, then a missing mode, then a missing --brief, then a missing --out.
func Parse(args []string) (Request, error) {
	var req Request
	seen := map[string]bool{}
	values := map[string]string{}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			return Request{}, fmt.Errorf("brief write: unexpected argument %q", arg)
		}
		name, value, hasValue := strings.Cut(arg[2:], "=")
		if name == "detach" && !hasValue {
			if seen["detach"] {
				return Request{}, errors.New("brief write: --detach is given twice")
			}
			seen["detach"] = true
			req.Detach = true
			continue
		}
		if !valueFlags[name] {
			return Request{}, fmt.Errorf("brief write: unknown flag %q", arg)
		}
		flag := "--" + name
		if !hasValue {
			if i+1 == len(args) || strings.HasPrefix(args[i+1], "--") {
				return Request{}, fmt.Errorf("brief write: %s takes a value", flag)
			}
			i++
			value = args[i]
		}
		if value == "" {
			return Request{}, fmt.Errorf("brief write: %s takes a value", flag)
		}
		if seen[flag] {
			return Request{}, fmt.Errorf("brief write: %s is given twice", flag)
		}
		seen[flag] = true
		values[name] = value
	}

	from, hasFrom := values["from"]
	fix, hasFix := values["fix"]
	brief, hasBrief := values["brief"]
	out, hasOut := values["out"]

	if hasFrom && (hasBrief || hasFix) {
		return Request{}, errors.New("brief write: --from and --brief/--fix do not mix")
	}
	if !hasFrom && !hasFix {
		return Request{}, errors.New("brief write: no mode: give --from for a new brief or --fix for a fix round")
	}
	if hasFix && !hasBrief {
		return Request{}, errors.New("brief write: --brief is required in fix mode")
	}
	if !hasOut {
		if hasFrom {
			return Request{}, errors.New("brief write: --out is required in new mode")
		}
		return Request{}, errors.New("brief write: --out is required in fix mode")
	}

	req.Out = out
	if hasFrom {
		req.Mode = ModeNew
		req.From = from
		return req, nil
	}
	req.Mode = ModeFix
	req.Fix = fix
	req.Brief = brief
	return req, nil
}
