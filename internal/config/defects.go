package config

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// Defects is the [defects] table: where the manager reports a defect of anjir2
// itself, to the architect or as an issue on the product repository.
type Defects struct {
	Report string `toml:"report"`
}

// The two values of defects.report.
const (
	DefectsArchitect = "architect"
	DefectsIssue     = "issue"
)

// applyDefects sets defects.report: "issue" when the key is absent, and one of
// the two values otherwise.
func applyDefects(p *Project, md toml.MetaData, configPath string) error {
	if !md.IsDefined("defects", "report") {
		p.Defects.Report = DefectsIssue
		return nil
	}
	switch p.Defects.Report {
	case DefectsArchitect, DefectsIssue:
		return nil
	}
	return fmt.Errorf("defects.report in %s must be %q or %q, got %q", configPath, DefectsArchitect, DefectsIssue, p.Defects.Report)
}
