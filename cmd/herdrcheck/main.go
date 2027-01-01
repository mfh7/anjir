package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

const (
	usageLine = "usage: herdrcheck <path-to-herdr.exe> <path-to-anjir2.exe>"

	setupTimeout     = 45 * time.Second
	workspaceTimeout = 30 * time.Second
)

var herdrEnvToRemove = []string{
	"HERDR_SOCKET_PATH",
	"HERDR_CLIENT_SOCKET_PATH",
	"HERDR_CONFIG_PATH",
	"HERDR_SESSION",
	"HERDR_WORKSPACE",
	"HERDR_TAB",
	"HERDR_PANE",
	"HERDR_PANE_ID",
	"HERDR_TERMINAL",
	"HERDR_STARTUP_CWD",
}

type invocation struct {
	Standin   bool
	HerdrPath string
	AnjirPath string
}

func main() {
	os.Exit(run(os.Args[0], os.Args[1:], os.Stdout))
}

func run(program string, args []string, out io.Writer) int {
	inv, err := parseArgs(program, args)
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	if runtime.GOOS != "windows" {
		fmt.Fprintln(out, "herdrcheck: this check runs only on Windows")
		return 1
	}
	if inv.Standin {
		return runStandin()
	}
	herdrPath, err := filepath.Abs(inv.HerdrPath)
	if err != nil {
		fmt.Fprintf(out, "setup: herdr path: %v\n", err)
		return 1
	}
	anjirPath, err := filepath.Abs(inv.AnjirPath)
	if err != nil {
		fmt.Fprintf(out, "setup: anjir2 path: %v\n", err)
		return 1
	}
	return runCheck(herdrPath, anjirPath, out)
}

// parseArgs names the two executables, or selects the stand-in mode when the
// program was copied to an agent's name.
func parseArgs(program string, args []string) (invocation, error) {
	if isStandinName(program) {
		return invocation{Standin: true}, nil
	}
	if len(args) != 2 {
		return invocation{}, errors.New(usageLine)
	}
	return invocation{HerdrPath: args[0], AnjirPath: args[1]}, nil
}

func isStandinName(program string) bool {
	base := program
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	base = strings.ToLower(base)
	return base == "claude.exe" || base == "claude"
}

func runCheck(herdrPath, anjirPath string, out io.Writer) (code int) {
	root, err := os.MkdirTemp("", "herdrcheck-")
	if err != nil {
		fmt.Fprintf(out, "setup: temporary folder: %v\n", err)
		return 1
	}
	root, err = filepath.Abs(root)
	if err != nil {
		os.RemoveAll(root)
		fmt.Fprintf(out, "setup: temporary folder: %v\n", err)
		return 1
	}
	var srv *serverProc
	paneRoots := map[int]string{}
	defer func() {
		if err := cleanup(root, srv, paneRoots); err != nil {
			fmt.Fprintf(out, "cleanup: %v\n", err)
			code = 1
		}
	}()

	configDir, _, err := prepareEnv(root)
	if err != nil {
		fmt.Fprintf(out, "setup: environment: %v\n", err)
		return 1
	}
	repoDir := filepath.Join(root, "repo")
	repoCtx, cancelRepo := context.WithTimeout(context.Background(), setupTimeout)
	err = createRepo(repoCtx, repoDir)
	cancelRepo()
	if err != nil {
		fmt.Fprintf(out, "setup: repository: %v\n", err)
		return 1
	}
	claudePath := filepath.Join(root, "claude.exe")
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(out, "setup: own executable: %v\n", err)
		return 1
	}
	if err := copyFile(exe, claudePath); err != nil {
		fmt.Fprintf(out, "setup: copy stand-in: %v\n", err)
		return 1
	}
	tmpDir := filepath.Join(root, "tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		fmt.Fprintf(out, "setup: stand-in temp folder: %v\n", err)
		return 1
	}

	srv, err = startServer(herdrPath, root)
	if err != nil {
		fmt.Fprintf(out, "setup: start herdr server: %v\n", err)
		return 1
	}
	readyCtx, cancelReady := context.WithTimeout(context.Background(), serverReadyTimeout)
	err = waitPipe(readyCtx, pipeAddress(configDir), srv)
	cancelReady()
	if err != nil {
		fmt.Fprintf(out, "setup: %v\n", err)
		return 1
	}
	runner := herdr.NewRunner(herdrPath)
	wsCtx, cancelWS := context.WithTimeout(context.Background(), workspaceTimeout)
	anchor, err := createWorkspace(wsCtx, runner, repoDir)
	cancelWS()
	if err != nil {
		fmt.Fprintf(out, "setup: workspace: %v\n", err)
		return 1
	}

	recordPaneRoot(context.Background(), runner, anchor, paneRoots)
	client := herdr.New(runner)
	client.WorkerColumn = anchor
	owned := herdr.NewOwned(client, repoDir, gitx.MainWorktree, nil)
	c := &checker{
		client:     client,
		owned:      owned,
		runner:     runner,
		anchor:     anchor,
		herdrPath:  herdrPath,
		anjirPath:  anjirPath,
		repoDir:    repoDir,
		tmpDir:     tmpDir,
		claudePath: claudePath,
		recordPath: filepath.Join(tmpDir, standinRecordName),
		roots:      paneRoots,
	}
	if f := runChecks(c, out); f != nil {
		fmt.Fprintln(out, f.Error())
		return 1
	}
	return 0
}

// prepareEnv points the XDG directories into root and removes inherited herdr
// endpoints, so the server and every child use only this check's folder.
func prepareEnv(root string) (configDir, stateDir string, err error) {
	configDir = filepath.Join(root, "config")
	stateDir = filepath.Join(root, "state")
	for _, dir := range []string{configDir, stateDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", "", err
		}
	}
	for _, name := range herdrEnvToRemove {
		if err := os.Unsetenv(name); err != nil {
			return "", "", err
		}
	}
	if err := os.Setenv("XDG_CONFIG_HOME", configDir); err != nil {
		return "", "", err
	}
	if err := os.Setenv("XDG_STATE_HOME", stateDir); err != nil {
		return "", "", err
	}
	return configDir, stateDir, nil
}

func createRepo(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# herdrcheck\n"), 0o644); err != nil {
		return err
	}
	steps := [][]string{
		{"-C", dir, "init", "-q"},
		{"-C", dir, "add", "README.md"},
		{"-C", dir, "-c", "user.name=herdrcheck", "-c", "user.email=herdrcheck@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"},
	}
	for _, args := range steps {
		cmd := exec.CommandContext(ctx, "git", args...)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func createWorkspace(ctx context.Context, r herdr.Runner, repoDir string) (string, error) {
	out, err := r.Run(ctx, "workspace", "create", "--cwd", repoDir, "--no-focus")
	if err != nil {
		return "", err
	}
	var reply struct {
		Result struct {
			RootPane struct {
				PaneID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		return "", fmt.Errorf("reply %q: %v", out, err)
	}
	if reply.Result.RootPane.PaneID == "" {
		return "", fmt.Errorf("reply has no root_pane.pane_id: %q", out)
	}
	return reply.Result.RootPane.PaneID, nil
}
