package flow

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// briefWriterSeat is the ledger role of a brief-writer run: a run of the
// brief-writer seat in a task of its own, or a correction of a brief.
const briefWriterSeat = "brief-writer"

// The names of the brief files a corrected brief writes into the task's
// scratch folder.
const (
	briefBeforeFile    = "brief-before.md"
	briefFindingsFile  = "brief-findings.md"
	briefCorrectedFile = "brief.md"
)

// isBriefRunRole reports whether role is one of the brief round's roles.
func isBriefRunRole(role string) bool {
	return role == briefSeat || role == briefWriterSeat
}

// correctedBriefLanes picks the lane that checks a corrected brief. Every lane
// on the corrector's model leaves before any pane opens, compared by exact
// model string. An empty BriefReviewer or one on the corrector's model takes
// the first remaining alternative; no lane left reports false.
func correctedBriefLanes(req Request) (Lane, []Lane, bool) {
	corrector := req.BriefCorrector.Model
	var alts []Lane
	for _, lane := range req.BriefAlts {
		if lane.Model != corrector {
			alts = append(alts, lane)
		}
	}
	primary := req.BriefReviewer
	if primary == (Lane{}) || primary.Model == corrector {
		if len(alts) == 0 {
			return Lane{}, nil, false
		}
		primary, alts = alts[0], alts[1:]
	}
	return primary, alts, true
}

// writeCorrectedBriefFiles writes the text before the correction, the findings
// and the corrected brief into the task's scratch folder. It returns their
// paths. A failed create or write is an error for the caller's outside stop.
func writeCorrectedBriefFiles(d Deps, t *taskState) (beforePath, findingsPath, correctedPath string, err error) {
	dir, err := d.scratchStore().Create(t.repo, t.id)
	if err != nil {
		return "", "", "", fmt.Errorf("create scratch dir: %w", err)
	}
	beforePath = filepath.Join(dir, briefBeforeFile)
	findingsPath = filepath.Join(dir, briefFindingsFile)
	correctedPath = filepath.Join(dir, briefCorrectedFile)
	files := []struct {
		path    string
		content string
	}{
		{beforePath, t.req.BriefOriginal},
		{findingsPath, t.req.BriefFindings},
		{correctedPath, t.req.Prompt},
	}
	for _, f := range files {
		if err := os.WriteFile(f.path, []byte(f.content), 0o600); err != nil {
			return "", "", "", fmt.Errorf("write %s: %w", f.path, err)
		}
	}
	return beforePath, findingsPath, correctedPath, nil
}

// addCorrectedBriefRule adds the corrected-brief paragraph to the brief
// prompt. The paragraph sits before the user rules, which stay the tail, and
// the rest of the prompt is unchanged.
func addCorrectedBriefRule(prompt, beforePath, findingsPath, correctedPath string) string {
	paragraph := fmt.Sprintf("this brief was corrected once after a blocking review. the text before the correction is at %s, the findings that led to the correction are at %s, and the corrected brief is at %s. block when the correction changes what the goal asks for, when it drops a required behaviour or a required test, or when a finding is still open.", beforePath, findingsPath, correctedPath)
	const userRules = "\n\nUser rules (they win over this prompt where they apply):\n"
	if i := strings.Index(prompt, userRules); i >= 0 {
		return prompt[:i] + "\n\n" + paragraph + prompt[i:]
	}
	return prompt + "\n\n" + paragraph
}
