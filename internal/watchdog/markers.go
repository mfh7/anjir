package watchdog

import (
	"fmt"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// RunMarkerPrefix starts the marker an escalate row carries with the ledger id
// of the run it belongs to. Two runs that reuse a pane and a reason therefore
// never dedupe against each other.
const RunMarkerPrefix = " [run:"

// DialogMarkerPrefix starts the marker a decide row carries with the
// fingerprint of the dialog it answered.
const DialogMarkerPrefix = " [fp:"

// DryRunMarker is appended to every row the executor writes in dry-run mode.
const DryRunMarker = " [dry-run]"

// RunMarker returns the marker an escalate row of this run carries: " [run:7]".
// RunID 0 (a row that belongs to no run) returns an empty marker, so such a row
// keeps the plain line.
func RunMarker(runID int64) string {
	if runID == 0 {
		return ""
	}
	return fmt.Sprintf("%s%d]", RunMarkerPrefix, runID)
}

// StripMarkers removes the bookkeeping markers from a stored watchdog line:
// " [run:<id>]", " [fp:<hex>]" and " [dry-run]". The one implementation lives
// in internal/ledger, next to the rows; this is the watchdog's name for it, so
// a caller that already imports the watchdog does not have to import two
// packages for one row.
func StripMarkers(line string) string { return ledger.StripMarkers(line) }
