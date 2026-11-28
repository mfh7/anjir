package app

import (
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// preToolUseEditReason is the reason the manager seat gets back when it tries
// to edit a file of the repository or of one of its worktrees itself.
const preToolUseEditReason = `anjir2: the manager seat writes no code; start the change with anjir2 run "<task>"`

// editPathKeys maps each file-editing tool of Claude Code to the key of its
// tool_input that names the file.
var editPathKeys = map[string]string{
	"Edit":         "file_path",
	"Write":        "file_path",
	"MultiEdit":    "file_path",
	"NotebookEdit": "notebook_path",
}

// worktreeListTimeout bounds the git call that lists the repository's
// worktrees, so a hung git never holds a tool call for long.
const worktreeListTimeout = 5 * time.Second

// editTarget returns the file a file-editing tool call names and true, or
// false when the tool is not one of editPathKeys. A missing or unreadable
// path is "" with true: the caller lets such a call through.
func editTarget(in preToolUseInput) (string, bool) {
	key, ok := editPathKeys[in.ToolName]
	if !ok {
		return "", false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(in.ToolInput, &fields) != nil {
		return "", true
	}
	var path string
	if json.Unmarshal(fields[key], &path) != nil {
		return "", true
	}
	return path, true
}

// managerEditDecision denies a file edit of the manager seat whose target lies
// inside the repository or one of its git worktrees. Every other seat, a
// target outside them, and every error print nothing.
func managerEditDecision(ctx context.Context, repo, target string, resolve func() string, stdout io.Writer) error {
	if target == "" {
		return nil
	}
	seat, err := preToolUseSeat(repo, resolve)
	if err != nil || seat != "manager" {
		return err
	}
	roots, err := repoWorktrees(ctx, repo)
	if err != nil {
		return nil
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(repo, target)
	}
	if !insideAny(realPath(target), roots) {
		return nil
	}
	decision, err := denyJSON(preToolUseEditReason)
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, decision)
	return err
}

// repoWorktrees is the repository root and every worktree git lists for it,
// each with its symlinks resolved.
func repoWorktrees(ctx context.Context, repo string) ([]string, error) {
	callCtx, cancel := context.WithTimeout(ctx, worktreeListTimeout)
	defer cancel()
	out, err := exec.CommandContext(callCtx, "git", "-C", repo, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, err
	}
	roots := []string{realPath(repo)}
	for _, line := range strings.Split(string(out), "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			roots = append(roots, realPath(path))
		}
	}
	return roots, nil
}

// realPath is p made clean with the symlinks of its longest existing prefix
// resolved, so a file that does not exist yet compares like its folder.
func realPath(p string) string {
	p = filepath.Clean(p)
	rest := ""
	for {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(p, rest)
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
}

// insideAny reports whether path is one of roots or lies under one of them.
func insideAny(path string, roots []string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
