package testrules_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/testrules"
)

func writeRules(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), testrules.FileName)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestLoad reads the rules in file order, trimmed; a missing file is no rules;
// every refusal names the file and the rule.
func TestLoad(t *testing.T) {
	if rules, err := testrules.Load(filepath.Join(t.TempDir(), "none.toml")); rules != nil || err != nil {
		t.Errorf("Load(missing) = %v, %v; want nil, nil", rules, err)
	}
	path := writeRules(t, "[[rule]]\nmarker = \" ui5.yaml \"\ntest_cmd = \" pnpm unit-test \"\n\n[[rule]]\nmarker = \"src/abap\"\ntest_cmd = \"deploy <OBJ>\"\n")
	rules, err := testrules.Load(path)
	want := []testrules.Rule{{Marker: "ui5.yaml", TestCmd: "pnpm unit-test"}, {Marker: "src/abap", TestCmd: "deploy <OBJ>"}}
	if err != nil || !reflect.DeepEqual(rules, want) {
		t.Errorf("Load = %v, %v; want %v", rules, err, want)
	}
	for _, tc := range []struct{ name, body, want string }{
		{"unknown key", "[[rule]]\nmarker = \"a\"\ntest_cmd = \"b\"\n[[rule]]\nmarker = \"a\"\ntest_cmd = \"b\"\ncmd = \"c\"\n", `: rule 2: unknown key "cmd"; a rule has only marker and test_cmd; fix it or remove the rule`},
		{"upper-case key", "[[rule]]\nMARKER = \"go.mod\"\ntest_cmd = \"echo example\"\n", `: rule 1: unknown key "MARKER"; a rule has only marker and test_cmd; fix it or remove the rule`},
		{"mixed-case key", "[[rule]]\nmarker = \"a\"\nTest_Cmd = \"b\"\n", `: rule 1: unknown key "Test_Cmd"; a rule has only marker and test_cmd; fix it or remove the rule`},
		{"sub-table", "[[rule]]\nmarker = \"a\"\ntest_cmd = \"b\"\n[rule.sub]\nx = 1\n", `: rule 1: unknown key "sub"; a rule has only marker and test_cmd; fix it or remove the rule`},
		{"upper-case table", "[[Rule]]\nmarker = \"a\"\ntest_cmd = \"b\"\n", `: unknown key "Rule"; the file holds only [[rule]] tables; fix it or remove it`},
		{"top-level key", "top = 1\n[[rule]]\nmarker = \"a\"\ntest_cmd = \"b\"\n", `: unknown key "top"; the file holds only [[rule]] tables; fix it or remove it`},
		{"single table", "[rule]\nmarker = \"a\"\ntest_cmd = \"b\"\n", " does not parse: "},
		{"blank marker", "[[rule]]\nmarker = \" \"\ntest_cmd = \"b\"\n", ": rule 1: marker is blank; fix it or remove the rule"},
		{"blank test_cmd", "[[rule]]\nmarker = \"a\"\ntest_cmd = \"b\"\n[[rule]]\nmarker = \"a\"\n", ": rule 2: test_cmd is blank; fix it or remove the rule"},
		{"absolute", "[[rule]]\nmarker = \"/etc/x\"\ntest_cmd = \"b\"\n", `: rule 1: marker "/etc/x" is absolute; name a path relative to the repository root; fix it or remove the rule`},
		{"absolute backslash", "[[rule]]\nmarker = '\\etc\\x'\ntest_cmd = \"b\"\n", `: rule 1: marker "\\etc\\x" is absolute; name a path relative to the repository root; fix it or remove the rule`},
		{"glob", "[[rule]]\nmarker = \"*.yaml\"\ntest_cmd = \"b\"\n", `: rule 1: marker "*.yaml" holds a glob character; name one path; fix it or remove the rule`},
		{"leaves", "[[rule]]\nmarker = \"a/../../x\"\ntest_cmd = \"b\"\n", `: rule 1: marker "a/../../x" leaves the repository; fix it or remove the rule`},
		{"wrong type", "[[rule]]\nmarker = 3\ntest_cmd = \"b\"\n", " does not parse: "},
		{"not toml", "this is = not [toml\n", " does not parse: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeRules(t, tc.body)
			rules, err := testrules.Load(path)
			if rules != nil || err == nil {
				t.Fatalf("Load = %v, %v; want an error", rules, err)
			}
			got := err.Error()
			if tc.want == " does not parse: " {
				// The parser's own message sits between these two parts.
				if !strings.HasPrefix(got, path+tc.want) || !strings.HasSuffix(got, "; fix it or remove it") {
					t.Errorf("error = %q, want %q ... %q", got, path+tc.want, "; fix it or remove it")
				}
				return
			}
			if got != path+tc.want {
				t.Errorf("error = %q, want %q", got, path+tc.want)
			}
		})
	}
}

// TestMatch: the first rule whose marker exists, a file or a directory, wins.
func TestMatch(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "ui5.yaml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "src", "abap"), 0o755); err != nil {
		t.Fatal(err)
	}
	rules := []testrules.Rule{{Marker: "none", TestCmd: "a"}, {Marker: "src/abap", TestCmd: "b"}, {Marker: "ui5.yaml", TestCmd: "c"}}
	if got := testrules.Match(rules, repo); got != "b" {
		t.Errorf("Match = %q, want b (the first existing marker, a directory)", got)
	}
	if got := testrules.Match(rules[2:], repo); got != "c" {
		t.Errorf("Match = %q, want c (a file)", got)
	}
	if got := testrules.Match(rules[:1], repo); got != "" {
		t.Errorf("Match = %q, want none", got)
	}
}

// TestWriteExample writes the example once, creating the directory; it loads
// as no rules, and with the "# " removed from its rule lines as two rules.
func TestWriteExample(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".anjir2", testrules.FileName)
	if wrote, err := testrules.WriteExample(path); !wrote || err != nil {
		t.Fatalf("WriteExample = %v, %v; want true, nil", wrote, err)
	}
	if got, _ := os.ReadFile(path); string(got) != testrules.Example {
		t.Errorf("file = %q, want the example", got)
	}
	if rules, err := testrules.Load(path); len(rules) != 0 || err != nil {
		t.Errorf("Load(example) = %v, %v; want no rules", rules, err)
	}
	if err := os.WriteFile(path, []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if wrote, err := testrules.WriteExample(path); wrote || err != nil {
		t.Errorf("WriteExample(existing) = %v, %v; want false, nil", wrote, err)
	}
	if got, _ := os.ReadFile(path); string(got) != "# mine\n" {
		t.Errorf("existing file = %q, want it kept", got)
	}
	var on []string
	for _, line := range strings.Split(testrules.Example, "\n") {
		if r := strings.TrimPrefix(line, "# "); strings.HasPrefix(r, "[[rule]]") || strings.HasPrefix(r, "marker =") || strings.HasPrefix(r, "test_cmd =") {
			line = r
		}
		on = append(on, line)
	}
	rules, err := testrules.Load(writeRules(t, strings.Join(on, "\n")))
	want := []testrules.Rule{{Marker: "build.sbt", TestCmd: "sbt test"}, {Marker: "tests/run.sh", TestCmd: "sh tests/run.sh <SUITE>"}}
	if err != nil || !reflect.DeepEqual(rules, want) {
		t.Errorf("Load(example with rules on) = %v, %v; want %v", rules, err, want)
	}
}
