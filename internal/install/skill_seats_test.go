package install

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestSkillNamesFollowTheSeats: the skill of each seat that has one is named
// anjir2-<seat>, the manager included, and the doc seats are in the list.
func TestSkillNamesFollowTheSeats(t *testing.T) {
	isolateHome(t)
	want := []string{"anjir2-manager", "anjir2-code-writer", "anjir2-code-reviewer", "anjir2-architect", "anjir2-doc-writer", "anjir2-doc-reviewer", "anjir2-brief-writer"}
	if got := SkillNames(); !slices.Equal(got, want) {
		t.Errorf("SkillNames() = %v, want %v", got, want)
	}
	if SkillName != skillName("manager") {
		t.Errorf("SkillName = %q, skillName(manager) = %q", SkillName, skillName("manager"))
	}
	if _, err := SkillFor("anjir2-project" + "-manager"); err == nil {
		t.Error("the old manager skill name is a skill; the manager was renamed without an alias")
	}
}

// TestDocSkillsAreBuiltFromSeatData: SkillFor fills the doc skills with the
// position, duties and profile of their seats and leaves no placeholder.
func TestDocSkillsAreBuiltFromSeatData(t *testing.T) {
	isolateHome(t)
	for seatName, skill := range map[string]string{"doc-writer": "anjir2-doc-writer", "doc-reviewer": "anjir2-doc-reviewer"} {
		seat, ok := config.Project{}.Seat(seatName)
		if !ok {
			t.Fatalf("%s seat is not built in", seatName)
		}
		text, err := SkillFor(skill)
		if err != nil {
			t.Fatalf("SkillFor(%q): %v", skill, err)
		}
		for _, want := range []string{
			"name: " + skill + "\n",
			Marker + "\n",
			"- Position: " + seat.Position,
			"- Duties: " + seat.Duties,
			"- Profile: " + seat.Profile,
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", skill, want)
			}
		}
		if strings.Contains(text, "{{") {
			t.Errorf("%s still holds a placeholder", skill)
		}
	}
}
