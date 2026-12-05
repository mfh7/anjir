# ʕ•ᴥ•ʔ AnjiR!

Anjir 2 is an orchestrator that runs coding agents (Claude Code, pi, opencode, codex, omp) in herdr panes for any git repository.

**Status:** v2.0.0 is the first public release. v1 (the Python version) lives on the `v1` branch, and its full history is in a private archive. The release notes are in CHANGELOG.md.

## Prerequisites

- herdr: anjir2 starts each agent in a herdr pane, so run anjir2 inside herdr; see [docs/herdr.md](docs/herdr.md).
- At least one harness on your PATH: `claude`, `pi`, `codex`, `opencode` or `omp`.
- git: anjir2 works in git repositories and lands each task as one commit.
- Go 1.27 or later, only if you build from source (see Install).

## Quick start

This takes about five minutes, in a git repository with a clean working tree.

1. Install anjir2. Build it with the command under Build, or install a release (see Install). Put the `anjir2` binary on your PATH.
2. Open herdr and start a pane inside the repository.
3. Run `anjir2 init`. It writes `.anjir2/project.toml` and asks for the test command if it cannot find one. In a terminal, choose a harness and model for each unset writer or reviewer seat, or answer a yes/no question if the pick lists cannot open. Without a terminal, init prints the proposals and `anjir2 set` commands without asking you to choose or saving seat settings. If git does not track `.anjir2/project.toml` yet, init keeps it out of `git status` through the repository's exclude file, so you need not commit it. Committing it to share the settings is your choice (see [Usage](docs/usage.md#usage)). See [docs/seats.md](docs/seats.md) for setup details.
4. Run one task: `anjir2 run "add a --version flag to the CLI"`. The command prints the task id, for example `T-1`. The board opens by itself unless you turned it off.
5. Follow the task. `anjir2 board` shows every task, and `anjir2 show T-1` prints one task's summary. When the test command passes, the task lands on the base branch as one squash commit.
6. Tidy up. `anjir2 close T-1 "<reason>"` closes a stopped task with a reason. `anjir2 clean` closes the panes of finished tasks that were kept open.

## Limits

- The Linux run with herdr is not tested in production yet.
- There is no Homebrew tap. Install from a release archive or build from source.
- anjir2 works on one machine. Each repository keeps its ledger in its own `.anjir2/` folder.
- There is no automatic model routing. You choose the harness and the model of each seat (see "Not built" in docs/design.md).
- The watchdog starts by itself and acts only in anjir2's own panes. To turn it off, run `anjir2 set watchdog off`. To have it record its decisions instead of acting on run panes, run `anjir2 set watchdog dry-run`. Dry-run still refreshes the manager and architect sessions, which types `/clear` into their panes, and still sends the architect a summary of each ended ticket: on the session socket when it can, otherwise as a file in the seat's inbox and, outside pi, one typed line that names the file.

## Build

```bash
go build -o anjir2 -ldflags="-X main.version=1.0.0" ./cmd/anjir2
```

## Test

```bash
go test ./...
```

## Install

anjir2 can be installed from a GitHub release or built from source.

### From a release

```bash
scripts/install.sh --version X.Y.Z [--dir DIR] [--dry-run]
```

The install script detects your OS and CPU, downloads the archive and `checksums.txt` from the GitHub release of
`mfh7/anjir`, verifies the SHA256 checksum, and installs to `DIR` (default `~/.local/bin`). No `sudo`, no profile edits.

**Supported targets:** darwin and linux, amd64 and arm64.

**Environment overrides:** `ANJIR2_BASE_URL`, `ANJIR2_OS`, `ANJIR2_ARCH`.

**Private repositories:** A release needs `ANJIR2_BASE_URL` set or a manual download; the script has no authentication.

### From source

```bash
go build -o anjir2 ./cmd/anjir2
```

Requires Go 1.27 or later (see `go.mod`).

### Cross-build all targets

```bash
scripts/cross-build.sh OUTDIR [VERSION]
```

Builds all four targets (darwin/amd64, darwin/arm64, linux/amd64, linux/arm64) without goreleaser.

## Reference

The command reference is in [docs/usage.md](docs/usage.md): [Usage](docs/usage.md#usage), [Quota](docs/usage.md#quota), [Spec tier](docs/usage.md#spec-tier), [Land modes](docs/usage.md#land-modes), [Install the skills](docs/usage.md#install-the-skills), [User rules](docs/usage.md#user-rules), [Watchdog and deciders](docs/usage.md#watchdog-and-deciders), [Board](docs/usage.md#board), [Architect pane](docs/usage.md#architect-pane) and [Read-only API](docs/usage.md#read-only-api).

## Acknowledgements

anjir2 was bootstrapped with [rig](https://github.com/zanuartri/herdr-rig) by Zanuar Tri Romadon (MIT License), which
ran anjir2's first tickets until anjir2 could build itself. anjir2 took these ideas from rig: the harness table as data
(with its omp flags), the install target table, the prompt passed at launch, one worktree and branch per ticket, short
report messages, squash landing on the base branch, and the first board layout (a NEEDS YOU group, an activity feed
and done rows). anjir2 is a new build in Go and contains no rig code.

## License

anjir2 is released under the MIT License; see the file LICENSE. The licenses of the third-party modules that are linked into the release binaries are in the file THIRD-PARTY-NOTICES.
