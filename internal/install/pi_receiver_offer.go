package install

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/internal/deliver"
)

// piReceiverFile is the name of the delivery receiver in the Pi extensions
// folder. Pi loads every file of <pi target>/extensions/ by itself, so no
// settings file names it and this offer reads and writes none.
const piReceiverFile = "anjir2-delivery.ts"

// piTarget is the Pi profile install writes into: the same folder as the
// Config of the "pi" row of targets.
func piTarget(d Dirs) string {
	return filepath.Join(d.Home, ".pi", "agent")
}

// piReceiverPath is the receiver file of the Pi profile d names.
func piReceiverPath(d Dirs) string {
	return filepath.Join(piTarget(d), "extensions", piReceiverFile)
}

// plansPiStep reports whether install plans a Pi step: pi is named, or nothing
// is named and the target folder is there.
func plansPiStep(names []string, target string) bool {
	if len(names) > 0 {
		for _, n := range names {
			if n == "pi" {
				return true
			}
		}
		return false
	}
	return isDir(target)
}

// piSocketDir is the directory the receiver listens in, by the sender's rule:
// the environment when it is set, <home>/.anjir2/pi otherwise.
func piSocketDir(d Dirs) string {
	if dir := os.Getenv(deliver.PiDirEnv); dir != "" {
		return dir
	}
	return filepath.Join(d.Home, ".anjir2", "pi")
}

// OfferPiReceiver is the delivery receiver step of install. It offers to write
// the embedded receiver into the Pi profile's extensions folder, and writes
// nothing unless the user answers y to that question at a terminal. There is
// no flag, environment variable or ledger key that answers yes for the user.
//
// in is the same reader the plugin and hook steps used, so an answer typed
// ahead is not lost.
func OfferPiReceiver(d Dirs, o Options, in *bufio.Reader, terminal bool, out io.Writer) {
	target := piTarget(d)
	if o.Dest != "" || !plansPiStep(o.Names, target) {
		return
	}
	fmt.Fprintf(out, "Pi profile: %s (default)\n", ShellPath(target))
	if d.InheritedAgentDir != "" && filepath.Clean(d.InheritedAgentDir) != filepath.Clean(target) {
		fmt.Fprintf(out, "warning: this shell has PI_CODING_AGENT_DIR=%s; install targets %s. Start each Pi seat session with: PI_CODING_AGENT_DIR=%s pi\n",
			ShellPath(d.InheritedAgentDir), ShellPath(target), ShellPath(target))
	}

	ext := piReceiverPath(d)
	shown := ShellPath(ext)
	present, readErr := os.ReadFile(ext)
	replace := false
	switch {
	case readErr == nil && bytes.Equal(present, assets.PiReceiver):
		fmt.Fprintf(out, "receiver: pi anjir2-delivery: already in %s: skipped\n", shown)
		return
	case readErr == nil:
		replace = true
	case !errors.Is(readErr, fs.ErrNotExist):
		notAdded(out, readErr.Error())
		return
	}

	// The user sees what a y writes, so a dry run and a run without a terminal
	// print the same line as a run that asks.
	sum := sha256.Sum256(assets.PiReceiver)
	fmt.Fprintf(out, "receiver: pi anjir2-delivery: this file is written to %s: %d bytes, sha256 %s\n",
		shown, len(assets.PiReceiver), hex.EncodeToString(sum[:]))
	switch {
	case o.DryRun:
		notAddedLater(out, "dry-run")
		return
	case !terminal:
		notAddedLater(out, "not a terminal")
		return
	}

	if replace {
		fmt.Fprintf(out, "receiver: pi anjir2-delivery: the file in %s differs from this anjir2's\n", shown)
		fmt.Fprint(out, "Replace the anjir2 message receiver in your Pi profile with this anjir2's version? Yes: the file is replaced. No: the receiver you have now stays as it is. [y/N] ")
	} else {
		fmt.Fprintf(out, "receiver: pi anjir2-delivery: Pi loads it in every session; it listens on a private socket under %s\n", ShellPath(piSocketDir(d)))
		fmt.Fprint(out, offerText("anjir2 can set up direct delivery to your Pi sessions:", []offerItem{{
			name: "Direct delivery",
			yes:  "a message shows up in the Pi session at once.",
			no:   "a message is saved as a file and one line pointing to it is typed into the session.",
		}}, "", "Set it up? [y/N] "))
	}
	line, err := in.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	switch {
	case err != nil:
		// A read error or EOF is no answer, even after "y" without a newline.
		fmt.Fprintln(out)
		notAdded(out, "no answer")
	case ans == "y" || ans == "yes":
		if err := writePiReceiver(ext); err != nil {
			notAdded(out, err.Error())
			return
		}
		if replace {
			fmt.Fprintf(out, "receiver: pi anjir2-delivery: replaced in %s\n", shown)
			return
		}
		fmt.Fprintf(out, "receiver: pi anjir2-delivery: added to %s\n", shown)
	case ans == "":
		notAdded(out, "no answer")
	default:
		notAdded(out, "answered no")
	}
}

// writePiReceiver creates the extensions folder when it is missing and writes
// the embedded receiver there: a temp file in the same folder, an fsync and a
// rename, mode 0644. A crash leaves the old file or the new one.
func writePiReceiver(ext string) error {
	if err := makeDirs(filepath.Dir(ext)); err != nil {
		return err
	}
	return writeSettingsFile(ext, assets.PiReceiver, 0o644)
}

// notAdded is the line of a run that asked and wrote nothing.
func notAdded(out io.Writer, reason string) {
	fmt.Fprintf(out, "receiver: pi anjir2-delivery: not added (%s)\n", reason)
}

// notAddedLater is the line of a run that did not ask: it names the terminal
// command that does.
func notAddedLater(out io.Writer, reason string) {
	fmt.Fprintf(out, "receiver: pi anjir2-delivery: not added (%s); to add it run `anjir2 install pi` in a terminal and answer y\n", reason)
}
