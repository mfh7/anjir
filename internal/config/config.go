// Package config loads and validates .anjir2/project.toml and ~/.config/anjir2/config.toml,
// provides defaults, and handles init.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/mfh7/anjir/v2/assets"
)

// Lane identifies one dispatch lane (harness and model combination).
type Lane struct {
	Harness string `toml:"harness"`
	Model   string `toml:"model"`
	Effort  string `toml:"effort"`
	Actor   string `toml:"actor"`
}

// Actor is a character bound to one model. A workstation (harness) is an
// attribute of an actor, chosen at run time. Workstations is a list of harness
// names (pi, claude, codex, opencode, omp) the actor works in.
type Actor struct {
	Name         string   `toml:"name"`
	Model        string   `toml:"model"`
	Effort       string   `toml:"effort"`
	Workstations []string `toml:"workstations"`
}

// StateDir is the folder of a repository that holds anjir2's per-repository
// state: project.toml, the ledger, the inbox and the logs.
const StateDir = ".anjir2"

// defaultSeatLanguage is the language of the seats when neither the project
// nor the built-in data names one.
const defaultSeatLanguage = "English"

// seatLanguageRE is what a seat language looks like: 1 to 40 letters, spaces
// and hyphens. A newline would submit a line the refresher types into a pane.
var seatLanguageRE = regexp.MustCompile(`^[\p{L} -]{1,40}$`)

// Language is the [language] table: seats is the language every seat writes
// in, user the language the manager answers the user in.
type Language struct {
	Seats string `toml:"seats"`
	User  string `toml:"user"`
}

// Project represents the configuration stored in .anjir2/project.toml.
type Project struct {
	TestCmd      string `toml:"test_cmd"`
	WorktreesDir string `toml:"worktrees_dir"`
	BaseBranch   string `toml:"base_branch"`
	// Remote is the git remote `anjir2 push` pushes the base branch to. Load
	// sets "origin" when the key is absent.
	Remote   string `toml:"remote,omitempty"`
	QuotaCmd string `toml:"quota_cmd"`
	// QuotaAskAll is the top-level quota_ask: the ask line of every model whose
	// [models."<model>"] table sets none. nil means 10; 0 means never ask.
	QuotaAskAll *int `toml:"quota_ask"`
	// NotifyCmd is the command run once per blocked episode of a seat pane, with
	// the message as its last argument (D-75 Q2). Empty, the default, runs nothing.
	NotifyCmd string `toml:"notify_cmd"`
	// StallAfterMinutes is how long a waiting agent may show no activity before
	// the stall guard interrupts it. Load sets 10 when the key is absent.
	StallAfterMinutes int `toml:"stall_after_minutes,omitempty"`
	// KeepPanes leaves the panes of a finished task open so its sessions can
	// be inspected; anjir2 clean closes them. Default false.
	KeepPanes bool `toml:"keep_panes"`
	// SpecTier turns the spec tier on for this repository: only then does a
	// spec-tier run start, and a stored spec-tier task continue or resume.
	// Default false.
	SpecTier bool `toml:"spec_tier,omitempty"`
	// MinFreeDiskGB is the free space, in GiB, that the worktrees dir and TMPDIR
	// must keep: below it anjir2 run refuses a task and the watchdog notices.
	// Load sets 5 when the key is absent; an explicit 0 turns the guard off.
	MinFreeDiskGB int `toml:"min_free_disk_gb,omitempty"`
	// StoppedScratchDays is how many days a stopped task keeps its scratch
	// folder before the watchdog removes it. Load sets 7 when the key is
	// absent; 0 turns the age rule off.
	StoppedScratchDays int `toml:"stopped_scratch_days,omitempty"`
	// MaxScratchGB is the limit, in GiB, on the temporary folders of this
	// repository's tasks: over it the watchdog removes stopped tasks' folders,
	// oldest first. Load sets 20 when the key is absent; 0 turns the size rule
	// off.
	MaxScratchGB int `toml:"max_scratch_gb,omitempty"`
	// WorkerTimeoutMinutes bounds each wait for a worker report. Load sets 30
	// when the key is absent.
	WorkerTimeoutMinutes int `toml:"worker_timeout_minutes,omitempty"`
	// ManagerWakeAfterMinutes bounds the manager idle time after which the
	// watchdog may wake the manager pane of this repository.
	ManagerWakeAfterMinutes int `toml:"manager_wake_after_minutes,omitempty"`
	// ManagerWakeRetries caps the wake attempts of one idle episode.
	ManagerWakeRetries int `toml:"manager_wake_retries,omitempty"`
	// DecideThreshold is the probability a model decider must reach to act.
	// Load sets 0.8 when the key is absent; the range is greater than 0 and at
	// most 1.
	DecideThreshold float64 `toml:"decide_threshold,omitempty"`
	Roster          []Lane  `toml:"roster"`
	// Deciders holds the [[deciders]] array in file order, which is the order
	// of the chain. BuildChain turns it into deciders.
	Deciders []DeciderConfig `toml:"deciders"`
	// Actors holds the [[actors]] array; Project.Actor looks one up by name.
	Actors []Actor `toml:"actors"`
	// Seats holds the [seats.<name>] tables; Project.Seat merges them with the
	// built-in seats, and a name that is not built in defines a new seat.
	Seats map[string]SeatOverride `toml:"seats"`
	// Roles is the [roles] table: it replaces, per key, the seat the built-in
	// data names for a role. Project.Role reads it.
	Roles assets.Roles `toml:"roles"`
	// Models holds the [models."<id>"] tables: the context window of a model,
	// which wins over the built-in table (assets/models.toml).
	Models map[string]ModelOverride `toml:"models"`
	// SeatDefaults is the [seat_defaults] table: it replaces, per key, the
	// built-in default of a seat key that a seat leaves unset.
	SeatDefaults assets.Defaults `toml:"seat_defaults"`
	// RequiredTests is the [required_tests] section: the command and pass line
	// that prove a ticket's required tests ran and passed.
	RequiredTests RequiredTests `toml:"required_tests"`
	// Rules is the [rules.<id>] table: the rules this repository gives its own
	// seats. A locked user rule still wins over a project rule of the same id.
	Rules map[string]ProjectRule `toml:"rules"`
	// Scope is the [scope] section: rules on a task's --scope before a flow
	// starts.
	Scope ScopeConfig `toml:"scope"`
	// Permissions is the [permissions] section: the commands a manager may
	// allow at a permission prompt.
	Permissions PermissionsConfig `toml:"permissions"`
	// Language is the [language] table: seats is the language every seat writes
	// in, user the language the manager answers the user in. Load sets seats to
	// the built-in default when the key is absent.
	Language Language `toml:"language"`
	// Files is the [files] table: the globs that decide what counts as a test
	// file or a source file; a nil key gives the default, an empty list turns it off.
	Files Files `toml:"files"`
	// Defects is the [defects] table: where a defect of anjir2 itself is reported.
	Defects Defects `toml:"defects"`
	// Gate is the [gate] table: the project's gate command, its timeout and
	// whether a push needs it to pass.
	Gate Gate `toml:"gate"`
	// Land is the [land] table: how a verified task reaches the repository.
	// Load sets mode to squash when the key is absent.
	Land Land `toml:"land"`
	// Size is the [size] table: the line limits of a ticket and a package, and
	// the exclude globs neither limit looks at. Load sets 600 and 400 when the
	// keys are absent.
	Size Size `toml:"size"`
	// Env is the [env] table: environment variables every agent pane and test
	// command of the project gets. project.toml is committed, so no secret
	// belongs in the table.
	Env map[string]string `toml:"env"`
}

// Load reads <repoRoot>/.anjir2/project.toml and returns the Project configuration.
// It returns an error if the file is missing or if test_cmd is empty; a blank
// test_cmd (errBlankTestCmd) is reported only when every other check passes.
// WorktreesDir defaults to DefaultWorktreesDir(home, repoRoot), that is
// ~/.anjir2/worktrees/<basename of repoRoot>-<8 hex digits of the resolved root path>.
// An explicit worktrees_dir is used as written, with ~ expanded.
// BaseBranch defaults to "" (caller uses current branch).
func Load(repoRoot string) (Project, error) {
	p, err := load(repoRoot, nil)
	var uke *UnknownKeyError
	if errors.As(err, &uke) {
		return p, fmt.Errorf("%w%s", err, unknownKeySuffix)
	}
	return p, err
}

// LoadForRead is Load for a command that only reads: an unknown table key is
// a warning, not an error, and every other check still runs.
func LoadForRead(repoRoot string) (Project, []string, error) {
	uk := &unknownKeys{}
	p, err := load(repoRoot, uk)
	var retired *retiredKeyError
	if err != nil && !errors.As(err, &retired) {
		return p, nil, err
	}
	warnings := make([]string, len(uk.msgs))
	for i, m := range uk.msgs {
		warnings[i] = m + unknownKeySuffix
	}
	if retired != nil {
		warnings = append(warnings, retired.msg)
	}
	return p, warnings, nil
}

func load(repoRoot string, uk *unknownKeys) (Project, error) {
	var p Project
	configPath := filepath.Join(repoRoot, StateDir, "project.toml")

	// Check if file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return p, fmt.Errorf("config file not found: %s", configPath)
	}

	// Decode the TOML file
	md, err := toml.DecodeFile(configPath, &p)
	if err != nil {
		return p, fmt.Errorf("failed to parse %s: %w", configPath, err)
	}

	// A blank test_cmd is reported after every other check (errBlankTestCmd),
	// so init asks for it only in a file that otherwise loads.
	blankTestCmd := strings.TrimSpace(p.TestCmd) == ""

	// Apply the seat language: the built-in default when absent, 1 to 40
	// letters, spaces and hyphens otherwise.
	switch {
	case !md.IsDefined("language", "seats"):
		p.Language.Seats = builtinData().Language.Seats
		if p.Language.Seats == "" {
			p.Language.Seats = defaultSeatLanguage
		}
	case !seatLanguageRE.MatchString(p.Language.Seats):
		return p, fmt.Errorf("language.seats in %s must be 1 to 40 letters, spaces and hyphens, got %q", configPath, p.Language.Seats)
	}

	// The user language is optional; when set it is checked like a seat language.
	if p.Language.User != "" && !seatLanguageRE.MatchString(p.Language.User) {
		return p, fmt.Errorf("language.user in %s must be 1 to 40 letters, spaces and hyphens, got %q", configPath, p.Language.User)
	}

	if err := applyDefects(&p, md, configPath); err != nil {
		return p, err
	}

	if err := checkRequiredTests(p, md); err != nil {
		return p, err
	}
	if err := checkFiles(&p, md); err != nil {
		return p, err
	}

	// Apply defaults for WorktreesDir if not set
	if p.WorktreesDir == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return p, fmt.Errorf("failed to get home directory: %w", err)
		}
		p.WorktreesDir = DefaultWorktreesDir(homeDir, repoRoot)
	} else {
		// Expand ~ in WorktreesDir and use the OS separators.
		p.WorktreesDir = filepath.FromSlash(expandTilde(p.WorktreesDir))
	}

	// Apply the remote `anjir2 push` uses: origin when absent.
	if p.Remote == "" {
		p.Remote = "origin"
	}

	// Apply the stall guard bound: 10 minutes when absent, 1 to 240 otherwise.
	// An explicit 0 is an error, not "absent": md tells the two apart.
	switch {
	case !md.IsDefined("stall_after_minutes"):
		p.StallAfterMinutes = 10
	case p.StallAfterMinutes < 1 || p.StallAfterMinutes > 240:
		return p, fmt.Errorf("stall_after_minutes must be between 1 and 240, got %d", p.StallAfterMinutes)
	}

	// Apply the worker report bound: 30 minutes when absent, 1 to 240
	// otherwise. An explicit 0 is an error, not "absent".
	switch {
	case !md.IsDefined("worker_timeout_minutes"):
		p.WorkerTimeoutMinutes = 30
	case p.WorkerTimeoutMinutes < 1 || p.WorkerTimeoutMinutes > 240:
		return p, fmt.Errorf("worker_timeout_minutes must be between 1 and 240, got %d", p.WorkerTimeoutMinutes)
	}

	// Apply the free disk floor: 5 GiB when absent, 0 to 1000 otherwise. An
	// explicit 0 is the off switch, so it is not "absent".
	switch {
	case !md.IsDefined("min_free_disk_gb"):
		p.MinFreeDiskGB = 5
	case p.MinFreeDiskGB < 0 || p.MinFreeDiskGB > 1000:
		return p, fmt.Errorf("min_free_disk_gb must be between 0 and 1000, got %d", p.MinFreeDiskGB)
	}
	if err := checkStoppedScratchDays(&p, md); err != nil {
		return p, err
	}
	if err := checkMaxScratchGB(&p, md); err != nil {
		return p, err
	}

	// The manager wake threshold: an explicit 0 is a mistake, not "absent" and
	// not "off" — the wake rule's off switches are `anjir2 set watchdog off`
	// and running no watchdog.
	switch {
	case !md.IsDefined("manager_wake_after_minutes"):
		p.ManagerWakeAfterMinutes = 20
	case p.ManagerWakeAfterMinutes < 5 || p.ManagerWakeAfterMinutes > 720:
		return p, fmt.Errorf("manager_wake_after_minutes must be between 5 and 720, got %d", p.ManagerWakeAfterMinutes)
	}

	// The manager wake attempts: an explicit 0 is legal and means never type
	// the wake line; the reader, the board line and the exhausted escalate
	// stand.
	switch {
	case !md.IsDefined("manager_wake_retries"):
		p.ManagerWakeRetries = 2
	case p.ManagerWakeRetries < 0 || p.ManagerWakeRetries > 5:
		return p, fmt.Errorf("manager_wake_retries must be between 0 and 5, got %d", p.ManagerWakeRetries)
	}

	if err := checkRoles(p, md, configPath, uk); err != nil {
		return p, err
	}
	if err := checkSeats(p, md, configPath, repoRoot, uk); err != nil {
		return p, err
	}
	if err := checkScope(&p, md, configPath, uk); err != nil {
		return p, err
	}
	if err := checkPermissions(&p, md, configPath, uk); err != nil {
		return p, err
	}
	if err := checkGate(&p, md, configPath, uk); err != nil {
		return p, err
	}
	if err := checkLand(&p, md, configPath, uk); err != nil {
		return p, err
	}
	if err := checkSize(&p, md, configPath, uk); err != nil {
		return p, err
	}
	if err := checkEnv(p, md, configPath); err != nil {
		return p, err
	}

	if err := checkQuotaAskAll(p, configPath); err != nil {
		return p, err
	}
	if err := checkModels(p, md, configPath, uk); err != nil {
		return p, err
	}

	if err := checkActors(p, configPath); err != nil {
		return p, err
	}

	// Apply the decision threshold: 0.8 when absent, greater than 0 and at most
	// 1 otherwise. An explicit 0 is an error, not "absent". The positive form
	// of the range test also rejects NaN, which defeats both comparisons.
	switch {
	case !md.IsDefined("decide_threshold"):
		p.DecideThreshold = defaultDecideThreshold
	case !(p.DecideThreshold > 0 && p.DecideThreshold <= 1):
		return p, fmt.Errorf("decide_threshold must be greater than 0 and at most 1, got %v", p.DecideThreshold)
	}

	if err := applyDeciderDefaults(&p, configPath); err != nil {
		return p, err
	}

	// Before the retired key, which LoadForRead turns into a warning.
	if blankTestCmd {
		return p, fmt.Errorf("%w: set test_cmd in %s", errBlankTestCmd, configPath)
	}

	if md.IsDefined("quota_threshold") {
		return p, &retiredKeyError{msg: retiredQuotaThreshold(configPath)}
	}

	return p, nil
}

// retiredQuotaThreshold is the message an old quota_threshold key gets: the key
// is retired, and the ask line of a model now decides (D-661).
func retiredQuotaThreshold(path string) string {
	return fmt.Sprintf("quota_threshold in %s is retired: a lane is skipped at 0 percent left and asks the user under its [models.\"<model>\"] quota_ask line (default 10); remove the key", path)
}

// retiredKeyError is a project.toml key this version retired: Load refuses it,
// LoadForRead reports it as a warning.
type retiredKeyError struct{ msg string }

func (e *retiredKeyError) Error() string { return e.msg }

// DetectTestCmd detects the test command of a repository by its marker files,
// in this order:
//   - "go test ./..." if go.mod exists
//   - for package.json (detectNode): its test script, or its typecheck, lint
//     and build scripts chained, through the package manager of its lock file
//   - "cargo test" if Cargo.toml exists
//   - "make test" if Makefile has a test: target
//   - "pytest" if pyproject.toml, pytest.ini, or tests/ with *.py exists
//   - Maven, Gradle, .NET, Composer, Rake, Swift, Deno (detectMore)
//   - "" if no test command can be detected
func DetectTestCmd(repoRoot string) string {
	// Check for go.mod
	if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err == nil {
		return "go test ./..."
	}

	if cmd := detectNode(repoRoot); cmd != "" {
		return cmd
	}

	// Check for Cargo.toml
	if _, err := os.Stat(filepath.Join(repoRoot, "Cargo.toml")); err == nil {
		return "cargo test"
	}

	// A Makefile test target is the repo author's explicit choice; it beats guesses below.
	makefilePath := filepath.Join(repoRoot, "Makefile")
	if _, err := os.Stat(makefilePath); err == nil {
		if hasTestTarget(makefilePath) {
			return "make test"
		}
	}

	// Check for Python test frameworks
	if _, err := os.Stat(filepath.Join(repoRoot, "pyproject.toml")); err == nil {
		return "pytest"
	}
	if _, err := os.Stat(filepath.Join(repoRoot, "pytest.ini")); err == nil {
		return "pytest"
	}
	if hasPythonTests(repoRoot) {
		return "pytest"
	}

	return detectMore(repoRoot)
}

// testCmdPrompt is init's question for the test command.
const testCmdPrompt = "Enter test command (e.g., 'go test ./...', 'npm test', 'pytest'): "

// maxTestCmdAsks is how many times init asks for the test command before it
// gives up on blank answers.
const maxTestCmdAsks = 3

// Init writes .anjir2/project.toml if it doesn't exist (never overwrites existing config).
// It uses DetectTestCmd to find the test command, and asks via the ask function
// when the detected test command is empty, again after a blank answer (at most
// maxTestCmdAsks times).
// Returns the existing Project if the file already exists, or the newly created one.
func Init(repoRoot string, ask func(prompt string) (string, error)) (Project, error) {
	return InitWith(repoRoot, "", ask)
}

// InitWith is Init with a test command the caller chose: a non-blank testCmd
// is written in place of the detected one. An existing file is kept: a blank
// testCmd returns it as Init does (loadOrAsk); a non-blank one, chosen for a
// new file, fails with errWrittenWhileAsking, so the choice is never dropped
// silently.
func InitWith(repoRoot, testCmd string, ask func(prompt string) (string, error)) (Project, error) {
	configPath := filepath.Join(repoRoot, StateDir, "project.toml")

	// Check if file already exists
	if _, err := os.Stat(configPath); err == nil {
		if strings.TrimSpace(testCmd) != "" {
			return Project{}, errWrittenWhileAsking(configPath)
		}
		return loadOrAsk(repoRoot, configPath, ask)
	}

	if testCmd = strings.TrimSpace(testCmd); testCmd == "" {
		testCmd = DetectTestCmd(repoRoot)
	}
	// A template is never written: init asks for the command instead and
	// names the template in its question.
	prompt := testCmdPrompt
	if HasPlaceholder(testCmd) {
		prompt = fmt.Sprintf("Template: %s; replace its <...> placeholders. %s", testCmd, testCmdPrompt)
		testCmd = ""
	}

	// If no test command detected, ask the user
	if testCmd == "" {
		var err error
		if testCmd, err = askTestCmd(ask, prompt, configPath); err != nil {
			return Project{}, err
		}
	}

	// Create the state directory only now, so an init that ends while asking
	// leaves no empty directory behind.
	anjirDir := filepath.Join(repoRoot, StateDir)
	if err := os.MkdirAll(anjirDir, 0755); err != nil {
		return Project{}, fmt.Errorf("failed to create %s directory: %w", StateDir, err)
	}

	// Create Project with defaults
	p := Project{
		TestCmd: testCmd,
	}

	// Write the config file. O_EXCL keeps a file another init wrote while this
	// one was asking: it is never truncated.
	f, err := os.OpenFile(configPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if errors.Is(err, os.ErrExist) {
		return Project{}, errWrittenWhileAsking(configPath)
	}
	if err != nil {
		return Project{}, fmt.Errorf("failed to create config file: %w", err)
	}
	defer f.Close()

	// Encode only the keys Init decides. Writing the optional keys with their zero
	// values would turn "absent" into an explicit 0, which Load refuses for
	// stall_after_minutes and worker_timeout_minutes.
	initial := struct {
		TestCmd      string `toml:"test_cmd"`
		WorktreesDir string `toml:"worktrees_dir"`
		BaseBranch   string `toml:"base_branch"`
	}{p.TestCmd, p.WorktreesDir, p.BaseBranch}
	encoder := toml.NewEncoder(f)
	if err := encoder.Encode(initial); err != nil {
		return Project{}, fmt.Errorf("failed to write config: %w", err)
	}

	return p, nil
}

// errWrittenWhileAsking reports a project.toml that appeared while init was
// asking for its test command; the file is kept and nothing is written.
func errWrittenWhileAsking(path string) error {
	return fmt.Errorf("%s was written while init was asking, perhaps by another anjir2 init; it is kept and this run wrote nothing", path)
}

// expandTilde expands ~ to the user's home directory.
func expandTilde(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return path // Return as-is if we can't get home dir
	}

	return strings.Replace(path, "~", homeDir, 1)
}

// hasTestTarget checks if a Makefile contains a test target.
func hasTestTarget(makefilePath string) bool {
	data, err := os.ReadFile(makefilePath)
	if err != nil {
		return false
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "test:") {
			return true
		}
	}
	return false
}

// hasPythonTests checks if tests/ directory contains Python files.
func hasPythonTests(repoRoot string) bool {
	testsDir := filepath.Join(repoRoot, "tests")
	info, err := os.Stat(testsDir)
	if err != nil || !info.IsDir() {
		return false
	}

	pyFiles, err := filepath.Glob(filepath.Join(testsDir, "*.py"))
	return err == nil && len(pyFiles) > 0
}
