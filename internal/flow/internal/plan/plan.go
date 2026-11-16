// Package plan parses and validates the ticket plan of the spec tier:
// a tickets.toml file with a list of tickets and the blocking edges between
// them. It does no I/O beyond reading the file it is given.
package plan

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

// Limits of a ticket plan.
const (
	maxFileBytes = 256 * 1024
	minTickets   = 1
	maxTickets   = 12
	maxIDRunes   = 32
	maxTitleRune = 80
	maxPromptRun = 20000
	maxScopeRune = 200
	maxScope     = 20
	maxTestCmd   = 300
	maxQuoted    = 40
)

// Tier values a ticket may take. The spec tier cannot nest.
const (
	TierOneShot  = "one-shot"
	TierReviewed = "reviewed"
)

// Format describes a tickets.toml to the agent that writes one: the limits of
// every field, said once. The plan prompt of the spec phase embeds this text,
// so the prompt and Parse cannot drift apart; this constant, not Parse, is the
// one place the description of the format is written by hand.
const Format = `a plan is one tickets.toml file of 1 to 12 [[ticket]] tables. Each ticket has:
- id: 1 to 32 characters of [a-z0-9_-], starting with a letter or digit; unique in the file.
- title: 1 to 80 runes, one line.
- prompt: 1 to 20000 runes, the work the ticket does.
- tier: optional, "one-shot" (the default) or "reviewed"; "spec" cannot nest.
- blocks: optional list of ticket ids that must wait for this ticket.
- scope: optional list of at most 20 repository-relative paths (each 1 to 200 characters, no leading "/", no ".." element, no backslash, no trailing space).
- test_cmd: optional one-line extra check of at most 300 characters.
unknown keys, duplicate ids, unknown or repeated blocks entries and cycles are refused, and a file over 256 KiB is refused before parsing.`

// Ticket is one ticket of a plan. Tier is one-shot when the file does not set
// it; an explicit empty tier is an error.
type Ticket struct {
	ID      string   `toml:"id"`
	Title   string   `toml:"title"`
	Prompt  string   `toml:"prompt"`
	Tier    string   `toml:"tier"`
	Blocks  []string `toml:"blocks"`
	Scope   []string `toml:"scope"`
	TestCmd string   `toml:"test_cmd"`
}

// Plan is a parsed and validated tickets.toml, in file order.
type Plan struct {
	Tickets []Ticket
}

// ticketKeys lists the keys a [[ticket]] table takes, in the order they are
// decoded, so a type error names the first bad field deterministically.
var ticketKeys = []string{"id", "title", "prompt", "tier", "blocks", "scope", "test_cmd"}

// Parse parses and validates a tickets.toml given as bytes. A file larger
// than 256 KiB is refused before parsing.
func Parse(data []byte) (Plan, error) {
	if !(len(data) <= maxFileBytes) {
		return Plan{}, fmt.Errorf("tickets.toml: file is %d bytes, the limit is %d (256 KiB)", len(data), maxFileBytes)
	}
	// Each ticket table is decoded on its own so that a bad key or a bad value
	// can name the ticket it belongs to.
	var raw struct {
		Ticket []map[string]toml.Primitive `toml:"ticket"`
	}
	md, err := toml.Decode(string(data), &raw)
	if err != nil {
		return Plan{}, fmt.Errorf("tickets.toml: %w", err)
	}
	if keys := md.Undecoded(); !(len(keys) == 0) {
		return Plan{}, fmt.Errorf("tickets.toml: unknown key %q", keys[0].String())
	}
	p := Plan{Tickets: make([]Ticket, len(raw.Ticket))}
	tierSet := make([]bool, len(raw.Ticket))
	for i, table := range raw.Ticket {
		t, set, err := decodeTicket(md, table)
		if err != nil {
			return Plan{}, err
		}
		p.Tickets[i] = t
		tierSet[i] = set
	}
	if err := p.validate(tierSet); err != nil {
		return Plan{}, err
	}
	return p, nil
}

// decodeTicket decodes one [[ticket]] table and reports whether it sets tier.
func decodeTicket(md toml.MetaData, table map[string]toml.Primitive) (Ticket, bool, error) {
	var t Ticket
	seen := make(map[string]bool, len(table))
	for _, key := range ticketKeys {
		prim, ok := table[key]
		if !ok {
			continue
		}
		if err := md.PrimitiveDecode(prim, fieldOf(&t, key)); err != nil {
			return Ticket{}, false, ticketErr(t.ID, key, "%v", err)
		}
		seen[key] = true
	}
	var unknown []string
	for key := range table {
		if !seen[key] {
			unknown = append(unknown, key)
		}
	}
	if !(len(unknown) == 0) {
		sort.Strings(unknown)
		return Ticket{}, false, ticketErr(t.ID, unknown[0], "unknown key")
	}
	return t, seen["tier"], nil
}

// fieldOf returns the field of t that key names.
func fieldOf(t *Ticket, key string) any {
	switch key {
	case "id":
		return &t.ID
	case "title":
		return &t.Title
	case "prompt":
		return &t.Prompt
	case "tier":
		return &t.Tier
	case "blocks":
		return &t.Blocks
	case "scope":
		return &t.Scope
	case "test_cmd":
		return &t.TestCmd
	}
	return nil
}

// ParseFile reads and parses the tickets.toml at path.
func ParseFile(path string) (Plan, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Plan{}, err
	}
	p, err := Parse(data)
	if err != nil {
		return Plan{}, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// validate checks the whole plan; every error names the ticket id and field.
// tierSet says which tickets set tier in the file; only an absent tier
// defaults to one-shot.
func (p *Plan) validate(tierSet []bool) error {
	if !(len(p.Tickets) >= minTickets && len(p.Tickets) <= maxTickets) {
		return fmt.Errorf("tickets.toml: a plan has %d to %d tickets, got %d", minTickets, maxTickets, len(p.Tickets))
	}
	index := make(map[string]int, len(p.Tickets))
	for i := range p.Tickets {
		t := &p.Tickets[i]
		if err := checkID(t.ID); err != nil {
			return err
		}
		if _, dup := index[t.ID]; dup {
			return ticketErr(t.ID, "id", "duplicate ticket id")
		}
		index[t.ID] = i
		if !tierSet[i] {
			t.Tier = TierOneShot
		}
	}
	for i := range p.Tickets {
		t := &p.Tickets[i]
		if err := checkText(t); err != nil {
			return err
		}
		if err := checkTier(t); err != nil {
			return err
		}
		if err := checkScope(t); err != nil {
			return err
		}
		if err := checkTestCmd(t); err != nil {
			return err
		}
	}
	for i := range p.Tickets {
		if err := checkBlocks(&p.Tickets[i], index); err != nil {
			return err
		}
	}
	if cycle := findCycle(p.Tickets, index); !(len(cycle) == 0) {
		return ticketErr(cycle[0], "blocks", "cycle among %s", strings.Join(cycle, ", "))
	}
	return nil
}

// checkID reports an id outside 1 to 32 characters of [a-z0-9_-] that starts
// with a letter or digit.
func checkID(id string) error {
	n := utf8.RuneCountInString(id)
	if !(n >= 1 && n <= maxIDRunes) {
		return ticketErr(id, "id", "1 to %d characters of [a-z0-9_-], got %d", maxIDRunes, n)
	}
	for i, r := range id {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-'
		if i == 0 {
			ok = (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		}
		if !ok {
			return ticketErr(id, "id", "characters must be [a-z0-9_-] starting with a letter or digit")
		}
	}
	return nil
}

// checkText checks the title, prompt and that neither holds a NUL byte.
func checkText(t *Ticket) error {
	if strings.ContainsRune(t.Title, 0) {
		return ticketErr(t.ID, "title", "must not contain NUL")
	}
	if strings.ContainsRune(t.Prompt, 0) {
		return ticketErr(t.ID, "prompt", "must not contain NUL")
	}
	n := utf8.RuneCountInString(t.Title)
	if !(strings.TrimSpace(t.Title) != "" && n >= 1 && n <= maxTitleRune) {
		return ticketErr(t.ID, "title", "1 to %d runes, not empty after trimming, got %d", maxTitleRune, n)
	}
	if strings.ContainsAny(t.Title, "\r\n") {
		return ticketErr(t.ID, "title", "must not contain a line break")
	}
	n = utf8.RuneCountInString(t.Prompt)
	if !(strings.TrimSpace(t.Prompt) != "" && n >= 1 && n <= maxPromptRun) {
		return ticketErr(t.ID, "prompt", "1 to %d runes, not empty after trimming, got %d", maxPromptRun, n)
	}
	return nil
}

// checkTier accepts the absent value (already defaulted to one-shot) and the
// two tiers; a spec cannot nest.
func checkTier(t *Ticket) error {
	switch t.Tier {
	case TierOneShot, TierReviewed:
		return nil
	case "spec":
		return ticketErr(t.ID, "tier", "\"spec\" cannot nest: a spec ticket has no ticket plan; the valid values are %q and %q", TierOneShot, TierReviewed)
	}
	return ticketErr(t.ID, "tier", "%q is not a valid tier: the valid values are %q and %q", short(t.Tier), TierOneShot, TierReviewed)
}

// checkScope checks every scope entry and the count.
func checkScope(t *Ticket) error {
	if !(len(t.Scope) <= maxScope) {
		return ticketErr(t.ID, "scope", "at most %d entries, got %d", maxScope, len(t.Scope))
	}
	for _, s := range t.Scope {
		n := utf8.RuneCountInString(s)
		if !(strings.TrimSpace(s) != "" && n >= 1 && n <= maxScopeRune) {
			return ticketErr(t.ID, "scope", "each entry is 1 to %d characters and not empty after trimming, got %d in %q", maxScopeRune, n, short(s))
		}
		if strings.HasPrefix(s, "/") {
			return ticketErr(t.ID, "scope", "entry %q has a leading \"/\"", short(s))
		}
		if strings.Contains(s, "\\") {
			return ticketErr(t.ID, "scope", "entry %q has a backslash", short(s))
		}
		if strings.HasSuffix(s, " ") {
			return ticketErr(t.ID, "scope", "entry %q has a trailing space", short(s))
		}
		for _, elem := range strings.Split(s, "/") {
			if elem == ".." {
				return ticketErr(t.ID, "scope", "entry %q has a \"..\" element", short(s))
			}
		}
	}
	return nil
}

// checkTestCmd checks the length and that the command is one line.
func checkTestCmd(t *Ticket) error {
	n := utf8.RuneCountInString(t.TestCmd)
	if !(n <= maxTestCmd) {
		return ticketErr(t.ID, "test_cmd", "at most %d characters, got %d", maxTestCmd, n)
	}
	if strings.ContainsAny(t.TestCmd, "\r\n") {
		return ticketErr(t.ID, "test_cmd", "must not contain a line break")
	}
	return nil
}

// checkBlocks checks every edge: a known id, not the ticket itself, no repeat.
func checkBlocks(t *Ticket, index map[string]int) error {
	seen := make(map[string]bool, len(t.Blocks))
	for _, b := range t.Blocks {
		if b == t.ID {
			return ticketErr(t.ID, "blocks", "ticket blocks itself")
		}
		if _, ok := index[b]; !ok {
			return ticketErr(t.ID, "blocks", "%q is not a ticket id", short(b))
		}
		if seen[b] {
			return ticketErr(t.ID, "blocks", "%q is listed twice", short(b))
		}
		seen[b] = true
	}
	return nil
}

// findCycle returns the ids on a cycle in file order, or nil when there is none.
func findCycle(tickets []Ticket, index map[string]int) []string {
	const (
		unvisited = 0
		onStack   = 1
		done      = 2
	)
	state := make([]int, len(tickets))
	var stack []int
	var cycle []int
	var dfs func(i int) bool
	dfs = func(i int) bool {
		state[i] = onStack
		stack = append(stack, i)
		for _, b := range tickets[i].Blocks {
			j, ok := index[b]
			if !ok {
				continue
			}
			if state[j] == onStack {
				for k := len(stack) - 1; k >= 0; k-- {
					if stack[k] == j {
						cycle = append(cycle, stack[k:]...)
						return true
					}
				}
			}
			if state[j] == unvisited && dfs(j) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		state[i] = done
		return false
	}
	for i := range tickets {
		if state[i] == unvisited && dfs(i) {
			break
		}
	}
	if len(cycle) == 0 {
		return nil
	}
	sort.Ints(cycle)
	out := make([]string, len(cycle))
	for i, j := range cycle {
		out[i] = tickets[j].ID
	}
	return out
}

// Order returns the tickets in a deterministic topological order: a ticket
// comes after every ticket that blocks it, and among ready tickets the order
// of the file is kept.
func (p Plan) Order() []Ticket {
	index := make(map[string]int, len(p.Tickets))
	for i, t := range p.Tickets {
		index[t.ID] = i
	}
	// blockers[i] holds the indexes of the tickets that must come before i.
	blockers := make([][]int, len(p.Tickets))
	for i, t := range p.Tickets {
		for _, b := range t.Blocks {
			if j, ok := index[b]; ok {
				blockers[j] = append(blockers[j], i)
			}
		}
	}
	placed := make([]bool, len(p.Tickets))
	out := make([]Ticket, 0, len(p.Tickets))
	for len(out) < len(p.Tickets) {
		pick := -1
		for i := range p.Tickets {
			if placed[i] {
				continue
			}
			ready := true
			for _, j := range blockers[i] {
				if !placed[j] {
					ready = false
					break
				}
			}
			if ready {
				pick = i
				break
			}
		}
		if pick < 0 {
			// A cycle: parsing refuses it, so return what is placed.
			break
		}
		placed[pick] = true
		out = append(out, p.Tickets[pick])
	}
	return out
}

// Blockers returns the ids of the tickets that block id, in file order.
func (p Plan) Blockers(id string) []string {
	var out []string
	for _, t := range p.Tickets {
		for _, b := range t.Blocks {
			if b == id {
				out = append(out, t.ID)
				break
			}
		}
	}
	return out
}

// ticketErr builds an error that names the ticket id and the field, and
// quotes no more than maxQuoted runes of any value.
func ticketErr(id, field, format string, args ...any) error {
	return fmt.Errorf("ticket %q: %s: %s", short(id), field, fmt.Sprintf(format, args...))
}

// short truncates s to maxQuoted runes so an error never repeats a long value.
func short(s string) string {
	if utf8.RuneCountInString(s) <= maxQuoted {
		return s
	}
	r := []rune(s)
	return string(r[:maxQuoted]) + "..."
}
