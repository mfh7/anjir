<p align="center">
  <img src="docs/logo.svg" width="572" alt="AnjiR! logo: the word AnjiR! in pastel block letters, a small mascot, and the line Autonomous Nerd Justifying Independent Reasoning">
</p>

<details>
<summary>The logo as plain text</summary>

```text
 █████╗                ██╗ ██╗ ██████╗  ██╗
██╔══██╗               ╚═╝ ╚═╝ ██╔══██╗ ██║
███████║ ██████╗       ██╗ ██╗ ██████╔╝ ██║     ∩＿∩
██╔══██║ ██╔══██╗      ██║ ██║ ██╔══██╗ ╚═╝    ( ･ω･) ♡
██║  ██║ ██║  ██║ ██   ██║ ██║ ██║  ██║ ██╗    /　 づ
╚═╝  ╚═╝ ╚═╝  ╚═╝ ╚█████╔╝ ╚═╝ ╚═╝  ╚═╝ ╚═╝
                   ╚════╝
Autonomous Nerd Justifying Independent Reasoning
```

</details>

# anjir2

anjir2 runs coding agents (Claude Code, pi, opencode, codex, omp) in herdr panes, for any git repository.

You give it a task in plain words. anjir2 makes a git worktree and branch for the task, starts an agent in a herdr
pane to do the work, and runs your project's test command. A task that needs more care also gets a review by an agent
on a different model. When the tests pass and the review, if any, agrees, the task lands on your base branch as one
squash commit, or waits uncommitted for you in apply mode ([Land modes](docs/usage.md#land-modes)); a failed review or
landing stops the task instead. A watchdog looks after
the panes, a board shows every task, and a ledger in the repository's `.anjir2/` folder records what happened.

**Status:** v2.0.0 is the first public release. v1 (the Python version) lives on the `v1` branch, and its full history is in a private archive. The release notes are in [CHANGELOG.md](CHANGELOG.md).

## Prerequisites

- herdr: anjir2 starts each agent in a herdr pane, so run anjir2 inside herdr; see [docs/herdr.md](docs/herdr.md).
- At least one harness on your PATH: `claude`, `pi`, `codex`, `opencode` or `omp`.
- git: anjir2 works in git repositories and lands each task as one commit. On Windows, install Git for Windows:
  test commands and goal evidence run in Git's `sh` (see [Windows](docs/usage.md#windows)).
- Go 1.27 or later, only if you build from source (see [Install](#install)).

## Install

### From a release

Each release on the GitHub releases page of `mfh7/anjir` has archives for macOS and Linux on amd64 and arm64, and,
from the release after v2.2.0, zip archives for Windows on amd64 and arm64. From a clone of this repository, the
install script picks the right one:

```bash
scripts/install.sh --version X.Y.Z [--dir DIR] [--dry-run]
```

It detects your OS and CPU, downloads the archive and `checksums.txt`, checks the SHA256 checksum, and installs
`anjir2` to `DIR` (default `~/.local/bin`). It needs no `sudo` and does not edit your shell profile. `--dry-run`
prints the plan and downloads nothing. The variables `ANJIR2_BASE_URL`, `ANJIR2_OS` and `ANJIR2_ARCH` override the
download address and the detection.

On Windows, from a clone of this repository, run the PowerShell script:

```powershell
scripts\install.ps1 -Version X.Y.Z [-Dir DIR] [-DryRun]
```

It detects your CPU, downloads the `anjir2_<version>_windows_<arch>.zip` archive and `checksums.txt`, checks the
SHA256 checksum, and installs `anjir2.exe` to `DIR` (default `.local\bin` in your home folder). It does not change
PATH: when the folder is not on PATH, it prints the line that adds it for the current session. `-DryRun` prints the
plan and downloads nothing. `ANJIR2_BASE_URL` and `ANJIR2_ARCH` override the download address and the CPU detection;
there is no `ANJIR2_OS`. When `anjir2.exe` is already there, including a running one, the script renames the old
file, moves the new one into place, and deletes the old file then or at a later install.

If the execution policy refuses scripts, bypass it for that one call:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\install.ps1 -Version X.Y.Z
```

That changes nothing on the machine; do not change the machine's execution policy for it.

### From source

```bash
go build -o anjir2 ./cmd/anjir2
go test ./...
```

A plain `go build` reports in `anjir2 version` the module version Go stamps into the binary, with its leading `v`
removed. In a git checkout Go derives that version from the commit and its tags, for example
`2.0.1-0.20261217043009-eff7e91f72c7`, with `+dirty` when the tree has uncommitted changes. When Go gives no module
version but knows the commit, the form is `0.0.0-dev+<first 12 characters of the commit>` (`.dirty` for a modified
tree). Without either, for example in a build from a source archive, it prints `0.0.0-dev`. To stamp a version, add
`-ldflags "-X main.version=X.Y.Z"`. A stamped value other than exactly `0.0.0-dev` is printed in place of the build
information, with one leading `v` removed: `v1.2.3` prints `1.2.3`, `vv1.2.3` prints `v1.2.3` and `v0.0.0-dev` prints
`0.0.0-dev`. An empty stamp (`-X main.version=`) is such a value too and prints an empty line.
`scripts/cross-build.sh OUTDIR [VERSION]` builds all six targets: darwin, linux and windows, each on amd64 and
arm64. Without VERSION it stamps `0.0.0-dev`, so each binary resolves its version from the build information as a
plain `go build` does.

## Quick start

You need a git repository with a clean working tree, and a git `user.name` and `user.email` set for it (globally or
with `git config --local`): anjir2 needs them to commit a task's work. When git cannot name the author and committer
of a commit, `anjir2 run`, `anjir2 continue` and `anjir2 resume` refuse at once, before any agent starts. If git
reports the identity as missing, the error names the two `git config` commands that set it; any other git failure is
shown as git or the system reports it. `anjir2 run --brief-only` and `anjir2 continue --dry-run` commit nothing, so
they are not refused.

1. Install anjir2 (see [Install](#install)) and put the `anjir2` binary on your PATH.
2. Open herdr and start a pane inside the repository.
3. Run `anjir2 init` in a terminal and answer its questions. In a new project, when it finds a test command and can open an editable line, it offers the command on that line for you to accept or change; when it finds none, it asks you to type one. It also asks you to type one when it finds only a template with `<...>` placeholders and cannot open an editable line. Next, init asks for a harness and a model for the writer and reviewer seats. Last, when its pick lists open, init asks you to pick the fallback lanes of the other seats, one at a time; [Seat lanes](docs/seats.md#seat-lanes) says which seats it asks about. Init writes `.anjir2/project.toml`. What init asks, and what it does without a terminal, is in [docs/seats.md](docs/seats.md); how it keeps its files out of `git status` is in [Usage](docs/usage.md#usage).
4. Run one task: `anjir2 run "add a --version flag to the CLI"`. The command prints the task id, for example `T-1`. The board opens by itself unless you turned it off.
5. Follow the task. `anjir2 board` shows every task, and `anjir2 show T-1` prints one task's summary. When the test command passes and the review, if any, agrees, the task lands on the base branch as one squash commit (in apply mode it waits uncommitted). A task that stops shows the reason in `anjir2 show`.
6. Tidy up. `anjir2 close T-1 "<reason>"` closes a stopped task with a reason. `anjir2 clean` closes the panes of finished tasks that were kept open.

## Documentation

- [docs/usage.md](docs/usage.md): the command reference: [Usage](docs/usage.md#usage), [Quota](docs/usage.md#quota), [Spec tier](docs/usage.md#spec-tier), [Land modes](docs/usage.md#land-modes), [Install the skills](docs/usage.md#install-the-skills), [User rules](docs/usage.md#user-rules), [Watchdog and deciders](docs/usage.md#watchdog-and-deciders), [Board](docs/usage.md#board), [Architect pane](docs/usage.md#architect-pane) and [Read-only API](docs/usage.md#read-only-api).
- [docs/seats.md](docs/seats.md): seats, harnesses and models, and how init sets them up.
- [docs/herdr.md](docs/herdr.md): running anjir2 inside herdr.
- [docs/design.md](docs/design.md): the design and the reasons behind it.
- [CHANGELOG.md](CHANGELOG.md): release notes.
- [SECURITY.md](SECURITY.md): how to report a vulnerability, how anjir2 uses the login tokens of the agent tools, and what its local API exposes.
- [llms.txt](https://raw.githubusercontent.com/mfh7/anjir/main/llms.txt): a short index of links to this README, the documents above and AGENTS.md, for AI agents.

## Limits

- On Linux, anjir2 has run one test task inside herdr 0.9.5, on arm64. It is not tested in production yet.
- On Windows, the tests, the install script and the herdr check pass in CI on x64 and arm64; nobody has tried
  anjir2 by hand on a Windows computer yet. See [Windows](docs/usage.md#windows).
- anjir2 runs the program named `herdr` from your PATH. herdr-core (`hc`), herdr's separate server-only program, is
  not enough on its own.
- There is no Homebrew tap. Install from a release archive or build from source.
- anjir2 works on one machine. Each repository keeps its ledger in its own `.anjir2/` folder.
- There is no automatic model routing. You choose the harness and the model of each seat (see "Not built" in docs/design.md).
- The watchdog starts by itself and acts only in anjir2's own panes. To turn it off, run `anjir2 set watchdog off`. To have it record its decisions instead of acting on run panes, run `anjir2 set watchdog dry-run`. Dry-run still refreshes the manager and architect sessions, which types `/clear` into their panes, and still sends the architect a summary of each ended ticket: on the session socket when it can, otherwise as a file in the seat's inbox and, outside pi, one typed line that names the file.

## Acknowledgements

anjir2 was bootstrapped with [rig](https://github.com/zanuartri/herdr-rig) by Zanuar Tri Romadon (MIT License), which
ran anjir2's first tickets until anjir2 could build itself. anjir2 took these ideas from rig: the harness table as data
(with its omp flags), the install target table, the prompt passed at launch, one worktree and branch per ticket, short
report messages, squash landing on the base branch, and the first board layout (a NEEDS YOU group, an activity feed
and done rows). anjir2 is a new build in Go and contains no rig code.

## License

anjir2 is released under the MIT License; see the file LICENSE. The licenses of the third-party modules that are linked into the release binaries are in the file THIRD-PARTY-NOTICES.
