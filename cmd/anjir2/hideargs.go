package main

import (
	"encoding/json"
	"os"
)

// hiddenArgsEnv carries the real arguments of a run to the process that
// replaces it. See hideRunArgs.
const hiddenArgsEnv = "ANJIR_HIDDEN_ARGS"

// hiddenCommands are the commands whose real arguments are too valuable to a
// process-name match: run carries the whole task text, resume carries the task
// id. Both are replaced by their name only; the arguments travel in the
// environment (see hideRunArgs).
var hiddenCommands = map[string]bool{"run": true, "resume": true}

// hideRunArgs replaces the process, same pid, by one whose command line is only
// "anjir2 run" (or "anjir2 resume"); the real arguments travel in the
// environment. A run's command line otherwise holds the whole task text, and a
// reviewer or worker that cleans up with pkill -f vite (or tally, or pnpm)
// kills the orchestrator whose task text mentions those words: it happened in
// three benchmark runs, in spite of a rule in every prompt, because the free
// models copy a command template faithfully and ignore prose rules. execSelf
// does not return when it works; an error leaves the process running as it was.
func hideRunArgs(args []string, exe string, environ []string, execSelf func(exe string, argv, env []string) error) error {
	if len(args) < 2 || !hiddenCommands[args[0]] {
		return nil
	}
	env := append(append([]string(nil), environ...), hiddenArgsEnv+"="+encodeArgs(args))
	return execSelf(exe, []string{"anjir2", args[0]}, env)
}

// restoreHiddenArgs returns the arguments stored by hideRunArgs when the
// environment holds them, else args unchanged. The variable is removed so that
// the agents started later do not inherit it.
func restoreHiddenArgs(args []string) ([]string, bool) {
	v := os.Getenv(hiddenArgsEnv)
	if v == "" {
		return args, false
	}
	os.Unsetenv(hiddenArgsEnv)
	if dec, err := decodeArgs(v); err == nil {
		return dec, true
	}
	return args, false
}

func encodeArgs(args []string) string {
	b, _ := json.Marshal(args) // a []string always marshals
	return string(b)
}

func decodeArgs(s string) ([]string, error) {
	var args []string
	err := json.Unmarshal([]byte(s), &args)
	return args, err
}
