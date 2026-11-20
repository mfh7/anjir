package app

import (
	"path/filepath"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/setup"
)

// UnsetKey is one seat setting that no key of its fallback chain sets, with
// the placeholder of the value to give it.
type UnsetKey = setup.UnsetKey

// InitReport is what anjir2 init tells the user after it has written the
// project config: the unset seat settings and whether git ignores the config.
type InitReport = setup.InitReport

// ReportInit reads the repository's ledger read-only (a missing or unreadable
// ledger means no ledger setting; it is never created) and the project config
// (a load failure or a missing file means no project help; it is never
// written). A seat's harness or model is reported unset only when the lane
// chain gives nothing for it before a run. It also checks whether git ignores
// .anjir2/project.toml. A git failure reports no warning.
func ReportInit(repo string) InitReport {
	return setup.ReportInit(repo, reportLedgerFile(repo))
}

// reportSeats is ReportInit without the git check, so it starts no process.
func reportSeats(repo string) InitReport {
	return setup.ReportSeats(repo, reportLedgerFile(repo))
}

// reportLedgerFile is the ledger file the report reads read-only, or "" when
// the repository is refused: the report then reads no ledger.
func reportLedgerFile(repo string) string {
	if err := guardRepo(repo); err != nil {
		return ""
	}
	return filepath.Join(repo, ledgerPath)
}
