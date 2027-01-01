package assets

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// piNodeForTypeScript looks up node and checks that it can run TypeScript,
// returning the node path and an environment without ANJIR2_PI_SOCKET_DIR.
// Both node tests skip or fail the same way.
func piNodeForTypeScript(t *testing.T) (string, []string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if errors.Is(err, exec.ErrNotFound) {
		t.Skip("node is not on PATH")
	}
	if err != nil {
		t.Fatalf("look up node: %v", err)
	}
	env := make([]string, 0)
	for _, kv := range testenv.Env(t) {
		if strings.HasPrefix(kv, "ANJIR2_PI_SOCKET_DIR=") {
			continue
		}
		env = append(env, kv)
	}
	probeCtx, cancelProbe := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelProbe()
	probe := exec.CommandContext(probeCtx, node, "-p", "process.features.typescript")
	probe.Env = env
	out, err := probe.CombinedOutput()
	if err != nil {
		t.Fatalf("node -p process.features.typescript: %v: %s", err, out)
	}
	feature := strings.TrimSpace(string(out))
	if feature != "strip" && feature != "transform" {
		t.Skipf("node -p process.features.typescript prints %q, neither strip nor transform", feature)
	}
	return node, env
}

// TestPiReceiverNodeTests runs the receiver's node test suite the way a Pi
// user gets the receiver: from the embedded files, with node's own test runner
// and a limit on the whole run.
func TestPiReceiverNodeTests(t *testing.T) {
	// Reading both files records them with the go test cache, so a changed
	// receiver or test file runs again instead of reusing a cached pass.
	for _, name := range []string{"pi/anjir2-delivery.ts", "pi/anjir2-delivery.test.ts"} {
		if _, err := os.ReadFile(name); err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
	}
	node, env := piNodeForTypeScript(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--test", "pi/anjir2-delivery.test.ts")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node --test pi/anjir2-delivery.test.ts: %v\n%s", err, out)
	}
}
