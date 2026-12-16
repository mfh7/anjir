package briefwrite

import "github.com/mfh7/anjir/v2/internal/briefwrite/internal/check"

// Mode is an alias of check.Mode; see check.Mode.
type Mode = check.Mode

// Request is an alias of check.Request; see check.Request.
type Request = check.Request

// Decision is an alias of check.Decision; see check.Decision.
type Decision = check.Decision

// Lookup is an alias of check.Lookup; see check.Lookup.
type Lookup = check.Lookup

// Inputs is an alias of check.Inputs; see check.Inputs.
type Inputs = check.Inputs

// ModeNew is check.ModeNew; see check.ModeNew.
const ModeNew = check.ModeNew

// ModeFix is check.ModeFix; see check.ModeFix.
const ModeFix = check.ModeFix

// MaxBytes is check.MaxBytes; see check.MaxBytes.
const MaxBytes = check.MaxBytes

// Parse reads the flags of a brief-writing call; see check.Parse.
func Parse(args []string) (Request, error) {
	return check.Parse(args)
}

// Read reads the input files of a brief-writing call; see check.Read.
func Read(req Request, lookup Lookup) (Inputs, error) {
	return check.Read(req, lookup)
}

// CheckOut refuses an output path the move must not replace; see check.CheckOut.
func CheckOut(req Request) error {
	return check.CheckOut(req)
}

// Draft reads the seat's draft; see check.Draft.
func Draft(path string, fixMode bool, inputSHA string) ([]byte, error) {
	return check.Draft(path, fixMode, inputSHA)
}

// FileSHA256 returns the sha256 of the input brief; see check.FileSHA256.
func FileSHA256(path string) (string, error) {
	return check.FileSHA256(path)
}
