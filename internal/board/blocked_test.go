package board

import (
	"strings"
	"testing"
)

// TestParseBlocked pins the mechanical reader of the stage-1 blocked format
// (MGRSTAGE2C2, GitHub #61): the last complete three-word block, in order,
// each word at the start of its own line; never a guess from one word.
func TestParseBlocked(t *testing.T) {
	rows := []struct {
		name        string
		plain       string
		cause, need string
		tried       string
		ok          bool
	}{
		{"full block", "TERHALANG: quota habis\nBUTUH: keputusan user\nSUDAH DICOBA: retry 3x, gagal",
			"quota habis", "keputusan user", "retry 3x, gagal", true},
		{"manager.md placeholder bytes", "TERHALANG: <one sentence: the cause>\nBUTUH: <one sentence: the decision or access needed>\nSUDAH DICOBA: <what was tried, with each result>",
			"<one sentence: the cause>", "<one sentence: the decision or access needed>", "<what was tried, with each result>", true},
		{"block inside other output", "some scroll\n> prompt line\nTERHALANG: cause here\nBUTUH: need here\nSUDAH DICOBA: tried here\n\nmore output",
			"cause here", "need here", "tried here", true},
		{"continuation joined with one space", "TERHALANG: line one\nline two\nBUTUH: need\nSUDAH DICOBA: tried",
			"line one line two", "need", "tried", true},
		{"last block wins", "TERHALANG: old cause\nBUTUH: old need\nSUDAH DICOBA: old tried\n\nwork happened\n\nTERHALANG: new cause\nBUTUH: new need\nSUDAH DICOBA: new tried",
			"new cause", "new need", "new tried", true},
		{"last block incomplete, earlier one read", "TERHALANG: good cause\nBUTUH: good need\nSUDAH DICOBA: good tried\n\nTERHALANG: broken only",
			"good cause", "good need", "good tried", true},
		{"tried value runs to end of text", "TERHALANG: c\nBUTUH: n\nSUDAH DICOBA: t\ntried continues",
			"c", "n", "t tried continues", true},
		{"empty input", "", "", "", "", false},
		{"single word never a block", "TERHALANG: only this", "", "", "", false},
		{"missing BUTUH", "TERHALANG: c\nSUDAH DICOBA: t", "", "", "", false},
		{"out of order", "BUTUH: n\nTERHALANG: c\nSUDAH DICOBA: t", "", "", "", false},
		{"blank line between parts", "TERHALANG: c\n\nBUTUH: n\nSUDAH DICOBA: t", "", "", "", false},
		{"empty value", "TERHALANG: \nBUTUH: n\nSUDAH DICOBA: t", "", "", "", false},
		{"words mid-line", "say TERHALANG: c\nand BUTUH: n\nthen SUDAH DICOBA: t", "", "", "", false},
		{"no block at all", "a manager doing work\nno format here", "", "", "", false},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			cause, need, tried, ok := ParseBlocked(r.plain)
			if ok != r.ok || cause != r.cause || need != r.need || tried != r.tried {
				t.Errorf("ParseBlocked = %q, %q, %q, %v; want %q, %q, %q, %v",
					cause, need, tried, ok, r.cause, r.need, r.tried, r.ok)
			}
		})
	}
}

// TestBlockedLine pins the board manager line for a parsed block: the
// "blocked: " prefix and the cause cut at 120 RUNES, pinned by independent
// literal 120- and 121-rune cases (T-1292: neither the input nor the expected
// output may derive from the package's own bound).
func TestBlockedLine(t *testing.T) {
	if got := BlockedLine("quota habis"); got != "blocked: quota habis" {
		t.Errorf("BlockedLine = %q", got)
	}
	runes120 := strings.Repeat("é", 120)
	if got := BlockedLine(runes120); got != "blocked: "+runes120 {
		t.Errorf("a 120-rune cause must pass whole, got %q", got)
	}
	runes121 := runes120 + "z"
	if got := BlockedLine(runes121); got != "blocked: "+runes120 {
		t.Errorf("a 121-rune cause must lose its last rune, got %q", got)
	}
	if got := BlockedLine(""); got != "blocked: " {
		t.Errorf("BlockedLine(\"\") = %q, want %q", got, "blocked: ")
	}
}
