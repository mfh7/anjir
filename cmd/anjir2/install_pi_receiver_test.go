package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/internal/install"
)

// answerPiReceiverDeclinesPlugins declines the two pi plugin offers and answers
// y to the receiver.
const answerPiReceiverDeclinesPlugins = "n\nn\ny\n"

// installPi runs anjir2 install pi with the given answers and returns stdout.
func installPi(t *testing.T, answers string) (string, error) {
	t.Helper()
	installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, answers) }
	t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })
	var cmdErr error
	stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"pi"}) })
	return stdout, cmdErr
}

// TestInstallPiReceiverOffer: install pi answered y writes the embedded
// receiver under <home>/.pi/agent/extensions and names the profile before the
// question. An inherited PI_CODING_AGENT_DIR is warned about and never
// followed.
func TestInstallPiReceiverOffer(t *testing.T) {
	t.Run("writes on yes", func(t *testing.T) {
		home := isolatePlugin(t)
		t.Setenv("PI_CODING_AGENT_DIR", "")
		stdout, err := installPi(t, answerPiReceiverDeclinesPlugins)
		if err != nil {
			t.Fatalf("cmdInstall: %v", err)
		}
		ext := filepath.Join(home, ".pi", "agent", "extensions", "anjir2-delivery.ts")
		got, err := os.ReadFile(ext)
		if err != nil {
			t.Fatalf("read the receiver: %v", err)
		}
		if !bytes.Equal(got, assets.PiReceiver) {
			t.Errorf("receiver bytes differ from the embedded one (%d vs %d bytes)", len(got), len(assets.PiReceiver))
		}
		profile := "Pi profile: " + install.ShellPath(filepath.Join(home, ".pi", "agent")) + " (default)"
		pi, q := strings.Index(stdout, profile), strings.Index(stdout, "anjir2 can set up direct delivery to your Pi sessions:\n\n  1. Direct delivery\n")
		if pi < 0 || q < 0 {
			t.Fatalf("stdout lacks the profile line (%d) or the question (%d):\n%s", pi, q, stdout)
		}
		if pi > q {
			t.Errorf("the profile line comes after the question:\n%s", stdout)
		}
		if !strings.Contains(stdout, "receiver: pi anjir2-delivery: added to "+install.ShellPath(ext)) {
			t.Errorf("stdout does not name the write:\n%s", stdout)
		}
	})

	t.Run("inherited agent dir is warned about", func(t *testing.T) {
		home := isolatePlugin(t)
		other := filepath.Join(t.TempDir(), "other")
		t.Setenv("PI_CODING_AGENT_DIR", other)
		stdout, err := installPi(t, answerPiReceiverDeclinesPlugins)
		if err != nil {
			t.Fatalf("cmdInstall: %v", err)
		}
		target := filepath.Join(home, ".pi", "agent")
		warning := fmt.Sprintf("warning: this shell has PI_CODING_AGENT_DIR=%s; install targets %s. Start each Pi seat session with: PI_CODING_AGENT_DIR=%s pi\n",
			install.ShellPath(other), install.ShellPath(target), install.ShellPath(target))
		if !strings.Contains(stdout, warning) {
			t.Errorf("stdout lacks the warning %q:\n%s", warning, stdout)
		}
		got, err := os.ReadFile(filepath.Join(target, "extensions", "anjir2-delivery.ts"))
		if err != nil {
			t.Fatalf("read the receiver under the install target: %v", err)
		}
		if !bytes.Equal(got, assets.PiReceiver) {
			t.Errorf("receiver bytes differ from the embedded one (%d vs %d bytes)", len(got), len(assets.PiReceiver))
		}
		if _, err := os.Lstat(other); !os.IsNotExist(err) {
			t.Errorf("install followed PI_CODING_AGENT_DIR and wrote %s: %v", other, err)
		}
	})
}
