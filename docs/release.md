# Release Process

## Prerequisites

- Go 1.27 or later (see `go.mod`)
- goreleaser installed
- `GITHUB_TOKEN` with push access to `mfh7/anjir`, the public repository of the release

## Steps

**1. CHANGELOG entry (manager seat, by ticket)**  
Write a CHANGELOG entry for the milestone in a ticket.

**2. Verify tests and builds (manager seat)**  
```bash
gofmt -l .    # should print nothing
go vet ./...
go test ./...
scripts/cross-build.sh /tmp/test-build 0.0.0-test
(repo=$PWD; cd /tmp && "$repo/scripts/install_test.sh")    # refuses to run from the repository root
scripts/notices.sh --check
```

**3. Create local annotated tag (manager seat)**  
On `main`: `git tag -a vX.Y.Z -m "Release vX.Y.Z"`

**4. Push main and the tag (maintainer)**  
```bash
git push origin main
git push origin vX.Y.Z
```

**5. Run goreleaser (maintainer)**  
```bash
GORELEASER_CURRENT_TAG=vX.Y.Z goreleaser release --clean
```
The variable names the tag to release: with another tag, such as a release candidate, on the same commit, goreleaser could take that one.

The `.goreleaser.yaml` creates a DRAFT release with six archives (four `.tar.gz` for macOS and Linux, two `.zip` for Windows) and `checksums.txt`.

**6. Check and publish the draft (maintainer)**  
Verify all six archives and `checksums.txt` are present, then publish.

**7. Smoke test**  
```bash
scripts/install.sh --version X.Y.Z --dir /tmp/test-install
/tmp/test-install/anjir2 version
```

On Windows, in PowerShell:

```powershell
scripts\install.ps1 -Version X.Y.Z -Dir <folder>
<folder>\anjir2.exe version
```

## Not yet done

- **Homebrew tap**: No tap repository exists.
- **Linux**: CI runs the checks on Linux and macOS. The maintainer installed 2.1.0, 2.1.1, 2.1.2 and 2.2.0 on a Linux machine and tried basic commands. Not tried there yet: a real project with Claude Code as the agent, and WSL.
- **Windows**: CI runs the tests, `scripts/install_test.ps1` in Windows PowerShell 5.1 and PowerShell 7, and `cmd/herdrcheck` against a real herdr v0.9.5 on Windows x64 and arm64. Nobody has tried anjir2 by hand on a Windows computer yet.

## Notes

No step installs, pushes, or publishes by itself. The process is manual and requires the maintainer's explicit action at each step.

## After v2.0.0

These are the ideas and findings that wait until after v2.0.0. Security bugs and bugs in existing features are not on this list; they are fixed when found.

### Refresh the manager and architect sessions after a Claude Code update

- The seat sessions keep running the old Claude Code version after an update. `/clear` does not replace the process.
- Idea: detect a pending update. Read the foreground processes of the seat pane with `herdr pane process-info`, take the entry whose name is a version (not a Python or node MCP entry), and compare it with the binary that `~/.local/bin/claude` points to.
- Test result (Claude Code 2.1.323 to 2.1.325, Haiku model, a separate profile): `/clear` then `/restart` keeps the same process id and the same session id. The binary becomes the new version. `--model`, `--permission-mode` and `CLAUDE_CONFIG_DIR` are kept. The SessionStart hook runs twice, first for the clear and then for the resume.
- So a full refresh is `/clear` then `/restart`. When no update is pending, `/clear` is enough.
- Until this is built: when a seat session is idle, it may run `/restart` once.

### Known gaps

- The quota tests for the command runner use a 10-second timeout, which is too short under load. The notify test and the port-in-use test (port 65535) are flaky.
- The verification prompt says it checks only two things, while the review text rule invites style findings.
- A stopped task has no gate rerun. Closing a stopped task removes its own worktree and branch.
- A writer that waits on its own background command is nudged as if it were idle.
- Spec and plan writer panes get no `CLAUDE_CONFIG_DIR`.
- The forbidden-word list in the watchdog source is duplicated.
- The antislop rules take an explicit mode only in the conversation where it is named. Flow runs get the sentence from their prompt.
