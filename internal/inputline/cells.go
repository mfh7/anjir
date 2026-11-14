package inputline

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// screenCell is one printed character with the SGR state it was printed in.
type screenCell struct {
	r       rune
	dim     bool
	reverse bool
}

// sgrState is the SGR state the walk carries from one character to the next.
type sgrState struct {
	dim     bool
	reverse bool
}

// screenCells returns the printed characters of one line, escape sequences
// removed. A tab is a space. Other control characters are dropped.
func screenCells(line string) []screenCell {
	var out []screenCell
	var st sgrState
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case c == 0x1b:
			i = skipEscape(line, i, &st)
		case c == '\t':
			out = append(out, screenCell{r: ' ', dim: st.dim, reverse: st.reverse})
			i++
		case c < 0x20 || c == 0x7f:
			i++
		default:
			r, size := utf8.DecodeRuneInString(line[i:])
			out = append(out, screenCell{r: r, dim: st.dim, reverse: st.reverse})
			i += size
		}
	}
	return out
}

// skipEscape consumes the escape sequence that starts at line[i] (an ESC byte)
// and returns the index after it. A CSI sequence whose final byte is 'm' is
// applied to st. An unterminated sequence returns len(line).
func skipEscape(line string, i int, st *sgrState) int {
	if i+1 >= len(line) {
		return len(line)
	}
	switch b := line[i+1]; {
	case b == '[':
		j := i + 2
		for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
			j++
		}
		if j >= len(line) {
			return len(line)
		}
		if line[j] == 'm' && isSGRParams(line[i+2:j]) {
			applySGR(line[i+2:j], st)
		}
		return j + 1
	case b == ']' || b == 'P' || b == 'X' || b == '^' || b == '_':
		// String sequences end with BEL or ST (ESC \).
		for j := i + 2; j < len(line); j++ {
			if line[j] == 0x07 {
				return j + 1
			}
			if line[j] == 0x1b && j+1 < len(line) && line[j+1] == '\\' {
				return j + 2
			}
		}
		return len(line)
	case b >= 0x20 && b <= 0x2f:
		// Intermediate bytes, then one final byte, as in ESC ( B.
		j := i + 1
		for j < len(line) && line[j] >= 0x20 && line[j] <= 0x2f {
			j++
		}
		return j + 1
	default:
		// A two-byte escape, such as ESC 7 or ESC =.
		return i + 2
	}
}

// isSGRParams reports whether p holds only the digits, ';' and ':' of an SGR
// parameter list. Private sequences (a '?' or '>' prefix) are not SGR.
func isSGRParams(p string) bool {
	for i := 0; i < len(p); i++ {
		c := p[i]
		if !(c >= '0' && c <= '9') && c != ';' && c != ':' {
			return false
		}
	}
	return true
}

// applySGR applies the parameters of one SGR sequence to st. An empty list is
// the reset 0. A parameter with ':' is a sub-parameter form (for example
// 38:5:2) and changes nothing. The colour forms 38;5;n and 38;2;r;g;b consume
// their arguments, so a colour value such as 2 is never read as dim.
func applySGR(params string, st *sgrState) {
	if params == "" {
		params = "0"
	}
	parts := strings.Split(params, ";")
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if strings.Contains(p, ":") {
			continue
		}
		n := 0
		if p != "" {
			v, err := strconv.Atoi(p)
			if err != nil {
				continue
			}
			n = v
		}
		switch n {
		case 0:
			st.dim, st.reverse = false, false
		case 2:
			st.dim = true
		case 22:
			st.dim = false
		case 7:
			st.reverse = true
		case 27:
			st.reverse = false
		case 38, 48, 58:
			if i+1 < len(parts) {
				switch parts[i+1] {
				case "5":
					i += 2
				case "2":
					i += 4
				}
			}
		}
	}
}
