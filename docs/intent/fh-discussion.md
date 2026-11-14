# FH discussion record (health and maintenance; configuration as a product domain)

Recorded on 2026-09-30 by the FH discussion session (claude-c0caf10d), a discussion session and not the pm seat,
on branch `fh-intent`. User words are verbatim, WIB times. Earlier context: `docs/intent/fh.md` (user 07:33 and
07:40, pm proposal 07:34). The decisions row "FH (health and maintenance ...)" stays on branch `px1` as the
canonical row, because the approved PX1 spec (rev 4.1) cites it (pm `m-72dca5dee31c`, `m-e2eca7810a94`).

This record supersedes, as direction, two parts of the 07:34 proposal: the hybrid configuration design
("file write authority -> DB runtime authority") and the fixed order "FH before Seat/Occupancy". Decisions rows
from this discussion: "FH order and config persistence revised" (on `px1`, commit `ec5fac4`) and "Configuration
storage decided" (on `fh-intent`, `docs/decisions.md`).

## User words

> Untuk FH, pisahkan read-only health (doctor), consistent recovery (backup), dan destructive maintenance (gc). Jangan tetapkan retention/deletion policy hanya berdasarkan umur sebelum lifecycle state terkait jelas.
> Untuk configuration, jangan putuskan DB sebagai runtime source dulu. Saya cenderung pada satu declarative configuration source (config.toml) yang dibaca melalui satu validated configuration API/object, sedangkan SQLite tetap menjadi durable operational state. Runtime boleh mencatat config version/hash yang digunakannya tanpa menjadikan DB salinan authoritative config.
> Pertahankan env/CLI override sebagai explicit precedence layer; hilangkan coupling implisit antara lokasi roster/config dan ANJIR_DB.
> Sebelum menentukan migrasi storage, dokumentasikan classification/ownership: declarative config, durable operational state, transient/spool, project artifacts, derived/cache, dan backup.
> Temuan handoff DB vs Markdown dicatat sebagai unresolved ownership/lifecycle question; jangan otomatis merge/import salah satunya.
> Jangan dulu freeze bahwa FH harus berada sebelum Seat/Occupancy. Tentukan dependency berdasarkan capability: consistent backup mungkin independen dan bisa lebih awal; GC policy mungkin justru bergantung pada lifecycle/domain yang belum selesai.

> Ada correction pada requirement framing.
> ANJIR tidak dirancang hanya untuk instalasi User di dua Mac. Targetnya adalah public installable/updatable product yang dapat berjalan pada arbitrary user machines. Karena itu dual-Mac/chezmoi bukan architectural driver untuk configuration design.
> Architectural question-nya adalah bagaimana configuration schema, defaults, customization, migration, distribution, export/import, backup/restore, dan upgrades bekerja across independent ANJIR installations.
> Jangan freeze hybrid “file write authority → DB runtime authority” dulu.
> Treat configuration sebagai product-level domain dengan:
> 1. versioned configuration schema;
> 2. one runtime configuration API/model;
> 3. explicit precedence/override semantics;
> 4. install/update migration;
> 5. portable export/import;
> 6. separation antara product defaults, installation/user configuration, project configuration, dan operational runtime state;
> 7. preservation of user customization across product upgrades.
> Internal persistence masih OPEN. Evaluate at least:
> - file-backed config,
> - SQLite-backed config,
> - logically/physically separate config DB from operational state,
> - and whether a portable textual representation is needed independently of internal storage.
> state.db existing operational contents jangan otomatis dianggap tempat final configuration hanya karena SQLite sudah tersedia.
> FH/backup juga harus mempertimbangkan dua recovery goals yang berbeda: restoring an installation's configuration vs restoring its operational history/state.
> Record public install/update/distribution as a requirement before proposing the storage decision again.

> Bawa kembali proposalnya dulu.

```
                    ANJIR PRODUCT
                         │
                  Config Schema vN
                         │
          ┌──────────────┼──────────────┐
          ▼              ▼              ▼
      Machine A       Machine B       Machine Z
      (User)        (team)          (public user)
          │              │              │
          ▼              ▼              ▼
     Local Config    Local Config    Local Config
          │              │              │
          └────── Config Service/API ────┘
                         │
                 validated model
                         │
                 Runtime components
```

(08:06, one message.)

> Proposal revised ini approved sebagai arah requirement, dengan empat refinements:
> 1. Pecah ownership declarative config menjadi product defaults → product/release, installation/user config → user/installation, dan project config → project. Jangan gabungkan user / product.
> 2. Tambahkan invariant bahwa external integration state boleh di-inspect/report, tetapi bukan milik ANJIR dan tidak boleh dimutasi/dihapus oleh maintenance tanpa authority eksplisit dari integration contract.
> 3. Di backup/restore, gunakan istilah two recovery goals sesuai R4, bukan “dua target”, agar tidak premature menentukan bentuk storage/backup.
> 4. Ganti paragraf preference terakhir. Jangan lagi mencatat config.toml sebagai preferred authoritative source. Preference sekarang adalah one authoritative configuration model + one validated Config API; persistence remains OPEN; portable textual representation dievaluasi secara independen dari internal storage.
> Setelah itu requirement/classification ini boleh dicatat. Jangan buat storage decision row dulu.

(08:11, approves the revised proposal below with the four refinements applied.)

## Approved direction (user 08:11 WIB)

### Requirements

- **R1. Public product.** anjir is a public, installable and updatable product that runs on arbitrary user
  machines. The owner's dual-Mac/chezmoi setup is not an architectural driver for configuration design.
- **R2. Configuration is a product-level domain** with:
  1. a versioned configuration schema;
  2. one runtime configuration API/model;
  3. explicit precedence/override semantics;
  4. install/update migration;
  5. portable export/import;
  6. separation of product defaults, installation/user configuration, project configuration and operational
     runtime state;
  7. preservation of user customization across product upgrades.
- **R3. Overrides.** Env and CLI overrides stay as an explicit precedence layer. The implicit coupling between
  the roster/config location and the `ANJIR_DB` directory (`roster_path()`, `anjirlib/core/roster.py:20-21`) is removed.
- **R4. Recovery goals.** Restoring an installation's configuration and restoring its operational
  history/state are different recovery goals. Amended 09:43 WIB: a third goal, restoring knowledge/memory,
  applies only when anjir owns that store (R9); if M0 selects a third-party component, its backup follows that
  component's contract.
- **R5. Agent maintenance through a UI** (user 09:06 WIB). Agents/personas are created, edited and deleted
  through a UI (and the same Config API from the CLI): name, id, description, expertise tags, model binding,
  workspace, avatar, and "who can help" (which other agents this agent may ask). The file-only contract "anjir
  never writes this file" (`anjirlib/core/roster.py:61`) cannot hold for these entities.
- **R6. Scale** (user 09:06 WIB). The configuration domain supports hundreds of agents/personas (reference:
  agency-agents, about 230) with search and filter; one hand-edited file (`roster.toml` today: 193 lines for 12
  seats) is not the editing surface at that scale.
- **R7. Cost visibility per billing mode** (user 09:21 WIB). Each lane/model has a billing mode. `subscription`
  shows remaining quota/limit (as `scripts/quota` does today). `api` shows an estimated cost: tokens times the
  price per 1M tokens, separately for input, output, cache read and cache write. One provider may have both modes
  (for example a Claude subscription for the pm and Claude API for headless seats). The price table is part of
  the configuration domain: a versioned product default shipped with releases (provider prices change) plus a user
  override (custom contracts, other providers, local models at 0); every estimate records the price-table version
  it used. Displays always label the figure as an estimate; the provider invoice stays authoritative.
- **R8. Configurable storage locations** (user 09:36-09:43 WIB). Every installation-level store (configuration,
  operational state, knowledge/memory, backups, cache) has a configurable location: one root with a per-store
  override (as in AutoClaw). Stores that are per project by nature (the `.anjir/outbox` and `.anjir/delivery`
  spool, project configuration) stay in the project. A location is a bootstrap setting, so it never lives inside
  the store it points to: it comes from env/CLI or one bootstrap file at a fixed location, and project files may
  not set it (pilot-harness lesson). This also removes the implicit `ANJIR_DB` coupling of R3.
- **R9. Knowledge/memory storage class, shape decided by M0** (user 09:43 WIB). The classification reserves a
  "knowledge/memory" class without fixing its shape. Memory is part of anjir (foundation AD7, user 2026-09-25),
  but the M0 spike (approved rev 3.3, not run) decides whether anjir builds L1-L3 or runs a third-party component.
  Configuration and state storage must not preclude either outcome: the location is configurable (R8) and may be
  remote; a third-party-managed store counts as external integration state under I1 (inspect and report only);
  derived indexes declare their rebuild cost, and `gc` and backup never treat an expensive index as a cheap cache
  (evidence: MemPalace, `~/.mempalace` 3.2 GB with a 1.5 GB ChromaDB index, 4-7 GB RAM per mine).
- **R10. N parallel projects** (user 10:06 WIB). anjir runs at least six projects at the same time, each with its
  own pm and other seats. Routing resolves recipients by `(project, seat)`, never by a global name, so the same
  seat name in N projects never collides, and a send cannot reach another project without an explicit
  cross-project conversation. Binding input for the Seat/Occupancy spec, extending its acceptance scenario
  (`docs/intent/seat-occupancy.md` on `px1`): AC1-AC5 are proven with six projects, not two, plus a concurrency
  test in which all pm seats send at the same time with no misrouted message and no uncaught `database is locked`.
- **R11. System 1 decision layer** (user 14:28 WIB). Every anjir micro-decision that a decision model makes goes
  through one typed decision interface (the Jev `/v1/systemone` contract; local or hosted endpoint, pluggable, version
  pinned; default hosted, optional small local model started on demand and unloaded when idle). Every decision is
  written to `state.db` (question id, probabilities, unknown, threshold, action taken, outcome). Thresholds are set
  per question from measured error costs. `unknown` or a timeout always escalates. Requests are in English (an LLM
  translates first when needed). A decision endpoint is never the sole authority for irreversible or security
  actions. Research: `docs/research/2026-09-30-decision-models-imajev.md`.

### Invariant

- **I1. External integration state** (harness hooks in `~/.claude/settings.json` and `~/.codex/hooks.json`,
  Codex trust entries in `~/.codex/config.toml`, harness transcripts, `/tmp/cc-socks/*.sock` created by Claude
  Code) may be inspected and reported. It is not owned by anjir, and maintenance never mutates or deletes it
  without explicit authority from the integration contract. Entries that anjir itself installs into these files
  form their own class, "anjir-installed entries" (14:46 WIB).

### Classification and ownership (documented before any storage migration)

Contents from the pm storage inventory of 2026-09-30 07:25.

| Class | Current contents | Owner |
|---|---|---|
| Declarative config: product defaults | defaults hard-coded in anjir, `roster.example.toml` | product/release |
| Declarative config: installation/user | `~/.anjir/roster.toml`, env `ANJIR_DB`/`ANJIR_VENV`/`CLAUDE_HOME`/`CODEX_HOME` (decided 10:08: the env locations become bootstrap keys, R8) | user/installation |
| Declarative config: project | none separate today (project scoping is by `project_id`, the root-commit sha) | project |
| Durable operational state | `~/.anjir/state.db` (sessions, conversations, messages, events, handoffs, handovers, notices, lineages) | anjir |
| Transient/spool | `<project>/.anjir/outbox`, `<project>/.anjir/delivery`, `~/.anjir/watch-*.lock` | anjir |
| Project artifacts | `docs/handoffs/*.md` | project |
| Derived/cache | `~/.anjir/watch-*.log`, delivery `.read` leftovers, SQLite indexes and statistics | anjir (rebuildable) |
| Knowledge/memory (R9) | `brain-poc/raw/` L0 today (1,299 files, 133 MB); L1-L3 per M0 | anjir, or the third party (I1) |
| Backup | `~/.anjir/backups/` | anjir |
| External integration state | see I1 | the harness |
| anjir-installed entries (14:46 WIB) | `.git/hooks/pre-commit` gate, anjir hook entries in `~/.claude/settings.json` and `~/.codex/hooks.json` | anjir per entry, identified by a marker; the file stays with the harness or project |

Handoffs in both the DB and `docs/handoffs/` were an unresolved ownership/lifecycle question; resolved 14:43 WIB
(see "Handoff ownership" below). Neither is merged into or imported from the other automatically.

### FH split by capability

- **`doctor` (read-only health):** integrity check, DB/WAL size, stale leftovers, hook drift, external
  integration state reported under I1. Roadmap row F14 (`anjir doctor --inventory`) merges into this
  capability.
- **`backup`/`restore` (consistent recovery):** serves the recovery goals of R4. A consistent snapshot of
  operational state (SQLite backup API or `VACUUM INTO`, WAL included) has no dependency on other slices and can
  come early. The configuration recovery goal depends on the configuration domain (R2).
- **`gc` (destructive maintenance):** waits until the related lifecycle states are defined (handoff, session and
  conversation settled 14:43-14:44 WIB; occupancy waits for Seat/Occupancy). No retention or deletion rule based on
  age alone.
- **Order:** "FH before Seat/Occupancy" is not frozen. Dependencies are set per capability as above; slices FH1,
  FH2 and FH3 (14:47 WIB).

### Configuration storage: decided 10:08 WIB (was OPEN until then)

Decision: `docs/research/2026-09-30-config-storage-evaluation.md` rev 2.1 with the AD2 and AD8 amendments (see
"Storage decisions" below). The rest of this section records how the evaluation was framed.

- **Preference (not a decision):** one authoritative configuration model plus one validated Config API.
  Persistence remains OPEN. A portable textual representation is evaluated independently of internal storage.
- Options to evaluate, at least: file-backed config; SQLite-backed config; a config DB logically or physically
  separate from operational state; and whether a portable textual representation is needed independently of
  internal storage.
- Criteria: R1-R11 and I1 (migration across upgrades, portability, both recovery goals, reviewability, UI writes
  and concurrent edits, search at scale). Also: "who can help" relations touch AD8 (principals/permissions); avatars
  are binary assets.
- Prior-art input for the evaluation: `docs/research/2026-09-30-fh-config-prior-art.md` (precedence ladder,
  user layer as a patch over shipped defaults, no bootstrap variables from project files, fail loud at rest,
  effective-config dump with provenance).
- The existing contents of `state.db` are not the final configuration home just because SQLite is available.
- No storage decision row until this evaluation is proposed again and approved.

## Supersession row (user 08:19 WIB)

> ya setuju, kirim ke pm

(08:19, approves the wording of a new decisions row "FH order and config persistence revised", sent to the pm as
`m-670f6b15a75e`; the pm added it verbatim to `docs/decisions.md` on `px1` in commit `ec5fac4`. The pm confirmed
(`m-098d730fc327`) that PX1 depends only on the order part of the old row, never on the hybrid part; the old row
stays unedited as history.)

## Persona test, roster scale and agent-maintenance UI (user 08:39-08:56 WIB)

> setuju. perlu kita test dulu?

(08:39, agrees to record the persona prior art as Seat/Occupancy input; asks whether to test it.)

> ya setuju, catat di fh-discussion
> kenapa ini saya angkat sekarang? karena saya sedang mempertimbangkan roster.toml itu, kalau kita punya 230 agen kayak agency-agents itu, apakah roster.toml masih layak atau perlu dipertimbangkan masuk ke db?
> [Image #6] kedua, saya pernah bahas soal UI untuk maintain roster itu, ini ss dari aplikasi autoclaw (anjir fancy buatan glm), saya punya bayangan kira2 ui maintain agentnya kurleb kayak gitu
> anw link pilot yang tadi saya kasih salah, ini yang benar: https://github.com/qf-studio/pilot, riset ulang

(08:56. "ya setuju" approves the test plan below. Image #6 is an AutoClaw "Agent Management" screen: agent list
with a default entry agent and "Create Agent"; per agent an editable form with avatar (style presets and a
generate button), name, agent id, description, expertise tags (preset plus custom), model (with "Auto"),
workspace path, "Who can help" (an allowlist of other agents this agent may ask; everyone by default), and
delete/save.)

- **Persona test (approved 08:56):** after PX3, when seat-run metrics are in the DB. A/B on one seat (for example
  BA review), same model and task: current `roster.toml` brief vs an agency-agents-style persona; measured by valid
  findings, missed findings and cost. Run in an isolated copy; agency-agents is never installed into
  `~/.claude/agents` (its `install.sh` copies about 230 files into global tool directories and has no uninstall).
  Recorded as a research step of the Seat/Occupancy spec, not a separate slice.
- **Wrong link:** the pilot repository meant at 08:30 is `qf-studio/pilot`, not `op7418/pilot-harness`; the
  research is redone.

## R5 and R6 (user 09:03-09:06 WIB)

> kalau pengaruhnya besar untuk storage berarti harus dimasukkan sebelum evaluasi storage kan?

(09:03)

> ok, catat

(09:06, approves R5 and R6 as worded above, recorded before the storage evaluation.)

## Monitoring and API cost (user 09:08-09:21 WIB)

> soal pilot tadi ui tui nya bagus, terutama monitoring. anjir baru ada monitor quota sederhana. pilot punya lebih banyak yang bisa diadopsi.

(09:08; research in `docs/research/2026-09-30-fh-config-prior-art.md` §Pilot monitoring.)

> estimasi biaya kalau modelnya bukan sucscription tapi api based (harga token in/out per M dan cache r/w) ini belum ada di anjir, yg sekarang ada baru menampilkan sisa quota/limit subscription

(09:18; corrects the session's earlier advice "no USD estimate", which holds only for subscription lanes.)

> ya setuju, catat

(09:21, approves R7 and the monitoring open question below.)

Evidence (checked 09:18): `scripts/claude_usage.py:21-22` already sums input, output, cache read and cache write
tokens per project/model/day but applies no price; `scripts/atria-usage.py:78` reads input and output only; no
price table exists in the repository.

## Storage locations and memory (user 09:36-09:43 WIB)

> tempat untuk file data dan configurasi itu kalau di autoclaw bisa configurable, mungkin ini pendekatan lebih baik. kecuali untuk file config/db yang memang harus ditempatkan per project
> dulu pernah dibahas untuk memory, desain storage harus melihat requirment memory ini juga kan?

(09:36)

> L0-L3 itu apa?

(09:39; answered from foundation AD7: L0 raw harvested chat history, L1 extracted and fact-checked facts, L2
per-topic wiki, L3 long-term core profile, plus a "use" layer for search and injection.)

> mempalace kemarin itu kan ngga pake llm, tapi hook yang ngerecord chat turn by turn, disimpan, diindex supaya bisa dicari, gitu ngga?

(09:41; checked in the installed plugin: the `Stop` hook mines the transcript every 15 human messages plus at
`PreCompact` and `SessionEnd`, verbatim; search uses a local embedding model (`minilm`) in ChromaDB; the save hook
also makes the working agent store summaries, without fact-checking.)

> tapi keputusan memory ini belum final kan? masih ada pilot third party dulu sebelum dijalankan.

(09:43; correct: only AD7 is final, M0 decides the implementation; R9 narrowed accordingly.)

> ya setuju, catat

(09:43, approves R8, R9 as revised and the R4 amendment.)

## Storage evaluation and parallel projects (user 09:49-10:06 WIB)

> lanjut evaluasi storage

(09:49. Result: `docs/research/2026-09-30-config-storage-evaluation.md`, rev 2.1, Fable `OK` on rev 2. Summary:
product defaults as versioned read-only files in the release; installation/user configuration in a separate
SQLite `config.db`; project configuration in `.anjir/project.toml` (allow-listed keys, own `schema` field);
bootstrap `ANJIR_HOME` > `~/.config/anjir/bootstrap.toml` > `~/.anjir`; `anjir config export|import` as the
portable text form; precedence CLI > env > project file > `config.db` > product defaults; only user principals
write configuration; `state.db` records the config hash, never a copy. It needs two foundation amendments: AD2
(two anjir-owned stores by recovery goal) and AD8 (agent/persona CRUD by a paired UI principal without terminal
confirmation; UI CRUD only after FA).)

> untuk bisa jalan parallel beberapa sesi anjir PM menangani project/repo berbeda dan ngga akan salah/tertukar kirim pesan/task, apa terakomodir dengan desain tersebut. jangan cuma 2 sesi, bayangkan ada > 5 project parallel bersamaan

(10:05. Answer from code: storage places the data correctly (definitions global, seat contexts per `project_id`),
but misrouting is prevented by identity and routing, not storage. Safe today: a session's `project_id` is bound
once at registration (`anjirlib/core/sessions.py:79`) and every send checks sender, recipient and conversation
share it (`anjirlib/core/protocol.py:211-213`). Gaps: session names are globally unique and looked up by name only
(`sessions.py:31-35`), so only one live `pm` exists machine-wide; project identity is the git root-commit sha
(`sessions.py:21-28`), which merges forks, clones and worktrees of one repository and every project inside a
monorepo, and is None outside git; one `state.db` serves all projects, about 30 writers at six projects, WAL single
writer, 10 s timeout, not measured.)

> ya setuju, catat semuanya

(10:06. Approves R10, the acceptance extension and the project-identity open question. Whether "semuanya" also
covers the three pending storage decisions is not assumed: they stay recorded as a proposal awaiting an explicit
OK.)

## Storage decisions (user 10:08 WIB)

> ya, ketiganya disetujui

(10:08, approves explicitly: (1) the storage proposal in `docs/research/2026-09-30-config-storage-evaluation.md`
rev 2.1; (2) the AD2 amendment: `config.db` and `state.db` are two anjir-owned stores separated by recovery goal,
and `roster.toml` retires after a one-time import; (3) the AD8 amendment: agent/persona create, edit and delete by a
paired UI principal need no terminal confirmation, while `policy.toml` and the bootstrap file stay plain files,
terminal-only, read and hashed into `events`; UI CRUD only after FA, CLI writes first.)

> ok

(10:10, approves the wording of the decisions row "Configuration storage decided", sent to the pm as
`m-8caadbbcd42a` for `docs/decisions.md` on `px1`; the AD2/AD8 text in the foundation spec is left to the pm to
schedule after PX1, because PX1 edits the adjacent AD1 lines.)

pm reply `m-324fc92a26e1` (10:21): the row is not added to `px1`, because PX1 neither depends on nor cites
it; it is recorded on `fh-intent` in `docs/decisions.md` (appended verbatim). The AD2/AD8 text amendment of the
foundation spec is folded into the Seat/Occupancy spec (configuration/roster domain).

## Decision models, Jev and imajev (user 11:34-14:28 WIB)

> riset tentang jev atau sejenisnya dong untuk integrasi dengan anjir kira2 dimana? di mac mini ini saya install imajev, bisa dihidupkan servernya kalau dibutuhkan

(11:34)

> masalah bahasa bisa dengan peran llm untuk translate, ini sudah sering terjadi ketika pm memberi intruksi ke bagian lain atau ke subagent atau menulis sesuatu kadang pm menggunakan bahasa inggris, jadi no issue. yang perlu ditegaskan komunikasi ke imajev harus dalam bahasa inggris. imajev mungkin bisa berperan menilai pilihan solusi mana yang lebih baik? hasil test imajev di sesi lain terdokumentasi di ~/VSCode/agent-orchestrator/harness/research/2026-09-30-imajev-command-gate.md

(14:04; answer: not as a decider of "which solution is better" (no reasoning, 4096-token input, cannot verify
against code); useful as a per-criterion disagreement flag for a reviewer.)

> explore lebih dalam dong pemanfaatan imajev ini, kenapa ini ada dan booming kalau manfaatnya hanya sedikit

(14:09; the deeper research found the volume in the harness event layer, not in anjir's message layer.)

> setuju

(14:28, approves R11, the research file, and the model-tier-routing shadow pilot as a backlog item after PX3.)

## Handoff ownership (user 14:41-14:43 WIB)

> lanjut dulu, jangan commit

(14:41)

Evidence (checked 14:42): the `handoffs` table holds 15 rows (10 claimed, 4 open, 1 superseded) with a lifecycle
used by wrap and claim between sessions; three open rows from 2026-09-25/26 were never claimed ("remember.md import
2026-09-25" with no author, "memory track closed ...", "router.owner OmniRoute deployed"). `docs/handoffs/` holds
two human-written, git-tracked files cited by decisions as references (for example
`docs/handoffs/2026-09-27-pm-seat-to-codex.md`, decisions row 2026-09-27 on the pm seat).

> setuju

(14:43, approves:)

1. DB handoffs are durable operational state, owned by anjir, with a lifecycle.
2. `docs/handoffs/*.md` are project artifacts, owned by the project (git); `gc` never touches them.
3. A DB handoff may reference a Markdown path; nothing is imported or merged automatically in either direction.
4. Handoff lifecycle for `gc`: a new state `abandoned`, set only by the author, the user or the pm, never by age;
   `doctor` reports open handoffs that stay unclaimed (the three above included); `gc` may archive only
   `claimed`, `superseded` or `abandoned` handoffs, and only after a backup.

## Session and conversation lifecycle (user 14:44 WIB)

Evidence (read-only, 14:44): all 68 conversations have `state = open` since 2026-09-23, with no path to close one,
including hop-capped ones (for example `readme` 6/6, `rooms-plan-qa` 12/12); `sessions` holds 517 rows (457 at
07:25), 219 not seen for more than 3 days, with no state column (alive/dead is derived from the liveness adapter
at read time); `state.db` is 1.4 MB, so `gc` of ledger rows is about readability and correctness, not size.

> stuju

(14:44, approves:)

1. Conversations get a `closed` state: closed by an explicit action (a participant, the pm or the user) or by
   condition (hop-capped and no pending verdict, unanswered reply or open block); `doctor` reports conversations
   that meet the condition; `gc` archives only `closed` conversations, after a backup.
2. Sessions get a `retired` state: set when the adapter confirms the session is dead (liveness evidence, not age)
   and it has no open obligations; retired sessions are hidden from views; a session row is never deleted while
   messages or events reference it (provenance); only unreferenced rows may be deleted by `gc`, after a backup.
3. Occupancy lifecycle waits for the Seat/Occupancy spec.

## anjir-installed entries (user 14:46 WIB)

Evidence: `.git/hooks/pre-commit` is installed by anjir, carries the marker `# anjir-gate (B2b)` on its second line
and runs the user's `pre-commit.local` first; anjir hook entries in `~/.claude/settings.json` and
`~/.codex/hooks.json` follow the same pattern (the file belongs to the harness, the entries are installed by anjir).

> setuju

(14:46, approves a new class "anjir-installed entries":)

1. Ownership is per entry, not per file: the file stays with the harness or project (I1); entries carrying an
   anjir marker belong to anjir.
2. Ownership is proven by a marker inside the artifact, never by the path name (agency-agents pattern); an entry
   without the marker is never touched.
3. Mutation only through explicit `install`/`uninstall` commands run by the user; `doctor` only reports drift
   (missing, stale, pointing at a missing path); `gc` never touches this class.
4. User hooks are preserved (for example by chaining `pre-commit.local`, as today), never overwritten.
5. Stale Codex trust entries belong to this class only when anjir created them; otherwise they stay external
   integration state (I1), report only.

## FH slice shape (user 14:47 WIB)

> ya

(14:47, approves splitting FH by capability, recorded as three roadmap rows on `fh-intent`: FH1 `doctor` health
report plus state backup/restore, F14 `--inventory` merged, no dependency; FH2 lifecycle states plus `gc`, needs
FH1, occupancy waits for Seat/Occupancy; FH3 configuration backup/restore, needs `config.db`. Final placement is
the pm's.)

## Open questions

- Project identity (Seat/Occupancy spec): is the git root-commit sha enough, or does a project need an explicit
  id (for example in `.anjir/project.toml`) with the root sha as fallback? Test cases: fork, worktree, monorepo,
  folder without git. The session recommends an explicit id with root-sha fallback.
- Persona format for the Seat/Occupancy spec: adopt the agency-agents Markdown persona format (behavior
  profile) with operational binding kept in anjir configuration; input, not a decision (user 08:39 WIB), see
  `docs/research/2026-09-30-fh-config-prior-art.md` §Personas.
- Monitoring views, slice placement (the pm decides when building the roadmap). Input, ordered by value: (1) live
  seat board, (2) verdict/conversation flow, (3) event stream with follow mode: data already in `state.db`, can
  run in parallel with FH `doctor`; (4) usage/cost per seat and model, (5) run timeline: wait for PX3 seat-run rows
  (and Seat/Occupancy for 5). Refresh by periodic DB re-read, stdlib/ANSI like `scripts/quota`.
- Backlog (after PX3): model-tier-routing shadow pilot, see `docs/research/2026-09-30-decision-models-imajev.md`
  §Pilot; slice placement by the pm.
- Lifecycle states that `gc` depends on: handoff settled 14:43 WIB, session and conversation settled 14:44 WIB;
  occupancy waits for the Seat/Occupancy spec. Which slice implements the new states is a pm roadmap decision.
- Final roadmap placement of FH1/FH2/FH3 (pm).
