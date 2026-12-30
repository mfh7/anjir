package board

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// testRoles are the seats of the built-in roles, as the tests pin them.
var testRoles = Roles{Writer: "code-writer", Reviewer: "code-reviewer", Manager: "manager", Architect: "architect"}

// TestBuildTeamUsesTheGivenRoles: the team rows name the seats of the roles the
// caller gives, read their settings under those names and carry the role.
func TestBuildTeamUsesTheGivenRoles(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	roles := Roles{Writer: "alt-writer", Reviewer: "alt-reviewer", Manager: "alt-manager", Architect: "alt-architect"}
	settings := map[string]string{
		"manager.pane":              "pm",
		"seat.alt-manager.model":    "opus",
		"seat.alt-reviewer.model":   "sonnet",
		"seat.alt-reviewer.harness": "claude",
	}
	team := buildTeam(settings, nil, nil, nil, roles, testNow)
	var seats, kinds []string
	for _, m := range team {
		seats = append(seats, m.Seat)
		kinds = append(kinds, m.Role)
	}
	if strings.Join(seats, ",") != "alt-manager,alt-writer,alt-reviewer" || strings.Join(kinds, ",") != "manager,writer,reviewer" {
		t.Fatalf("seats = %v, roles = %v", seats, kinds)
	}
	if team[0].Model != "opus" || team[2].Agent != "claude" || team[2].Model != "sonnet" {
		t.Errorf("team = %+v", team)
	}
}
