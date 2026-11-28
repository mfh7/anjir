package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// placeholder matches a <NAME> slot of a test command template, such as <OBJ>
// or <client>; a shell redirection (< in.txt, <./x) is not one.
var placeholder = regexp.MustCompile(`<[A-Za-z_][A-Za-z0-9_]*>`)

// HasPlaceholder reports whether cmd still holds a <NAME> slot. Init never
// writes such a command as test_cmd.
func HasPlaceholder(cmd string) bool { return placeholder.MatchString(cmd) }

// testCmdLine matches the start of a top-level test_cmd line.
var testCmdLine = regexp.MustCompile(`^[ \t]*test_cmd[ \t]*=`)

// CurrentTestCmd returns the test_cmd of repoRoot's project.toml as written,
// blank or missing included (an empty string), without the checks Load makes.
func CurrentTestCmd(repoRoot string) (string, error) {
	path := filepath.Join(repoRoot, StateDir, "project.toml")
	var v struct {
		TestCmd string `toml:"test_cmd"`
	}
	if _, err := toml.DecodeFile(path, &v); err != nil {
		return "", fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return v.TestCmd, nil
}

// SetTestCmd rewrites the test_cmd line of repoRoot's project.toml to cmd and
// keeps every other line byte for byte; a file without a top-level test_cmd
// line gets one as its first line. It writes nothing when the rewritten file
// would decode to anything but the old file with test_cmd set to cmd (for
// example a test_cmd that spans lines). The new file replaces the old one in
// one rename, with the old file's permissions.
func SetTestCmd(repoRoot, cmd string) error {
	path := filepath.Join(repoRoot, StateDir, "project.toml")
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(struct {
		TestCmd string `toml:"test_cmd"`
	}{cmd}); err != nil {
		return err
	}
	line := strings.TrimSuffix(buf.String(), "\n")
	lines := strings.SplitAfter(string(old), "\n")
	at := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "[") {
			break
		}
		if testCmdLine.MatchString(l) {
			at = i
			break
		}
	}
	if at < 0 {
		lines = append([]string{line + "\n"}, lines...)
	} else {
		end := "\n"
		switch {
		case strings.HasSuffix(lines[at], "\r\n"):
			end = "\r\n"
		case !strings.HasSuffix(lines[at], "\n"):
			end = ""
		}
		lines[at] = line + end
	}
	updated := strings.Join(lines, "")
	if err := sameExceptTestCmd(string(old), updated, cmd); err != nil {
		return fmt.Errorf("cannot rewrite test_cmd in %s, nothing written: %w; edit the file by hand", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".project.toml-*")
	if err != nil {
		return err
	}
	_, werr := tmp.WriteString(updated)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), info.Mode().Perm())); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// sameExceptTestCmd reports an error unless updated decodes to old with
// test_cmd set to cmd.
func sameExceptTestCmd(old, updated, cmd string) error {
	var want, got map[string]any
	if _, err := toml.Decode(old, &want); err != nil {
		return err
	}
	if _, err := toml.Decode(updated, &got); err != nil {
		return err
	}
	want["test_cmd"] = cmd
	if !reflect.DeepEqual(want, got) {
		return errors.New("the rewritten file would change more than test_cmd")
	}
	return nil
}
