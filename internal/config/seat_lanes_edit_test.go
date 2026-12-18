package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// seatLanesRepo is a repository root whose project.toml holds text.
func seatLanesRepo(t *testing.T, text string) (string, string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, config.StateDir), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repo, config.StateDir, "project.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return repo, path
}

// TestSetSeatLanes: the lanes line goes right under the seat's own header, or
// in a new table at the end of the file; every other byte stays, CRLF stays
// CRLF, and Load reads the lanes as the seat's order.
func TestSetSeatLanes(t *testing.T) {
	two := []config.Lane{{Harness: "pi", Model: `a"b`}, {Harness: "claude", Model: "sonnet"}}
	line := `lanes = [{ harness = "pi", model = "a\"b" }, { harness = "claude", model = "sonnet" }]`
	for _, tc := range []struct {
		name, seat, text, want string
	}{
		{"under the header", "doc-writer",
			"test_cmd = \"true\"\n\n# docs\n[seats.doc-writer] # mine\ntier = \"reviewed\"\n",
			"test_cmd = \"true\"\n\n# docs\n[seats.doc-writer] # mine\n" + line + "\ntier = \"reviewed\"\n"},
		{"quoted header", "doc-writer",
			"test_cmd = \"true\"\n[ seats . \"doc-writer\" ]\ntier = \"reviewed\"",
			"test_cmd = \"true\"\n[ seats . \"doc-writer\" ]\n" + line + "\ntier = \"reviewed\""},
		{"literal-quoted header", "doc-writer",
			"test_cmd = \"true\"\n[seats.'doc-writer'] # mine\ntier = \"reviewed\"\n",
			"test_cmd = \"true\"\n[seats.'doc-writer'] # mine\n" + line + "\ntier = \"reviewed\"\n"},
		{"new table", "spec-writer",
			"test_cmd = \"true\"\n[seats.doc-writer]\ntier = \"reviewed\"",
			"test_cmd = \"true\"\n[seats.doc-writer]\ntier = \"reviewed\"\n\n[seats.spec-writer]\n" + line + "\n"},
		{"crlf", "spec-writer",
			"test_cmd = \"true\"\r\n",
			"test_cmd = \"true\"\r\n\r\n[seats.spec-writer]\r\n" + line + "\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, path := seatLanesRepo(t, tc.text)
			if err := config.SetSeatLanes(repo, tc.seat, two); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(path)
			if string(got) != tc.want {
				t.Errorf("file = %q; want %q", got, tc.want)
			}
			p, err := config.Load(repo)
			if err != nil {
				t.Fatal(err)
			}
			s, _ := p.Seat(tc.seat)
			if len(s.Order) != 2 || s.Order[0].Model != `a"b` || s.Order[1].Harness != "claude" {
				t.Errorf("order = %v", s.Order)
			}
		})
	}
}

// TestSetSeatLanesRefuses: no lanes, an entry without a model, a seat that
// already has lanes, and a seat written so that a new header would change
// more than its lanes write nothing.
func TestSetSeatLanesRefuses(t *testing.T) {
	one := []config.Lane{{Harness: "pi", Model: "m"}}
	for _, tc := range []struct {
		name, text, want string
		lanes            []config.Lane
	}{
		{"no lanes", "test_cmd = \"true\"\n", "no lanes to write", nil},
		{"no model", "test_cmd = \"true\"\n", "needs a harness and a model", []config.Lane{{Harness: "pi"}}},
		{"has lanes", "[seats.spec-writer]\nlanes = [{ harness = \"x\", model = \"y\" }]\n", "already has lanes", one},
		{"inline table", "seats = { spec-writer = { tier = \"spec\" } }\n", "edit the file by hand", one},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, path := seatLanesRepo(t, tc.text)
			err := config.SetSeatLanes(repo, "spec-writer", tc.lanes)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("SetSeatLanes = %v; want %q", err, tc.want)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.text {
				t.Errorf("file changed: %q", got)
			}
		})
	}
}

// TestHasSeatLanesKey: lanes = [] is a set key, an absent key or table is not.
func TestHasSeatLanesKey(t *testing.T) {
	repo, _ := seatLanesRepo(t, "test_cmd = \"true\"\n[seats.manager]\nlanes = []\n[seats.doc-writer]\ntier = \"reviewed\"\n[seats.spec-writer]\nlanes = [{ harness = \"pi\", model = \"m\" }]\n")
	p, err := config.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	for seat, want := range map[string]bool{"manager": true, "spec-writer": true, "doc-writer": false, "architect": false} {
		if got := p.HasSeatLanesKey(seat); got != want {
			t.Errorf("HasSeatLanesKey(%q) = %v; want %v", seat, got, want)
		}
	}
}
