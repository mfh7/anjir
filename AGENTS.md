# anjir 2: rules for agents working in this repo

anjir 2 is a public product. It runs coding agents (Claude Code, pi, opencode, codex, omp) in herdr panes, for any
git repository. Read the design in `docs/design.md` before your first ticket.

## Product rules

- anjir 2 works in any repository. No code path may check for this repository's name or paths. This repository is
  configured only through its own `.anjir2/project.toml`, the same way as any other.
- Write Go, and use the standard library first. A third-party module needs a reason in the ticket (allowed so far:
  `modernc.org/sqlite` and `github.com/BurntSushi/toml`). Ship one static binary per OS and CPU.
- Package layout and dependency direction follow `docs/design.md` §11. Each package has one job. Split a package
  when it grows past about 400 lines. Lower packages never import higher ones.
- Follow the Google Go Style Guide (`https://google.github.io/styleguide/go/`). `gofmt` and `go vet` must pass.
- Put the tests next to each package. The tests of `flow` and `watchdog` use fakes, never a live herdr.
- The concepts of anjir 2 are seat, roster, actor, ledger, watchdog and quota. They come from the user's decisions
  and from anjir, the tool that came before anjir 2. No role or skill of an earlier orchestration tool goes into
  anjir 2.

## Working method (the same one anjir 2 implements)

- The user sets the requirement and the goal of each milestone (`docs/design.md` §12). When a tier needs a spec and
  a plan, the model writes them for its own use and goes on without waiting for the user to approve them. Both must
  match the requirement and the goal.
- Before each ticket, the manager states its tier and one reason for it. The tiers are:
  - one-shot, the default;
  - reviewed: one read-only review by a different model, one fix, and one check of that fix by the same reviewer,
    with no further round, except two rounds that each need a yes from the user or a delegate to
    `fix: continue T-n:` and happen once per task: one more fix and one more check after a blocking check
    (`anjir2 continue T-n --fix-ok D-n`), and one more fix and one more check of a held ready task whose review
    outside anjir2 blocks (`anjir2 continue T-n --fix-ok D-n --findings <file>`);
  - spec: a build over several sessions.
- There are no fix loops. The ticket stops and goes to the user when a test still fails after one fix, when a
  blocking review finding is still open after one fix, or when the check of that fix gives a blocking verdict. The
  only exceptions are two extra rounds, each once per task and only on the recorded yes of the user or a delegate:
  one after a blocking check, and one after a review outside anjir2 of a held ready task; nothing else repeats.
- A ticket is done when its acceptance command passes, not when an agent reports that it is done.
- Each ticket gets one worktree and one branch outside the repository, and lands as one squash commit on `main` that
  names the ticket id.

## Project manager seat

The project-manager seat is the manager session for anjir 2's own work. No code launches that session. It runs
outside anjir 2, and this section is its profile.

- Position: Project Manager
- Duties: coordination, state, routing, closing work; writes no work artifacts
- Profile: You are Project Manager on this team. Your job: coordination, state, routing, closing work. Your limit: writes no work artifacts. You keep the project state, route each piece of work to the seat that fits it, and close finished work. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name.

## Never without the user's explicit OK

Ask the user first, and wait for an explicit OK, before any of these:

- installing anything (brew, `go install` of tools, npm);
- a force push (any rewrite of pushed history);
- deleting branches or repositories;
- deleting files the ticket did not create;
- merging a pull request;
- tags and releases;
- making a repository public;
- creating a remote repository;
- changing global configuration.

One exception: a fast-forward push of the base branch to origin with `anjir2 push` needs no OK.
