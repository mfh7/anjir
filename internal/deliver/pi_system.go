package deliver

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// piSystem names the system whose Pi rules apply. The pure rules take it as a
// value so they run and are tested on every host.
type piSystem int

const (
	piSystemUnix piSystem = iota
	piSystemWindows
)

// piHostSystem returns the system of the running binary.
func piHostSystem() piSystem {
	if runtime.GOOS == "windows" {
		return piSystemWindows
	}
	return piSystemUnix
}

// errNoPiSockets is the refusal of a Claude socket on a platform without unix
// sockets: nothing is sent and the caller keeps its own path.
var errNoPiSockets = errors.New("this platform has no unix socket delivery")

// errPiPipeMissing marks one Windows dial refusal: the address file names a
// valid pipe, but the pipe (or the address file itself) is no longer there,
// because Pi was closed. Only the Windows dial returns it, so unix error output
// does not change; Deliver adds the receiver cure for it.
var errPiPipeMissing = errors.New("the Pi pipe is not there")

const (
	// piPipeNamePrefix starts every Pi named pipe on Windows.
	piPipeNamePrefix = `\\.\pipe\anjir2-pi-`
	// piPipeLineBytes is the exact length of the address line: the prefix, the
	// 32 lower-case hex digits and the newline.
	piPipeLineBytes = 52
	// piPipeReadLimit is the most the sender reads from the address file: one
	// byte over the exact line detects an oversized file.
	piPipeReadLimit = piPipeLineBytes + 1
	// piPipeHexDigits is the number of random hex digits in the pipe name.
	piPipeHexDigits = 32
)

// piPipeAddressData applies rule 1 to the bytes read from an address file:
// exactly 52 bytes, the Pi pipe prefix, 32 lower-case hex digits and a final
// newline. Any other content, including a CRLF, a BOM, an upper-case hex digit,
// another pipe or a path, is refused. It returns the pipe name without the
// newline.
func piPipeAddressData(data []byte) (string, error) {
	if len(data) != piPipeLineBytes {
		return "", fmt.Errorf("the Pi pipe address is %d bytes, want exactly %d", len(data), piPipeLineBytes)
	}
	if data[len(data)-1] != '\n' {
		return "", errors.New("the Pi pipe address has no final newline")
	}
	line := data[:len(data)-1]
	if !strings.HasPrefix(string(line), piPipeNamePrefix) {
		return "", errors.New("the Pi pipe address does not name a Pi pipe")
	}
	hexPart := line[len(piPipeNamePrefix):]
	if len(hexPart) != piPipeHexDigits {
		return "", fmt.Errorf("the Pi pipe address has %d hex digits, want %d", len(hexPart), piPipeHexDigits)
	}
	for _, c := range hexPart {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", errors.New("the Pi pipe address has a character that is not a lower-case hex digit")
		}
	}
	return string(line), nil
}

// readPiPipeAddress reads the address file at path with rule 1: Lstat says it
// is a regular file, not a link or reparse point; at most 53 bytes are read;
// and the content is the exact 52-byte line. A missing file wraps fs.ErrNotExist
// so the caller keeps the missing cause; an empty, unreadable or foreign file
// does not.
func readPiPipeAddress(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("the Pi pipe address %q: %w", path, err)
	}
	if err := piRegularFileRule(piPathFacts{IsDir: info.IsDir(), Mode: info.Mode()}); err != nil {
		return "", fmt.Errorf("the Pi pipe address %q %w", path, err)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("the Pi pipe address %q: %w", path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, piPipeReadLimit))
	if err != nil {
		return "", fmt.Errorf("the Pi pipe address %q: %w", path, err)
	}
	name, err := piPipeAddressData(data)
	if err != nil {
		return "", fmt.Errorf("the Pi pipe address %q: %w", path, err)
	}
	return name, nil
}

// piPathFacts is what one Lstat call reported, passed to the pure rules as
// values: whether the path is there, whether it is a directory, and its mode.
type piPathFacts struct {
	Err   error
	IsDir bool
	Mode  fs.FileMode
}

// piRegularFileRule refuses a path that is not a regular file: a link, a
// reparse point, a directory or anything else Lstat did not find.
func piRegularFileRule(facts piPathFacts) error {
	if facts.Err != nil {
		return facts.Err
	}
	if facts.Mode&fs.ModeSymlink != 0 {
		return errors.New("is a symlink")
	}
	if facts.Mode&fs.ModeIrregular != 0 {
		return errors.New("is a reparse point")
	}
	if facts.IsDir || facts.Mode.IsDir() {
		return errors.New("is a directory")
	}
	if !facts.Mode.IsRegular() {
		return errors.New("is not a regular file")
	}
	return nil
}

// piEndpointFor is the receiver's endpointFor under system: p- plus the
// first 16 hex characters of sha256("anjir2-pi-native-v2\n" + terminalID + "\n"
// + sessionFile), in dir. The ending is .pipe on Windows and .sock on unix. The
// terminal and the session are the verified binding; a public or canonical pane
// string never enters the hash. Only the unix endpoint is refused over the
// 100-byte limit, because a unix socket path is short; a Windows endpoint is an
// address file and has no such limit.
func piEndpointFor(system piSystem, dir, terminalID, sessionFile string) (string, error) {
	sum := sha256.Sum256([]byte("anjir2-pi-native-v2\n" + terminalID + "\n" + sessionFile))
	name := "p-" + hex.EncodeToString(sum[:])[:16]
	if system == piSystemWindows {
		return piJoinWindows(dir, name+".pipe"), nil
	}
	endpoint := filepath.Join(dir, name+".sock")
	if len(endpoint) > piEndpointMaxBytes {
		return "", fmt.Errorf("the Pi endpoint %s is over the %d-byte unix path limit", endpoint, piEndpointMaxBytes)
	}
	return endpoint, nil
}

// piJoinWindows joins dir and name with a backslash, dropping trailing
// separators from dir. It is pure text so a Windows endpoint is the same on
// every host.
func piJoinWindows(dir, name string) string {
	base := strings.TrimRight(dir, `\/`)
	if base == "" {
		return name
	}
	return base + `\` + name
}

// piWindowsParseAbs parses an absolute Windows path into its root and cleaned
// parts. The root is "X:" for a drive path or `\\host\share` for a UNC path;
// either slash separates, and "." and ".." are resolved lexically. ok is false
// when p is not absolute: C:pi and \pi are not.
func piWindowsParseAbs(p string) (root string, parts []string, ok bool) {
	s := strings.ReplaceAll(p, "/", `\`)
	if strings.HasPrefix(s, `\\`) {
		fields := strings.Split(s[2:], `\`)
		idx := 0
		for idx < len(fields) && fields[idx] == "" {
			idx++
		}
		if idx >= len(fields) {
			return "", nil, false
		}
		host := fields[idx]
		idx++
		for idx < len(fields) && fields[idx] == "" {
			idx++
		}
		if idx >= len(fields) {
			return "", nil, false
		}
		share := fields[idx]
		idx++
		return `\\` + host + `\` + share, piCleanWindowsParts(fields[idx:]), true
	}
	if len(s) >= 3 && piIsASCIILetter(s[0]) && s[1] == ':' && s[2] == '\\' {
		return s[:2], piCleanWindowsParts(strings.Split(s[3:], `\`)), true
	}
	return "", nil, false
}

func piIsASCIILetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// piCleanWindowsParts resolves "." and ".." lexically, never above the root.
func piCleanWindowsParts(raw []string) []string {
	parts := make([]string, 0, len(raw))
	for _, seg := range raw {
		switch seg {
		case "", ".":
			continue
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		default:
			parts = append(parts, seg)
		}
	}
	return parts
}

// piWindowsDirParts applies the Windows folder rule's lexical part: dir must
// be absolute and strictly below home, on the cleaned path text with either
// slash and any case. It returns the full paths of every part from just below
// home down to dir itself, in order. The home folder's own path is not included.
func piWindowsDirParts(dir, home string) ([]string, error) {
	dirRoot, dirParts, ok := piWindowsParseAbs(dir)
	if !ok {
		return nil, fmt.Errorf("the Pi socket directory %q is not absolute", dir)
	}
	homeRoot, homeParts, ok := piWindowsParseAbs(home)
	if !ok {
		return nil, fmt.Errorf("the Pi socket directory %q is not below the home folder %q", dir, home)
	}
	if !strings.EqualFold(dirRoot, homeRoot) || len(dirParts) <= len(homeParts) {
		return nil, fmt.Errorf("the Pi socket directory %q is not below the home folder %q", dir, home)
	}
	for i := range homeParts {
		if !strings.EqualFold(dirParts[i], homeParts[i]) {
			return nil, fmt.Errorf("the Pi socket directory %q is not below the home folder %q", dir, home)
		}
	}
	parts := make([]string, 0, len(dirParts)-len(homeParts))
	cur := dirRoot
	for i, seg := range dirParts {
		cur += `\` + seg
		if i >= len(homeParts) {
			parts = append(parts, cur)
		}
	}
	return parts, nil
}

// piWindowsDirRule checks the Lstat facts of the parts of the folder, one fact
// per part in the order piWindowsDirParts returns them. Every part must be a
// real directory, not a link or junction; a fact with an error keeps that error
// wrapped, so a missing part keeps fs.ErrNotExist for the caller's cure.
func piWindowsDirRule(parts []string, facts []piPathFacts) error {
	if len(facts) != len(parts) {
		return fmt.Errorf("the Pi socket directory check got %d facts for %d parts", len(facts), len(parts))
	}
	for i, part := range parts {
		f := facts[i]
		switch {
		case f.Err != nil:
			return fmt.Errorf("the Pi socket directory %q: %w", part, f.Err)
		case f.Mode&fs.ModeSymlink != 0:
			return fmt.Errorf("the Pi socket directory %q is a link or junction", part)
		case f.Mode&fs.ModeIrregular != 0:
			return fmt.Errorf("the Pi socket directory %q is a link or junction", part)
		case !f.IsDir && !f.Mode.IsDir():
			return fmt.Errorf("the Pi socket directory %q is not a directory", part)
		}
	}
	return nil
}

// piWindowsProcessNamesPi reports whether one Windows process names Pi through
// its name, its argv0 or its command line.
func piWindowsProcessNamesPi(p herdr.ForegroundProc) bool {
	return piWindowsWordNamesPi(p.Name) ||
		piWindowsWordNamesPi(p.Argv0) ||
		piWindowsCmdlineNamesPi(p.Cmdline)
}

// piWindowsWordNamesPi reports whether a single word or path names Pi: a
// program called pi (pi, pi.exe, pi.cmd, pi.ps1) or one of the two Pi cli.js
// paths.
func piWindowsWordNamesPi(word string) bool {
	return piWindowsProgramName(word) || piWindowsCLIWord(word)
}

// piWindowsProgramName reports whether word's base name is one of the four
// names of the program pi, any case and either slash in the path.
func piWindowsProgramName(word string) bool {
	switch piWindowsBaseName(word) {
	case "pi", "pi.exe", "pi.cmd", "pi.ps1":
		return true
	}
	return false
}

// piWindowsBaseName returns the lower-case base name after the last slash of
// either kind.
func piWindowsBaseName(s string) string {
	if i := strings.LastIndexAny(s, `\/`); i >= 0 {
		s = s[i+1:]
	}
	return strings.ToLower(s)
}

// piWindowsCLIWord reports whether word ends in one of the two Pi cli.js
// paths, either slash and any case, with pi-coding-agent starting the word or
// following a slash. A folder of @oh-my-pi before pi-coding-agent is omp, not
// Pi, and never counts.
func piWindowsCLIWord(word string) bool {
	norm := strings.ToLower(strings.ReplaceAll(word, `\`, `/`))
	for _, suffix := range []string{
		"pi-coding-agent/dist/bundle/cli.js",
		"pi-coding-agent/dist/cli.js",
	} {
		if !strings.HasSuffix(norm, suffix) {
			continue
		}
		rest := norm[:len(norm)-len(suffix)]
		if rest != "" {
			if !strings.HasSuffix(rest, "/") {
				continue
			}
			folder := strings.TrimSuffix(rest, "/")
			if i := strings.LastIndexByte(folder, '/'); i >= 0 {
				folder = folder[i+1:]
			}
			if folder == "@oh-my-pi" {
				continue
			}
		}
		return true
	}
	return false
}

// piWindowsCmdlineNamesPi reads one Windows command line with the contract's
// rules: any word ending in one of the two cli.js paths, or a word in program
// position whose base name is pi, pi.exe, pi.cmd or pi.ps1. Program position is
// the first word; the program cmd runs when the first word is cmd or cmd.exe;
// and the word right after -c, -command or -file when the first word is
// powershell, powershell.exe, pwsh or pwsh.exe. On a failed split, cmd's
// program is still read from the raw line, with the raw first word deciding cmd
// or not; otherwise the line does not count.
func piWindowsCmdlineNamesPi(line string) bool {
	if words, err := cmdline.Words(cmdline.Windows, line); err == nil {
		if len(words) == 0 {
			return false
		}
		for _, w := range words {
			if piWindowsCLIWord(w) {
				return true
			}
		}
		first := words[0]
		if piWindowsProgramName(first) {
			return true
		}
		if piWindowsIsCmd(first) {
			prog, ok := piWindowsCmdProgram(line)
			return ok && piWindowsProgramName(prog)
		}
		if piWindowsIsPowerShell(first) {
			for i := 1; i+1 < len(words); i++ {
				switch strings.ToLower(words[i]) {
				case "-c", "-command", "-file":
					if piWindowsProgramName(words[i+1]) {
						return true
					}
				}
			}
		}
		return false
	}
	// The split failed: read the raw first word only to decide cmd or not.
	first, _, ok := piWindowsRawFirstWord(line)
	if !ok {
		return false
	}
	if piWindowsIsCmd(first) {
		prog, ok := piWindowsCmdProgram(line)
		return ok && piWindowsProgramName(prog)
	}
	return false
}

// piWindowsIsCmd reports whether word names cmd or cmd.exe.
func piWindowsIsCmd(word string) bool {
	switch piWindowsBaseName(word) {
	case "cmd", "cmd.exe":
		return true
	}
	return false
}

// piWindowsIsPowerShell reports whether word names powershell, powershell.exe,
// pwsh or pwsh.exe.
func piWindowsIsPowerShell(word string) bool {
	switch piWindowsBaseName(word) {
	case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
		return true
	}
	return false
}

// piWindowsRawFirstWord reads the first word of line from the raw text, as
// rule 7 says when Words gives no words: leading spaces and tabs are skipped,
// a leading double quote runs to the next double quote, and otherwise the word
// runs to the next space or tab. It returns the word and the rest of the line
// after it. ok is false when line has no word or a leading quote has no closing
// quote.
func piWindowsRawFirstWord(line string) (word, rest string, ok bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return "", "", false
	}
	if line[i] == '"' {
		j := strings.IndexByte(line[i+1:], '"')
		if j < 0 {
			return "", "", false
		}
		end := i + 1 + j
		return line[i+1 : end], line[end+1:], true
	}
	end := i
	for end < len(line) && line[end] != ' ' && line[end] != '\t' {
		end++
	}
	return line[i:end], line[end:], true
}

// piWindowsCmdProgram reads the program cmd runs from the raw line after the
// first word and its switches, following the contract's cmd rule.
func piWindowsCmdProgram(line string) (string, bool) {
	first, rest, ok := piWindowsRawFirstWord(line)
	if !ok || !piWindowsIsCmd(first) {
		return "", false
	}
	i := 0
	for {
		for i < len(rest) && (rest[i] == ' ' || rest[i] == '\t') {
			i++
		}
		if i >= len(rest) || rest[i] != '/' {
			return "", false
		}
		start := i
		for i < len(rest) && rest[i] != ' ' && rest[i] != '\t' {
			i++
		}
		token := rest[start:i]
		if strings.EqualFold(token, "/c") || strings.EqualFold(token, "/k") {
			return piWindowsCmdRun(rest[i:])
		}
	}
}

// piWindowsCmdRun reads the program after cmd's /c or /k switch.
func piWindowsCmdRun(rest string) (string, bool) {
	rest = strings.TrimLeft(rest, " \t")
	if rest == "" {
		return "", false
	}
	if strings.HasPrefix(rest, `""`) {
		rest = rest[1:]
	}
	if rest == "" {
		return "", false
	}
	if rest[0] == '"' {
		j := strings.IndexByte(rest[1:], '"')
		if j < 0 {
			return "", false
		}
		prog := rest[1 : 1+j]
		if prog == "" {
			return "", false
		}
		return prog, true
	}
	end := 0
	for end < len(rest) && rest[end] != ' ' && rest[end] != '\t' {
		end++
	}
	prog := rest[:end]
	if prog == "" {
		return "", false
	}
	return prog, true
}

// piProcessesFor returns the foreground processes that are Pi under system. On
// unix that is a process named pi, or one whose argv0's base name is pi. On
// Windows the contract requires the process list to hold exactly one process,
// and its name, argv0 or command line to name Pi.
func piProcessesFor(system piSystem, procs []herdr.ForegroundProc) []herdr.ForegroundProc {
	var out []herdr.ForegroundProc
	if system == piSystemWindows {
		if len(procs) != 1 || !piWindowsProcessNamesPi(procs[0]) {
			return nil
		}
		return []herdr.ForegroundProc{procs[0]}
	}
	for _, f := range procs {
		if f.Name == "pi" || path.Base(f.Argv0) == "pi" {
			out = append(out, f)
		}
	}
	return out
}
