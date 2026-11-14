# D0-07 — Installation, SQLite, platform, and containment investigation (partial)

Updated: 2026-10-13 · Status: **REVIEW / source screening plus built-in SQLite local probe; no package scaffold, install, native build or containment test**.

## Sources and observed environment

- Pi 1.2.0 package docs read: `docs/packages.md`, `docs/security.md`, `docs/containerization.md`, `docs/settings.md`; package and host direction from `anjir-pi/docs/DECISIONS.md` D-016/D-018/D-021/D-023 and PRD R-14 / SPEC P-01…P-05, S-01…S-04.
- Current executable environment snapshot: Node v24.21.0, Pi 1.2.0, Linux aarch64 developer host (distribution not verified here). This is one host observation, not a support matrix or clean-install PASS.
- No package name/publication identity, license selection, SQLite driver choice, user-data path, supported OS/Node range, migration or backup behavior has been selected.

## Pi package boundary findings (docs)

- Pi packages can distribute extension, skills, prompts and themes via npm/git/local sources; `package.json` `pi` manifest can allowlist exact resource roots. Versioned npm specs and git tags/commits can be pinned.
- Pi docs instruct package authors to put Pi host packages (`@earendil-works/pi-ai`, `pi-agent-core`, `pi-coding-agent`, `pi-tui`, `typebox`) in `peerDependencies`, not `dependencies`; duplicate physical host copies can break module mapping and create duplicate registries/classes. Managed Pi installs suppress auto peer installation. This supports the agreed peer-host design but does not establish which peer range/package API will be published.
- Pi package extensions execute in-process with Pi's OS permissions. Trust is not containment. Project trust gates project resources but context files can still load, and even declining trust cannot undo initial `sessionDir` lookup. CWD/worktree and tool restrictions are not a sandbox.
- Pi's security guidance says whole-process container/VM/sandbox gives the stronger boundary, subject to exposed mounts, credentials, network and extensions. Tool-only isolation leaves host Pi/extensions outside that boundary. No containment mechanism has been selected or tested for ANJIR.

## SQLite and data ownership status

At initial screening, no driver was installed or evaluated; the later supplement below evaluates built-in `node:sqlite` without installation. D-018 leaves the driver open and expressly requires testing for native build burden. D-015 requires persisted operational state plus external artifacts, with Pi transcript left Pi-owned. D-023 leaves state/config paths, migrations, backups/uninstall, and SQLite driver open. F-03/P-04 require versioned migrations and upgrade/backup/restore evidence before acceptance.

D0-08 should compare at least a pure JS/WASM option and a native Node binding on supported OS/Node versions, considering transaction correctness, concurrency/locking, packaging, rebuilds, maintenance, backup consistency and license. Any such probe needs an isolated disposable package/DB and explicit no-install policy; no conclusion can be claimed from current evidence.

## Required package/install/security plan

- One `anjir-pi/` package; thin extension entrypoint + host-independent core; enforce import boundaries so domain/app do not import Pi/HTTP/credential internals (F-01/A-01).
- `exports`/entrypoints and npm `files` allowlist should include only built runtime, declared public resources and necessary license/readme; exclude docs/evidence, private analysis, fixtures, sessions, secrets and scratch files. Verify packed tarball contents and dependency tree.
- Pin host peer compatibility and perform runtime capability/version check with actionable unsupported-host message. Define clean machine install with no global config mutation and external state path. Product uninstall must preserve user data unless separately approved.
- Test migrations from each supported prior schema, interrupted migration, consistent DB backup/restore with WAL/checkpoint behavior, upgrade rollback/failure, permissions, path traversal/symlink, platform path semantics and concurrent writer policy.
- Review license obligations and full dependency tree; inspect git history and tarball for secrets/private docs before any public visibility. No publication is authorized.
- S-02 requires actual path/symlink, shell/Git, network and credential probes across every worker path. Until a mechanically enforced boundary is verified, classify write-capable governed execution as NOT GO-LIVE; prompts, cwd, worktree and transcript review do not prove containment.

## Built-in SQLite probe supplement

The initial screening above preceded the new probe. [LOCAL-PROBES](LOCAL-PROBES.md) now demonstrates `node:sqlite` / SQLite 3.53.4 transaction rollback, two-connection read/lock behavior, transactional schema/version rollback and backup/reopen integrity on this host. No dependency install. These are toy-DB observations, not disk-crash, cross-process owner, clean-machine or platform acceptance. [Gap dispositions](D0-dispositions-and-test-map.md) compares built-in/native/WASM options and recommends a narrow tested matrix, ordered migration/backup, explicit package allowlist and whole-worker isolation; none is selected or fully verified.

## Pending / no-go items

No platform matrix, native build, clean install, actual Pi package load from packed artifact, SQLite migration/backup/restore, containment escape test, secret audit, license review or publication review has run. Therefore P-01…P-05 and S-01…S-04 remain **PENDING**. D0-08 must include driver/platform comparison and scoped probe plan; it must not translate this doc scan into a PASS or install authorization.
