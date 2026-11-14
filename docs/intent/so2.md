# SO2 — Seat/Occupancy, second cut: design note

Slice SO2 is split in two (user 2026-10-16 09:08 WIB). This note covers **SO2a**. SO2b (the single/pool seat
attribute) gets its own revision of this note after SO2a's spec is approved.

## In plain words

Today anjir reads the team (seats, actors, team name) from a hand-edited text file in the user's anjir folder. SO2a
moves that team configuration into a small database owned by anjir, next to the existing state database, and gives
the user commands to show, export, import, change and reset it from the terminal. The text file is read once,
imported, and then retired. anjir ships its own default seats inside the program, so a fresh install has a working
team without copying a sample file. Where anjir keeps its files can be set in one small settings file, so a second
machine or a second anjir home works without editing code. The persona of an actor is stored as plain text that
anjir does not interpret. Nothing in this cut adds a web screen for editing; that waits for the slice that lets
agents and the UI act as identified principals.

## Sources

- User words below (2026-10-16).
- `docs/decisions.md` 2026-10-11 rows "Seat/Occupancy is cut in two" and "Parallel occupancy ... per kind of seat".
- `docs/intent/so.md` revision 6 (D1-D14, the first cut).
- `docs/specs/2026-09-30-anjir-so-design.md` rev 1.2 at `522b217`, §3.1-§3.3 (bootstrap and store locations,
  configuration, foundation amendments AD2/AD8), and the current spec §6 open items O1, O3.
- `docs/intent/fh-discussion.md` "Storage decisions" (AD2/AD8 amendments approved 2026-09-30 10:08).

## Components

1. Bootstrap and store locations: `ANJIR_HOME`, `~/.config/anjir/bootstrap.toml`, `paths.home()` /
   `paths.store_dir(kind)`; every hard-coded `~/.anjir` path in `anjirlib`, `anjir.py` and `scripts` goes through
   them (10 files reference `.anjir` today, `rg -l` 2026-10-16).
2. `config.db`: entities and config events, migrations by `user_version`.
3. Product defaults shipped in the package (`anjirlib/defaults/`); `roster.example.toml` retired.
4. One-time import of `roster.toml`, then the file is no longer read at runtime.
5. `anjir config` CLI (show, export, import, rm, diff, reset, import-roster); writes only from the user's terminal
   (AD8).
6. Foundation text amendments AD2, AD8 and the user-config line.
7. Persona stored as opaque text on the actor.

`config.effective(conn, project_id)` stays the only read path (SO D1); SO2a changes its backing store, not its
callers.

## Data flow

Command or hook -> `config.effective(conn, project_id)` -> product defaults overlaid by `config.db` user entities,
filtered by the project's `.anjir/project.toml` selection -> seats, actors, settings with their source layer.
First writable open of `config.db` at version 0 -> import of the legacy `roster.toml` in the same transaction.

## Error handling

Rev 1.2 §3.1-§3.2 rules apply unless the spec changes them with a reason: an invalid bootstrap file exits 2 naming
file and key; an invalid `roster.toml` never blocks a command or hook (import skipped, event recorded, one stderr
line); a read-only reader that finds no migrated `config.db` exits 2 with a fix instruction; config writes outside
the user's terminal exit 2.

## Decided choices

- **C1. Split.** SO2a = components 1-7. SO2b = the single/pool seat attribute (O1: schema, cardinality, handover
  window, reviewer clearing rule). Out of SO2: UI CRUD (needs FA principals), the Rooms actor referent (Rooms is
  not active), the persona-format A/B trial (moves to roadmap row P2). Basis: user 09:08 "SO2 setuju untuk dipecah
  jika scope terlalu besar"; pm judgment that single/pool is the only part without a design, so it would hold the
  rest of the spec. Items the first cut's records promise to "SO2" land as follows (recorded in `docs/roadmap.md`
  in this slice's docs commit): persona redelivery after a model correction (SO spec rev 2.1 §3.6 accepted limit,
  `docs/specs/2026-09-30-anjir-so-design.md:95`, and O3) goes to SO2b, because it is occupancy behavior next to the
  handover window; the extra actor fields of C2 and UI CRUD go to the FA row (`docs/roadmap.md`, sentence added to that row 2026-10-16); restore option B (decision 2026-10-15,
  `docs/decisions.md:289`) goes to roadmap backlog item 24 (SQLite version matrix).
- **C2. The actor and seat shape is the first cut's, not rev 1.2's.** Actor: `name`, `model` (required, no
  `auto`), `persona` (SO D2). Seat: `position`, `duties`, `profile`, `expertise`, `actors` (SO D3), plus the legacy
  display keys `nickname` and `character` that the shipped parser and display rule still use
  (`anjirlib/core/roster.py:100-126`, `anjirlib/core/config.py:77-85`); they persist unchanged in `config.db`.
  Rev 1.2's `default_actor`, `model` default `auto` and the extra actor fields (`description`, `tags`,
  `workspace`, `avatar`, `can_ask`) are not adopted in SO2a: no reader exists for them until UI CRUD. Basis: SO
  D2/D3 as shipped in 0.23.0; decision 2026-10-11 safeguard "SO2 adds and does not rebuild".
- **C3. Import reads the roster as it is today.** The live `~/.anjir/roster.toml` (checked 2026-10-16) has 12
  `[seats.*]` tables, each with a `nickname` key (4 `character` keys), a `[team]` table and no `[actors]` table; the
  import must handle both the legacy nickname/character form and the first cut's `[actors.*]` form. How a legacy
  nickname without a model maps under C2 (the first cut's "legacy actor") is a spec decision from code facts.
- **C4. Persona is opaque text.** No format, no rendering, no redelivery change in SO2a (redelivery: SO2b, C1).
- **C5. Writes from the terminal only.** `protocol.by_user_allowed()` as rev 1.2; API gets `config_show` only.
- **C6. `doctor` findings reach the user in SO2a.** The shipped `doctor` already prints
  `occupancy.doctor_findings(conn)` (`anjir.py:290`); SO2a adds its configuration findings (skipped import,
  bootstrap problems, overrides whose default changed, ignored project-selection ids) through the same path, next
  to that call. FH1 keeps the health report, backup rotation and the doctor data/text split (`docs/roadmap.md` row
  FH1).
- **C8. Where `config.db` and the defaults apply: the served-sibling rule.** `config.db` lives next to the served
  `state.db` (the rule the first cut uses for `roster.toml`: `docs/specs/2026-09-30-anjir-so-design.md:158-160`,
  `anjirlib/core/roster.py:146-152`), so a scratch database, a PM-gate fresh clone and an `ANJIR_DB` second home each
  have their own configuration. Product defaults apply to every connection with a main filename; a connection
  without one (`:memory:`) keeps no seats and no actors, as `tests/test_config.py:70-76` asserts. Rev 1.2's
  separate `stores.config` location is not adopted. Basis: plain words "next to the existing state database";
  test isolation; the interim multi-project workaround.
- **C9. `roster.example.toml` pointers.** Retiring the file includes pointing `docs/process.md` §2.21 (`:215`,
  `:240`) at the `co-pm` seat of the effective configuration.
- **C10. Development start.** After the plan review `OK` and the PI1 merge, development follows the approved plan
  without a further signal; only the merge needs the user's OK.

- **C7. Aligned with the current anjir and with PI1 (user 09:17).** The spec is written against two trees: `master`
  `9281e30` (0.23.0) and the PI1 branch `pi` tip (Pi adapter, `register_pi`, Pi caller identity, the
  `PI_SESSION_ID` marker in `HARNESS_ENV_MARKERS`, views/facade, and later the Pi extension `pi-extension/anjir.ts`).
  Order: PI1 merges first; SO2a's plan is written against the PI1 result, and SO2a development starts from master
  after the PI1 merge. SO2a changes no PI1 contract; where the two meet, PI1's contract holds and SO2a adapts:
  - the Pi facts root `~/.anjir/pi/<session-id>/` with its `$ANJIR_PI_HOME` override (PI1 spec R1 and decision 2)
    is read by the Python adapter and written by the TypeScript extension; SO2a's `paths` keeps
    `$ANJIR_PI_HOME` and its default, and the spec states how the default relates to `ANJIR_HOME` and the
    bootstrap file without making the extension read `bootstrap.toml`;
  - write authority uses `by_user_allowed()` as PI1 extended it, so a Pi session, like a Claude or Codex session,
    cannot write configuration;
  - seats and actors read through `config.effective` must render Pi sessions exactly as PI1's views tests expect.
  The spec lists every PI1 file and test SO2a touches; a change to a PI1 contract is a question for the pm, not a
  spec choice. The wider anjir-pi direction (pm on Pi, VPS host) adds one requirement: `config.db` and the
  bootstrap file work on a second host with a different home path.

## Open unknowns needing a spike

None for SO2a. The legacy-actor mapping (C3) and the `~/.anjir` path list are facts the spec author reads from
the code; the defaults-versus-connection question is decided in C8.

## Seats for this slice

| Role | Model | Basis |
|---|---|---|
| Design-note review (§2.12 check 3) | `zai/glm-5.3` | decision row 2026-10-16 "SO2 is split" (this slice) |
| Spec author | `openai/gpt-6.1-sol` via Pi | user 09:11; SO precedent (spec author Sol, BA `OK` first round) |
| BA review of the spec | `zai/glm-5.3` | differs from author |
| Plan author | `openai/gpt-6.1-sol` via Pi | user 09:11 "pakai model yang lebih kompeten misal sol untuk menulis plan langsung" |
| Plan review | `zai/glm-5.3` | differs from author |
| Dry run | `kenari/deepseek-v4-1-flash` | §2.17 "from 2026-10-04" |
| Developer | `kenari/deepseek-v4-1-flash` | §2.17; PI1 pattern |
| First pass, code review, QA | chosen at that phase; QA not Sol (user rule of 2026-10-15, pm session memory; no decision row) | |

Fallback when Z.ai quota runs out (user 09:13): kenari `glm-5.3-flash` (discount until 2026-10-19), then
`openai/gpt-5.6-terra`, then `kimi-k3`; never full GLM 5.3 on kenari. For the design-note review the chain skips
Terra (§2.12 check 3). Mon-Fri 13:00-17:00 WIB Z.ai runs go to kenari (PI1 routing decision from the user's
2026-10-15 07:49 words, branch `pi` `docs/decisions.md`).

## Checks before the spec author's run (docs/process.md §2.12)

1. pm re-read against the user's words and the process file (2026-10-16 09:2x WIB): C1 matches 09:08 (split
   now, since O1 has no design); C2-C6 carry decisions already recorded (2026-10-11 rows, SO D1-D3, rev 1.2 §3.1-
   §3.3 with the AD2/AD8 approval of 2026-09-30); C7 matches 09:17. Seat table deviates from §2.17 "from
   2026-10-04" (spec author Terra, BA and plan review Opus): spec and plan author Sol by the user's 09:11 words;
   BA and plan review on GLM by the user's 2026-10-11 19:37 rule (no Claude load for reviews) and 09:13 (maximize
   Z.ai, fallback ready); recorded as a decision row. §2.12: the superpowers 6.4.2 copy goes to
   `.devrun/so2/facts/superpowers-6.4.2/` (identical to PI1's copy by `diff -r`) and every brief names it.
   Finding fixed in this pass: the approval line first said "no development without a later start signal", which
   the user did not say; it now records only that merge needs the user's OK.
2. Rule or guard applied to recorded runs: not applicable (SO2a adds no seat-run rule or guard).
3. Headless review of this note: round 1 `zai/glm-5.3`, run `r-8dcaf75abc88`, 15.3 min, `OK` with findings 1-10
   (3 major, 7 minor) on `4f2dfbb`; pm checked the cited facts against the source (all hold except the QA-date
   citation, which has no decision row); all ten accepted: 1 -> C6, 2 -> C8, 3 -> C1, 4 -> dry-run row, 5 ->
   seat-table citations, 6 -> fallback note, 7 -> C2, 8 -> C3, 9 -> C10, 10 -> C9. Round 2 (delta) by the same
   reviewer: round 2, run `r-35e2837a46c4`, 6.7 min, `OK` on `7527923`, findings 1-10 resolved, new minors 11
   (two drifted anchors, fixed here) and 12 (roadmap record missing; written in the same commit as this
   revision, SO2b row added, FA row and backlog item 24 extended). Round 3 (delta of this fix) by the same
   reviewer: round 3, run `r-92da42daa8b7`, 8.3 min, `OK` on `a491050`, findings 11-12 resolved, new minors 13
   (FH1 anchor, now cited by row name) and 14-16 (roadmap: SO row lead and H1 sentence, item 24 attribution, SO2a
   completion sentence; fixed in `docs/roadmap.md` in the same commit), plus the C1 FA-row nit. Round 4 (delta) by
   the same reviewer: pending.

## User approval

User words (2026-10-16, WIB):

> coba kita review S02 dulu, ini yang lebih penting

(09:00)

> SO2 setuju untuk dipecah jika scope terlalu besar.
> S0 kemarin panjang karena review plan yang masih memabawa koding lengkap, dengan pendekatan baru (plan tanpa coding lengkap dan dipecah ke scope lebih kecil) harusnya S02 bisa lebih cepat kan?

(09:08)

> mungkin kita bisa pakai model yang lebih kompeten misal sol untuk menulis plan langsung daripada reviewer, harapannya plan yang ditulis sudah lebih bagu kualitasnya

(09:11)

> kuota glm di zai juga tidak terlalu banyak sih, saya ragu cukup, tapi ga apa2 dimaksimalkan saja, ketika sudah habis harus disipakan penggantinya

(09:13)

> setuju, dan dibandingkan juga dengan kondisi terakhir anjir saat ini, juga harus selaras dengan anjir-pi, jangan sampai apa yang didevelop sekarang menyebabkan yang sedang didevelop untuk anjir-pi jadi basi

(09:17; start signal for SO2a spec and plan on the plain-words section and C1-C6; C7 written from this message.
Merge needs the user's OK.)

Rules: docs/process.md §2.12, §2.17.
