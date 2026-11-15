package assets

import (
	"strings"
	"testing"
)

// TestBriefQuestionsNameNoRepoPath: the questions embedded for every
// repository name no path, command or test of this repository.
func TestBriefQuestionsNameNoRepoPath(t *testing.T) {
	text := BriefQuestions()
	for _, forbidden := range []string{"cmd/anjir2", "anjir2 ", "TestUsageListsEveryCommand"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("brief questions name %q, which belongs to this repository", forbidden)
		}
	}
}
