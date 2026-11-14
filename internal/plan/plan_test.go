package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// threeTickets is a valid plan: a blocks b, b blocks c.
const threeTickets = `
[[ticket]]
id = "a"
title = "first"
prompt = "do a"
blocks = ["b"]

[[ticket]]
id = "b"
title = "second"
prompt = "do b"
blocks = ["c"]

[[ticket]]
id = "c"
title = "third"
prompt = "do c"
`

// oneTicket is the smallest valid plan.
const oneTicket = `
[[ticket]]
id = "a"
title = "only"
prompt = "do a"
`

func mustParse(t *testing.T, src string) Plan {
	t.Helper()
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return p
}

func parseErr(t *testing.T, src string) string {
	t.Helper()
	_, err := Parse([]byte(src))
	if err == nil {
		t.Fatalf("Parse: want an error, got none")
	}
	return err.Error()
}

func ids(ts []Ticket) string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return strings.Join(out, ",")
}

func TestParseValid(t *testing.T) {
	p := mustParse(t, threeTickets)
	if len(p.Tickets) != 3 {
		t.Fatalf("tickets: got %d, want 3", len(p.Tickets))
	}
	a := p.Tickets[0]
	if a.ID != "a" || a.Title != "first" || a.Prompt != "do a" {
		t.Errorf("ticket a: got %+v", a)
	}
	if a.Tier != TierOneShot {
		t.Errorf("tier default: got %q, want %q", a.Tier, TierOneShot)
	}
	if len(a.Blocks) != 1 || a.Blocks[0] != "b" {
		t.Errorf("blocks: got %v, want [b]", a.Blocks)
	}
	if got := ids(p.Order()); got != "a,b,c" {
		t.Errorf("Order: got %q, want %q", got, "a,b,c")
	}
}

func TestParseValidReviewed(t *testing.T) {
	src := `
[[ticket]]
id = "a"
title = "only"
prompt = "do a"
tier = "reviewed"
scope = ["internal/x/", "README.md"]
test_cmd = "go test ./..."
`
	p := mustParse(t, src)
	got := p.Tickets[0]
	if got.Tier != TierReviewed {
		t.Errorf("tier: got %q, want %q", got.Tier, TierReviewed)
	}
	if len(got.Scope) != 2 || got.Scope[0] != "internal/x/" || got.Scope[1] != "README.md" {
		t.Errorf("scope: got %v", got.Scope)
	}
	if got.TestCmd != "go test ./..." {
		t.Errorf("test_cmd: got %q", got.TestCmd)
	}
}

func TestOrderDeterministic(t *testing.T) {
	// File order c, b, a; the edges force a, b, c.
	src := `
[[ticket]]
id = "c"
title = "third"
prompt = "do c"

[[ticket]]
id = "b"
title = "second"
prompt = "do b"
blocks = ["c"]

[[ticket]]
id = "a"
title = "first"
prompt = "do a"
blocks = ["b"]
`
	p := mustParse(t, src)
	first := ids(p.Order())
	if first != "a,b,c" {
		t.Fatalf("Order: got %q, want %q", first, "a,b,c")
	}
	for i := 0; i < 3; i++ {
		if got := ids(p.Order()); got != first {
			t.Fatalf("Order call %d: got %q, want %q", i, got, first)
		}
	}
	// The same file parsed twice gives the same order.
	q := mustParse(t, src)
	if got := ids(q.Order()); got != first {
		t.Errorf("Order of a second parse: got %q, want %q", got, first)
	}
}

func TestOrderKeepsFileOrderAmongReady(t *testing.T) {
	// b and c are both ready; the file order decides.
	src := `
[[ticket]]
id = "a"
title = "first"
prompt = "do a"
blocks = ["b", "c"]

[[ticket]]
id = "c"
title = "third"
prompt = "do c"

[[ticket]]
id = "b"
title = "second"
prompt = "do b"
`
	p := mustParse(t, src)
	if got := ids(p.Order()); got != "a,c,b" {
		t.Errorf("Order: got %q, want %q", got, "a,c,b")
	}
}

func TestDiamond(t *testing.T) {
	src := `
[[ticket]]
id = "a"
title = "first"
prompt = "do a"
blocks = ["b", "c"]

[[ticket]]
id = "b"
title = "second"
prompt = "do b"
blocks = ["d"]

[[ticket]]
id = "c"
title = "third"
prompt = "do c"
blocks = ["d"]

[[ticket]]
id = "d"
title = "fourth"
prompt = "do d"
`
	p := mustParse(t, src)
	if got := ids(p.Order()); got != "a,b,c,d" {
		t.Errorf("Order: got %q, want %q", got, "a,b,c,d")
	}
}

func TestBlockers(t *testing.T) {
	p := mustParse(t, threeTickets)
	if got := strings.Join(p.Blockers("c"), ","); got != "b" {
		t.Errorf("Blockers(c): got %q, want %q", got, "b")
	}
	if got := p.Blockers("a"); len(got) != 0 {
		t.Errorf("Blockers(a): got %v, want none", got)
	}
	if got := p.Blockers("nope"); len(got) != 0 {
		t.Errorf("Blockers(nope): got %v, want none", got)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "no tickets",
			src:  "",
			want: `tickets.toml: a plan has 1 to 12 tickets, got 0`,
		},
		{
			name: "duplicate id",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"

[[ticket]]
id = "a"
title = "two"
prompt = "do a"
`,
			want: `ticket "a": id: duplicate ticket id`,
		},
		{
			name: "id empty",
			src: `
[[ticket]]
id = ""
title = "one"
prompt = "do a"
`,
			want: `ticket "": id: 1 to 32 characters of [a-z0-9_-], got 0`,
		},
		{
			name: "id starts with dash",
			src: `
[[ticket]]
id = "-a"
title = "one"
prompt = "do a"
`,
			want: `ticket "-a": id: characters must be [a-z0-9_-] starting with a letter or digit`,
		},
		{
			name: "id bad character",
			src: `
[[ticket]]
id = "aA"
title = "one"
prompt = "do a"
`,
			want: `ticket "aA": id: characters must be [a-z0-9_-] starting with a letter or digit`,
		},
		{
			name: "id uppercase",
			src: `
[[ticket]]
id = "A"
title = "one"
prompt = "do a"
`,
			want: `ticket "A": id: characters must be [a-z0-9_-] starting with a letter or digit`,
		},
		{
			name: "title empty",
			src: `
[[ticket]]
id = "a"
title = ""
prompt = "do a"
`,
			want: `ticket "a": title: 1 to 80 runes, not empty after trimming, got 0`,
		},
		{
			name: "title only spaces",
			src: `
[[ticket]]
id = "a"
title = "   "
prompt = "do a"
`,
			want: `ticket "a": title: 1 to 80 runes, not empty after trimming, got 3`,
		},
		{
			name: "title line break",
			src: `
[[ticket]]
id = "a"
title = "one\ntwo"
prompt = "do a"
`,
			want: `ticket "a": title: must not contain a line break`,
		},
		{
			name: "title NUL",
			src: `
[[ticket]]
id = "a"
title = "one\u0000two"
prompt = "do a"
`,
			want: `ticket "a": title: must not contain NUL`,
		},
		{
			name: "prompt empty",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = ""
`,
			want: `ticket "a": prompt: 1 to 20000 runes, not empty after trimming, got 0`,
		},
		{
			name: "prompt only spaces",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "   "
`,
			want: `ticket "a": prompt: 1 to 20000 runes, not empty after trimming, got 3`,
		},
		{
			name: "prompt NUL",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do\u0000a"
`,
			want: `ticket "a": prompt: must not contain NUL`,
		},
		{
			name: "tier spec",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
tier = "spec"
`,
			want: `ticket "a": tier: "spec" cannot nest: a spec ticket has no ticket plan; the valid values are "one-shot" and "reviewed"`,
		},
		{
			name: "tier explicit empty",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
tier = ""
`,
			want: `ticket "a": tier: "" is not a valid tier: the valid values are "one-shot" and "reviewed"`,
		},
		{
			name: "tier unknown",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
tier = "fast"
`,
			want: `ticket "a": tier: "fast" is not a valid tier: the valid values are "one-shot" and "reviewed"`,
		},
		{
			name: "blocks unknown id",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
blocks = ["z"]
`,
			want: `ticket "a": blocks: "z" is not a ticket id`,
		},
		{
			name: "blocks self",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
blocks = ["a"]
`,
			want: `ticket "a": blocks: ticket blocks itself`,
		},
		{
			name: "blocks twice",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
blocks = ["b", "b"]

[[ticket]]
id = "b"
title = "two"
prompt = "do b"
`,
			want: `ticket "a": blocks: "b" is listed twice`,
		},
		{
			name: "cycle of two",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
blocks = ["b"]

[[ticket]]
id = "b"
title = "two"
prompt = "do b"
blocks = ["a"]
`,
			want: `ticket "a": blocks: cycle among a, b`,
		},
		{
			name: "cycle of three",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
blocks = ["b"]

[[ticket]]
id = "b"
title = "two"
prompt = "do b"
blocks = ["c"]

[[ticket]]
id = "c"
title = "three"
prompt = "do c"
blocks = ["a"]
`,
			want: `ticket "a": blocks: cycle among a, b, c`,
		},
		{
			name: "cycle lists file order",
			src: `
[[ticket]]
id = "c"
title = "three"
prompt = "do c"
blocks = ["a"]

[[ticket]]
id = "a"
title = "one"
prompt = "do a"
blocks = ["b"]

[[ticket]]
id = "b"
title = "two"
prompt = "do b"
blocks = ["c"]
`,
			want: `ticket "c": blocks: cycle among c, a, b`,
		},
		{
			name: "cycle lists file order, not DFS order",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
blocks = ["c"]

[[ticket]]
id = "b"
title = "two"
prompt = "do b"
blocks = ["c"]

[[ticket]]
id = "c"
title = "three"
prompt = "do c"
blocks = ["b"]
`,
			want: `ticket "b": blocks: cycle among b, c`,
		},
		{
			name: "unknown key",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
foo = 1
`,
			want: `ticket "a": foo: unknown key`,
		},
		{
			name: "scope leading slash",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = ["/x"]
`,
			want: `ticket "a": scope: entry "/x" has a leading "/"`,
		},
		{
			name: "scope backslash",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = ["a\\b"]
`,
			want: `ticket "a": scope: entry "a\\b" has a backslash`,
		},
		{
			name: "scope trailing space",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = ["x "]
`,
			want: `ticket "a": scope: entry "x " has a trailing space`,
		},
		{
			name: "scope dotdot",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = ["a/../b"]
`,
			want: `ticket "a": scope: entry "a/../b" has a ".." element`,
		},
		{
			name: "scope empty entry",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = [""]
`,
			want: `ticket "a": scope: each entry is 1 to 200 characters and not empty after trimming, got 0 in ""`,
		},
		{
			name: "scope tab only",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = ["\t"]
`,
			want: `ticket "a": scope: each entry is 1 to 200 characters and not empty after trimming, got 1 in "\t"`,
		},
		{
			name: "blocks bad id format",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
blocks = ["A"]
`,
			want: `ticket "a": blocks: "A" is not a ticket id`,
		},
		{
			name: "unknown top-level key",
			src: `
foo = 1

[[ticket]]
id = "a"
title = "one"
prompt = "do a"
`,
			want: `tickets.toml: unknown key "foo"`,
		},
		{
			name: "test_cmd line break",
			src: `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
test_cmd = "go test\ngo vet"
`,
			want: `ticket "a": test_cmd: must not contain a line break`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseErr(t, tt.src); got != tt.want {
				t.Errorf("error:\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestDecodeErrorNamesTicketAndField(t *testing.T) {
	src := `
[[ticket]]
id = "a"
title = 17
prompt = "do a"
`
	got := parseErr(t, src)
	if !strings.HasPrefix(got, `ticket "a": title: `) {
		t.Errorf("error does not name the ticket id and field: %q", got)
	}
	if !strings.Contains(got, "incompatible types") {
		t.Errorf("error does not say the value has the wrong type: %q", got)
	}

	// A bad value in the second ticket names that ticket, not the first.
	src = `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"

[[ticket]]
id = "b"
title = "two"
prompt = "do b"
blocks = "c"
`
	got = parseErr(t, src)
	if !strings.HasPrefix(got, `ticket "b": blocks: `) {
		t.Errorf("error does not name the second ticket and field: %q", got)
	}
}

func TestTicketCount(t *testing.T) {
	build := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString("\n[[ticket]]\nid = \"t")
			b.WriteString(string(rune('a' + i)))
			b.WriteString("\"\ntitle = \"t\"\nprompt = \"do\"\n")
		}
		return b.String()
	}
	if _, err := Parse([]byte(build(12))); err != nil {
		t.Errorf("12 tickets: got error %v, want none", err)
	}
	want := `tickets.toml: a plan has 1 to 12 tickets, got 13`
	if got := parseErr(t, build(13)); got != want {
		t.Errorf("13 tickets:\n got %q\nwant %q", got, want)
	}
}

func TestRuneBoundaries(t *testing.T) {
	// A 32-rune id of "é" is invalid: the character class rejects it.
	src := `
[[ticket]]
id = "` + strings.Repeat("é", 32) + `"
title = "one"
prompt = "do a"
`
	want := `ticket "` + strings.Repeat("é", 32) + `": id: characters must be [a-z0-9_-] starting with a letter or digit`
	if got := parseErr(t, src); got != want {
		t.Errorf("32-rune id:\n got %q\nwant %q", got, want)
	}

	// A 33-character id is too long.
	src = `
[[ticket]]
id = "` + strings.Repeat("a", 33) + `"
title = "one"
prompt = "do a"
`
	want = `ticket "` + strings.Repeat("a", 33) + `": id: 1 to 32 characters of [a-z0-9_-], got 33`
	if got := parseErr(t, src); got != want {
		t.Errorf("33-character id:\n got %q\nwant %q", got, want)
	}

	// An 80-rune title of "é" is valid; 81 is not.
	title := strings.Repeat("é", 80)
	src = `
[[ticket]]
id = "a"
title = "` + title + `"
prompt = "do a"
`
	if _, err := Parse([]byte(src)); err != nil {
		t.Errorf("80-rune title: got error %v, want none", err)
	}
	src = `
[[ticket]]
id = "a"
title = "` + title + `é"
prompt = "do a"
`
	want = `ticket "a": title: 1 to 80 runes, not empty after trimming, got 81`
	if got := parseErr(t, src); got != want {
		t.Errorf("81-rune title:\n got %q\nwant %q", got, want)
	}

	// A 20000-rune prompt is valid; 20001 is not.
	prompt := strings.Repeat("é", 20000)
	src = `
[[ticket]]
id = "a"
title = "one"
prompt = "` + prompt + `"
`
	if _, err := Parse([]byte(src)); err != nil {
		t.Errorf("20000-rune prompt: got error %v, want none", err)
	}
	src = `
[[ticket]]
id = "a"
title = "one"
prompt = "` + prompt + `é"
`
	want = `ticket "a": prompt: 1 to 20000 runes, not empty after trimming, got 20001`
	if got := parseErr(t, src); got != want {
		t.Errorf("20001-rune prompt:\n got %q\nwant %q", got, want)
	}

	// A 200-character scope entry is valid; 201 is not.
	entry := strings.Repeat("é", 200)
	src = `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = ["` + entry + `"]
`
	if _, err := Parse([]byte(src)); err != nil {
		t.Errorf("200-character scope entry: got error %v, want none", err)
	}
	src = `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = ["` + entry + `é"]
`
	want = `ticket "a": scope: each entry is 1 to 200 characters and not empty after trimming, got 201 in "` + strings.Repeat("é", 40) + `..."`
	if got := parseErr(t, src); got != want {
		t.Errorf("201-character scope entry:\n got %q\nwant %q", got, want)
	}

	// A 300-character test_cmd is valid; 301 is not.
	cmd := strings.Repeat("x", 300)
	src = `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
test_cmd = "` + cmd + `"
`
	if _, err := Parse([]byte(src)); err != nil {
		t.Errorf("300-character test_cmd: got error %v, want none", err)
	}
	src = `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
test_cmd = "` + cmd + `x"
`
	want = `ticket "a": test_cmd: at most 300 characters, got 301`
	if got := parseErr(t, src); got != want {
		t.Errorf("301-character test_cmd:\n got %q\nwant %q", got, want)
	}
}

func TestScopeCount(t *testing.T) {
	entries := make([]string, 21)
	for i := range entries {
		entries[i] = `"x"`
	}
	src := `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = [` + strings.Join(entries, ", ") + `]
`
	want := `ticket "a": scope: at most 20 entries, got 21`
	if got := parseErr(t, src); got != want {
		t.Errorf("21 scope entries:\n got %q\nwant %q", got, want)
	}
	entries = entries[:20]
	src = `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
scope = [` + strings.Join(entries, ", ") + `]
`
	if _, err := Parse([]byte(src)); err != nil {
		t.Errorf("20 scope entries: got error %v, want none", err)
	}
}

func TestFileTooLarge(t *testing.T) {
	// A valid plan padded past 256 KiB is refused before parsing.
	src := oneTicket + "\n# " + strings.Repeat("x", maxFileBytes) + "\n"
	if len(src) <= maxFileBytes {
		t.Fatalf("test file is %d bytes, want more than %d", len(src), maxFileBytes)
	}
	want := `tickets.toml: file is ` + itoa(len(src)) + ` bytes, the limit is 262144 (256 KiB)`
	if got := parseErr(t, src); got != want {
		t.Errorf("large file:\n got %q\nwant %q", got, want)
	}
}

func TestErrorTruncatesLongValue(t *testing.T) {
	long := strings.Repeat("x", 50)
	src := `
[[ticket]]
id = "a"
title = "one"
prompt = "do a"
tier = "` + long + `"
`
	got := parseErr(t, src)
	if !strings.Contains(got, `"`+strings.Repeat("x", 40)+`..."`) {
		t.Errorf("error does not truncate the value to 40 runes: %q", got)
	}
	if strings.Contains(got, strings.Repeat("x", 41)) {
		t.Errorf("error repeats more than 40 runes of the value: %q", got)
	}
}

func TestParseFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tickets.toml")
	if err := os.WriteFile(path, []byte(threeTickets), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if got := ids(p.Order()); got != "a,b,c" {
		t.Errorf("Order: got %q, want %q", got, "a,b,c")
	}

	bad := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(bad, []byte("[[ticket]]\nid = \"a\"\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := ParseFile(bad); err == nil {
		t.Error("ParseFile of an invalid plan: want an error, got none")
	} else if !strings.HasPrefix(err.Error(), bad+": ") {
		t.Errorf("ParseFile error does not name the path: %q", err.Error())
	}

	if _, err := ParseFile(filepath.Join(dir, "missing.toml")); err == nil {
		t.Error("ParseFile of a missing file: want an error, got none")
	}
}

// itoa is a small helper so the test does not import strconv for one call.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	j := len(buf)
	for i > 0 {
		j--
		buf[j] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[j:])
}
