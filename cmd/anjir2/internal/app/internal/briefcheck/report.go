package briefcheck

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

// The tags of a report line: a pass, a finding, a warning, and a check the
// brief left nothing to run. The exported names carry the same values out of
// the package, so every layer builds lines with one set of tags.
const (
	tagOK   = "ok"
	tagFail = "FAIL"
	tagWarn = "warn"
	tagSkip = "skip"

	TagOK   = tagOK
	TagFail = tagFail
	TagWarn = tagWarn
	TagSkip = tagSkip
)

// MaxBytes is the most a brief may hold. A brief becomes the one command-line
// argument of `anjir2 run`, and Linux limits one argument to 128 KiB, so a
// larger brief could pass every check here and still not launch there.
const MaxBytes = 128 << 10

// Line is one line of a report: a tag, then the text of one check.
type Line struct {
	Tag  string
	Text string
}

// Report is one brief check: the file's sha256 and one line per check.
type Report struct {
	// SHA is the sha256 of the file's bytes, in hex. It is empty when the file
	// was not read whole, which happens only over MaxBytes.
	SHA   string
	Lines []Line
}

// Findings counts the lines that stop the brief.
func (r Report) Findings() int { return r.count(tagFail) }

// Warnings counts the lines that ask for a second look.
func (r Report) Warnings() int { return r.count(tagWarn) }

// count counts the lines carrying one tag.
func (r Report) count(tag string) int {
	n := 0
	for _, l := range r.Lines {
		if l.Tag == tag {
			n++
		}
	}
	return n
}

// Print writes the report: the file and its sha256, one line per check, then
// the counts.
func (r Report) Print(w io.Writer, path string) error {
	head := "brief: " + path
	if r.SHA != "" {
		head += " sha256 " + r.SHA
	}
	if _, err := fmt.Fprintln(w, head); err != nil {
		return err
	}
	for _, l := range r.Lines {
		if _, err := fmt.Fprintf(w, "%-6s%s\n", l.Tag, l.Text); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "brief check: %s, %s\n",
		count(r.Findings(), "finding"), count(r.Warnings(), "warning"))
	return err
}

// OverSize is the report of a brief over MaxBytes: the file was not read
// whole, so the check stops with one finding and no sha256.
func OverSize(path string) Report {
	return Report{Lines: []Line{{Tag: tagFail, Text: fmt.Sprintf(
		"brief: %s is over %d KiB, the limit of one command-line argument on Linux",
		path, MaxBytes>>10)}}}
}

// count is a number with its noun, in the singular or the plural.
func count(n int, noun string) string {
	switch n {
	case 0:
		return "no " + noun + "s"
	case 1:
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// sum is the sha256 of text, in hex.
func sum(text []byte) string {
	h := sha256.Sum256(text)
	return hex.EncodeToString(h[:])
}
