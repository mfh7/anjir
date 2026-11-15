# anjir 2: rules for agents working in this repo

anjir 2 is a public product: an orchestrator that runs coding agents (Claude Code, pi, opencode, codex, omp) in herdr
panes for any git repository. Design: `docs/design.md`. Read it before the first ticket.

## Product rules

- Works in any repo. No code path may check for this repo's name or paths; this repo is configured only through
  its own `.anjir2/project.toml`, like any other repo.
- Go, standard library first. A third-party module needs a reason in the ticket (allowed so far:
  `modernc.org/sqlite`). One static binary per OS and CPU.
- Package layout and dependency direction: `docs/design.md` §11. One package, one job; about 400 lines per package
  before it is split. Lower packages never import higher ones.
- Code style: Google Go Style Guide (`https://google.github.io/styleguide/go/`); `gofmt` and `go vet` must pass.
- Tests next to each package; `flow` and `watchdog` use fakes, not a live herdr.
- Concepts come from the user's decisions and anjir v1: seat, roster, actor, ledger, watchdog, quota. No role or
  skill of an earlier orchestration tool goes into anjir 2.

## Working method (the same one anjir 2 implements)

- The user sets requirement and goal per milestone (`docs/design.md` §12). Spec and plan, when a tier needs them,
  are for the model, never wait for the user, and must match the requirement and goal.
- Before each ticket the manager states its tier and one reason: one-shot (default), reviewed (one read-only
  review by a different model, one fix, one verification of that fix by the same reviewer, no further round), or
  spec (multi-session build).
- No fix loops. A test that still fails after one fix, a blocking review finding after one fix, or a blocking verdict
  of the verification of that fix stops the ticket and goes to the user.
- Done means the acceptance command passed, not that an agent said so.
- One ticket, one worktree and branch outside the repo, one squash commit on `main` with the ticket id.

## Project manager seat

The project-manager seat is the manager session of anjir 2's own work. No code launches that session; it runs outside
anjir 2, and this text is its profile.

- Position: Project Manager
- Duties: coordination, state, routing, closing work; writes no work artifacts
- Profile: You are Project Manager on this team. Your job: coordination, state, routing, closing work. Your limit: writes no work artifacts. You keep the project state, route each piece of work to the seat that fits it, and close finished work. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name.

## Never without the user's explicit OK

Installing anything (brew, go install of tools, npm), force push (any rewrite of
pushed history), deleting branches or repositories, deleting files the ticket did not
create, merging a pull request, tags and releases, making a repository public,
creating remote repositories, changing global configuration. A fast-forward push of
the base branch to origin with `anjir2 push` needs no OK (D-40).
