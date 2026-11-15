package config_test

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestDefectsReportDefault: a project without [defects] reports a product
// defect as an issue.
func TestDefectsReportDefault(t *testing.T) {
	p := loadDefectsProject(t, "")
	if p.Defects.Report != config.DefectsIssue {
		t.Errorf("Defects.Report = %q, want %q", p.Defects.Report, config.DefectsIssue)
	}
}

// TestDefectsReportArchitect: the project value "architect" is kept.
func TestDefectsReportArchitect(t *testing.T) {
	p := loadDefectsProject(t, "\n[defects]\nreport = \"architect\"\n")
	if p.Defects.Report != config.DefectsArchitect {
		t.Errorf("Defects.Report = %q, want %q", p.Defects.Report, config.DefectsArchitect)
	}
}

// TestDefectsReportIssue: an explicit "issue" is kept, and a [defects] table
// without report counts as absent and gives "issue".
func TestDefectsReportIssue(t *testing.T) {
	p := loadDefectsProject(t, "\n[defects]\nreport = \"issue\"\n")
	if p.Defects.Report != config.DefectsIssue {
		t.Errorf("Defects.Report = %q, want %q", p.Defects.Report, config.DefectsIssue)
	}
	empty := loadDefectsProject(t, "\n[defects]\n")
	if empty.Defects.Report != config.DefectsIssue {
		t.Errorf("Defects.Report without the key = %q, want %q", empty.Defects.Report, config.DefectsIssue)
	}
}

// TestDefectsReportRejectsUnknown: a value other than the two is refused with
// an error that names the key and the value.
func TestDefectsReportRejectsUnknown(t *testing.T) {
	_, err := config.Load(writeProjectFile(t, "test_cmd = \"true\"\n\n[defects]\nreport = \"architec\"\n"))
	if err == nil {
		t.Fatal("Load accepted the value architec, want a refusal")
	}
	for _, want := range []string{"defects.report", "architec"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err.Error(), want)
		}
	}
}

// loadDefectsProject writes a temp project with the default test command and
// the extra body, then loads it.
func loadDefectsProject(t *testing.T, extra string) config.Project {
	t.Helper()
	p, err := config.Load(writeProjectFile(t, "test_cmd = \"true\"\n"+extra))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}
