package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

const (
	// watchdogSettingKey is the setting that decides whether a run starts a
	// watchdog by itself: on (the default), dry-run or off.
	watchdogSettingKey = "watchdog"
	// watchdogModeKey is the setting the watchdog writes about itself at
	// start, so the board can show that it is a dry-run one.
	watchdogModeKey = "watchdog.mode"
	// watchdogStartClaimKey is the short-lived claim that keeps two runs
	// starting together from starting two watchdogs.
	watchdogStartClaimKey = "watchdog.starting"
	// watchdogStartClaimTTL is how long that claim survives a crashed starter.
	watchdogStartClaimTTL = 30 * time.Second
	// handoffPoll is how often the starter looks for the child's lock or
	// heartbeat while the start claim is held.
	handoffPoll = 5 * time.Millisecond
	// watchdogLogDir is where the detached watchdog's log lives, under the
	// user's home: never inside the repository, which must stay clean.
	watchdogLogDir = ".anjir2/logs"
)

// Starter starts the detached watchdog process. The real starter execs the
// binary; tests inject a fake that records what it was asked to start.
type Starter interface {
	Start(StartSpec) error
}

// StartSpec is one watchdog start: the argv, the working directory, the
// environment and the log file that keeps the process's output.
type StartSpec struct {
	Argv []string
	Dir  string
	Env  []string
	Log  string
}

// ExecStarter is the real starter: os/exec, detached from the run's terminal
// and session, with its output in the log file. It does not wait for the
// process; a goroutine reaps it, so no zombie is left while the run lives.
type ExecStarter struct{}

// Start starts the process of spec.
func (ExecStarter) Start(spec StartSpec) error {
	if err := guardProcessStart(); err != nil {
		return err
	}
	cmd, log, err := startCommand(spec)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		log.Close()
		return fmt.Errorf("start watchdog: %w", err)
	}
	go func() {
		_ = cmd.Wait()
		_ = log.Close()
	}()
	return nil
}

// startCommand builds the detached command of spec and opens its log: its own
// session, no stdin, both output streams into the log, the repository as the
// working directory and the run's environment. It starts nothing, so a test
// can check the construction without launching a process.
func startCommand(spec StartSpec) (*exec.Cmd, *os.File, error) {
	if len(spec.Argv) == 0 {
		return nil, nil, fmt.Errorf("watchdog: no command to start")
	}
	if err := os.MkdirAll(filepath.Dir(spec.Log), 0o755); err != nil {
		return nil, nil, fmt.Errorf("watchdog log directory: %w", err)
	}
	log, err := os.OpenFile(spec.Log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("watchdog log: %w", err)
	}
	cmd := exec.Command(spec.Argv[0], spec.Argv[1:]...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdout = log
	cmd.Stderr = log
	// Stdin stays nil, which is /dev/null: the child can never wait for the
	// terminal the run owns.
	cmd.Stdin = nil
	cmd.SysProcAttr = detachedAttr()
	return cmd, log, nil
}

// startInput is everything the start decision reads.
type startInput struct {
	// noFlag is --no-watchdog.
	noFlag bool
	// pane is HERDR_PANE_ID: empty means the run is not inside herdr, so
	// there is nothing to watch.
	pane string
	// mode is the parsed watchdog setting.
	mode string
	// state is the watchdog as the ledger describes it.
	state watchdogstate.WatchdogState
}

// decideStart returns the mode to start in, or "" when nothing is started.
// Every check is written as the negation of the accepted case, so an unknown
// value fails closed to starting nothing.
//
// "A watchdog is running" is the lock claim held by a live process, never a
// fresh heartbeat: a stopped or killed watchdog leaves its last heartbeat
// behind, and a clean stop now clears it. A heartbeat alone therefore starts a
// watchdog; the lock of the previous ticket makes a second one exit harmlessly
// if that reading is wrong.
func decideStart(in startInput) string {
	if in.noFlag || in.pane == "" {
		return ""
	}
	switch in.mode {
	case watchdog.ModeOn, watchdog.ModeDryRun:
	default:
		return ""
	}
	if in.state.Running() {
		return ""
	}
	return in.mode
}

// ensureWatchdog starts a detached watchdog before the flow starts, unless the
// setting watchdog is off, the flag --no-watchdog was given, the run is not
// inside herdr, or a watchdog is already running. A failure to start never
// fails the run: it prints one line.
func (a *App) ensureWatchdog(l *ledger.Ledger, repo, exe string, stall time.Duration) {
	mode, err := a.watchdogMode(l)
	if err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: watchdog: %v\n", err)
	}
	in := startInput{
		noFlag: a.opts.NoWatchdog,
		pane:   os.Getenv("HERDR_PANE_ID"),
		mode:   mode,
		state:  a.readWatchdog(l, stall),
	}
	start := decideStart(in)
	if start == "" {
		return
	}
	owner := fmt.Sprintf("%d:%s", os.Getpid(), loop.RandomToken())
	won, err := l.Claim(watchdogStartClaimKey, owner, watchdogStartClaimTTL)
	if err != nil || !won {
		return
	}
	// The claim is released only after the child took over (startHandoff):
	// releasing it when Start returns would let a second run, which cannot see
	// the child yet, start one more.
	defer func() { _, _ = l.ReleaseClaim(watchdogStartClaimKey, owner) }()
	// Another run may have started one between the read and the claim.
	if a.readWatchdog(l, stall).Running() {
		return
	}
	spec, err := watchdogStartSpec(exe, repo, start, os.Environ())
	if err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: watchdog: %v\n", err)
		return
	}
	if err := a.startAndHandOff(l, spec, stall); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: watchdog: %v\n", err)
	}
}

// startAndHandOff starts the watchdog and then waits, still holding the start
// claim, until the child has taken over: it holds watchdog.lock or has written
// a heartbeat. That wait closes the gap between Start returning and the child
// being visible, so a second run in that gap does not start a second watchdog.
// The wait is bounded by the handoff bound, which is the claim's own TTL, so a
// child that never appears delays other runs for at most that long.
func (a *App) startAndHandOff(l *ledger.Ledger, spec StartSpec, stall time.Duration) error {
	if err := a.starter().Start(spec); err != nil {
		return err
	}
	deadline := time.Now().Add(a.handoff())
	for {
		if a.readWatchdog(l, stall).Running() {
			return nil
		}
		if !time.Now().Before(deadline) {
			return nil
		}
		time.Sleep(handoffPoll)
	}
}

// readWatchdog reads the watchdog state with the injected liveness check, so a
// test can model a dead lock owner without depending on a real pid.
func (a *App) readWatchdog(l *ledger.Ledger, stall time.Duration) watchdogstate.WatchdogState {
	return watchdogstate.ReadWatchdogAlive(l, time.Now(), stall, a.opts.Alive)
}

// handoff is how long the start claim is held while the child takes over.
func (a *App) handoff() time.Duration {
	if a.opts.Handoff > 0 {
		return a.opts.Handoff
	}
	return watchdogStartClaimTTL
}

// watchdogMode reads the watchdog setting. A value that is none of the three
// fails closed to off, with the error that names them.
func (a *App) watchdogMode(l *ledger.Ledger) (string, error) {
	value, ok, err := l.Setting(watchdogSettingKey)
	if err != nil {
		return watchdog.ModeOff, err
	}
	if !ok {
		return watchdog.ModeOn, nil
	}
	return watchdog.ParseMode(value)
}

// starter is the injected starter, or the real one.
func (a *App) starter() Starter {
	if a.opts.Starter != nil {
		return a.opts.Starter
	}
	return ExecStarter{}
}

// watchdogStartSpec is the command of the detached watchdog: the same binary,
// the watchdog command, the repository passed the way the board takes it, and
// --dry-run when the setting says so.
func watchdogStartSpec(exe, repo, mode string, env []string) (StartSpec, error) {
	log, err := watchdogLogPath(repo)
	if err != nil {
		return StartSpec{}, err
	}
	argv := []string{exe, "watchdog", "--repo", repo}
	if mode == watchdog.ModeDryRun {
		argv = append(argv, "--dry-run")
	}
	return StartSpec{Argv: argv, Dir: repo, Env: env, Log: log}, nil
}

// watchdogLogPath is the log file of the detached watchdog: under the user's
// home, never inside the repository, and stable for one repository.
func watchdogLogPath(repo string) (string, error) {
	if abs, err := filepath.Abs(repo); err == nil {
		repo = abs
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("watchdog log: %w", err)
	}
	if home == "" {
		return "", fmt.Errorf("watchdog log: no home directory")
	}
	sum := sha256.Sum256([]byte(repo))
	log := filepath.Join(home, watchdogLogDir, "watchdog-"+hex.EncodeToString(sum[:])[:12]+".log")
	if rel, err := filepath.Rel(repo, log); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("watchdog log %s is inside the repository", log)
	}
	return log, nil
}
