# PI2 first-pass review (GLM 5.3 Flash) round 1

Reviewed: `git log --oneline 80dcba0..1898433` (4 commits; diff `git diff 80dcba0..1898433`, 5 files:
`anjirlib/core/adapters.py` +27/−5, four test modules +256 lines). Plan `docs/plans/2026-10-16-anjir-pi2.md`
rev 3, intent `docs/intent/pi2.md`, PI1 spec `docs/specs/2026-10-15-anjir-pi1-design.md` §§3.2–3.3 (R4 wire/ack),
`pi-extension/anjir.ts` (read-only), `docs/evidence/pi2/pr-1-sol.md`, `docs/evidence/pi2/pr-2-glm.md`,
developer report `devrun-facts/dev/DONE.md`, `devrun-facts/dev/dev-mutation.txt`, pm gate
`devrun-facts/gate-18984335491c-3.txt` (Ran 811, RESULT: pass, frozen pass, containment override recorded in
`gate-override-dev.txt`), `devrun-facts/release-vps-capture.md`. Checks I ran in this copy (no git writes, no
install, no network, `< /dev/null` on every command):

- `~/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests -p test_pi_adapter.py` → Ran 12, OK (53 s).
- same for `test_notices.py` → Ran 36, OK; `test_occupancy.py` → Ran 35, OK; `test_handoffs.py` → Ran 53, OK.
- `python3` regex probe of `_SIDE_HEAD_RE` over 12 head shapes (heads with extra tokens, missing `]`,
  `[anjir notice msg_id=]`, `[anjir handoff seat=]`, `[anjir]`, `[anjir noticed seat=pm]`, text after `]`
  without a newline): all non-producer shapes return `None`; the three producer shapes parse; a head with
  trailing text and no newline still parses with the text captured into the header.
- Diff of old vs new adapter: socket/framing/deadline/ack code byte-identical apart from the `header`
  variable, exactly as the plan's Task 1 requires.

## Findings

### 1. minor — a `to=` value containing `]` corrupts the derived notice id and header
- **file:line:** `anjirlib/core/adapters.py:131` (`_SIDE_HEAD_RE`), `:135` (`return m.group(0) + " ", nid`).
- **Evidence:** The notice alternative is `notice msg_id=([^ ]+)[^]]*` — it captures everything up to the
  first `]`, so a head such as `[anjir notice msg_id=m-1 a=]x]` yields `nid == "m-1"` and
  `m.group(0) == "[anjir notice msg_id=m-1 a=]"`, i.e. the header cuts the real head short and the id is
  taken from a truncated head. This is not a real anjir producer shape today — `notices.py:171` and `:202`
  emit `to=<target>` where target is a session name — so the trust-boundary impact is limited to a
  hand-written or future text that happens to reach `Pi.deliver` with a `]` inside the head. The conv
  branch has the same theoretical looseness (pre-existing, unchanged), so this does not reopen an old
  behavior; the plan explicitly rejected generic `[anjir …]` acceptance (C4) and this head class is the
  slice's subject, so the pin is fair.
- **Fix (reviewer proposal, not routed):** anchor the notice alternative to the producer shape, e.g.
  `notice msg_id=([^ ]+) to=([^]]+)\]` with the id taken from group 1 and the header from the full match;
  or pin the exact producer heads with a negative character class on `msg_id` (`([^]\s]+)`).

### 2. minor — a malformed notice head (trailing `]` missing) falls to the generic refusal, not the notice id path
- **file:line:** `anjirlib/core/adapters.py:131`, `:201-207` (`deliver`).
- **Evidence:** From my probe: `"[anjir notice msg_id=m-1"` (no closing `]`) does not match `_SIDE_HEAD_RE`,
  so `deliver` raises `AnjirError("pi deliver needs an anjir envelope head")` (adapters.py:205). That is the
  existing refusal contract (R3) and is safe, but the three head classes have asymmetric tolerance: a conv
  head missing its trailing space still parses (`_PI_HEAD_RE` requires only `msg_id=([^ ]+) `), a notice
  head missing its `]` is refused, and a handoff head with trailing text and no newline
  (`"[anjir handoff seat=x@p]no newline"`) parses with the trailing text swallowed into the header. None of
  these is producer-generated today; recorded as a boundary-behavior note, not a defect.
- **Fix (reviewer proposal, not routed):** none required for this slice; if hardened later, do all three
  alternatives in one regex revision with a shared pin test (extend n02 with a malformed-notice-head row).

### 3. minor — id-uniqueness for profile/handoff heads is asserted only for two consecutive calls, and only in n01
- **file:line:** `tests/test_pi_adapter.py:827-830` (repeated-profile distinct-id assertion, n01);
  `anjirlib/core/adapters.py:143` (uuid source).
- **Evidence:** n01 delivers the identical profile twice and asserts `got[4]["id"] != got[5]["id"]`, which
  is the plan's R2 "fresh per-call random id" pin and kills the constant-id mutant. It does not and cannot
  statistically pin 48-bit collision resistance; the plan already records that as an accepted residual risk
  ("Assumptions and residual risks"), consistent with `envelope.new_msg_id` (`envelope.py:8-9`), and the
  `head:` namespace is disjoint from `m-` producer ids (`envelope.py:8-9`), so the extension's
  dedup (`anjir.ts:88` `seenIds.has(d.id)`) never cross-suppresses a notice or conv id. No action needed;
  recorded so the reviewer record is explicit that the strength is mechanism-level, not distributional.
- **Fix:** none.

### 4. minor — `test_n02_head_classes` uses `subTest` for the three refusal inputs
- **file:line:** `tests/test_pi_adapter.py:781-785` (the `for bad in (...)` loop with `subTest`).
- **Evidence:** With `subTest`, a regression that keeps one of the three refusals (e.g. `""` refused but
  `None` accepted) reports one subtest failure while the test still reports as one failing method — fine —
  but a mutant that skips the refusal path entirely (`side = "", "unknown"`) makes all three subtests fail
  and then also fails the later conv assertion (4 failures, the developer's mutant-refusal row and plan
  review round 2 finding 2 both record this), so the kill property is intact. `subTest` here is a
  readability choice the plan's mutation row already anticipated; no evidence weakness.
- **Fix:** none.

### 5. minor — n03/n04 depend on an implicit `flush_notices`-to-Pi identity chain that no test pins at the adapter level for the handover path
- **file:line:** `anjirlib/core/handover.py:291` (the one anjir-originated `deliver` caller with headless
  text), vs `anjirlib/core/adapters.py:201-207`.
- **Evidence:** Plan review round 2 finding 1 (pr-2-glm.md) already names this: handover notices
  (`handover.py:150,253,347,447,484` texts, delivered at `:291` with no anjir head) still raise
  `AnjirError` for a Pi recipient, are caught (`handover.py:292-294`), and retry forever — the same
  user-visible defect class the intent names (`m-af90476b64ac`), surviving in an adjacent producer. The
  intent's binding scope is notice + profile + handoff only, so this is not a scope violation by the
  developer, and pr-2's disposition was "roadmap backlog row, not PI2 work". What is missing now is the
  record itself: `docs/roadmap.md` contains no PI2/handover-notice backlog row (my `grep -n 'PI2\|pi2'
  docs/roadmap.md` returns no matches), and Tasks 5–6 (docs/retro) are pm-owned and not yet run, so the
  disposition currently lives only in an evidence file. The plan's Task 6 (pm) will write the retro; this
  finding is a reminder that the disposition must be carried, not lost in an evidence file that the retro
  cites but does not quote verbatim.
- **Fix:** when the pm runs Task 6, record the handover-notice-to-Pi case as a roadmap backlog row (or
  explicitly in the retro's ambiguities) so the accepted finding has a durable home.

### 6. minor — the 811 gate evidence is a frozen pass whose containment override is an allowlist, not a proof
- **file:line:** `devrun-facts/gate-18984335491c-3.txt:1-13` (containment block, exit 1 → override),
  `:353` (`Ran 811 tests in 178.309s`), `:428` (`RESULT: pass`); `devrun-facts/gate-override-dev.txt`
  (7 allowlisted tokens, each with an owner reason naming the stored dev brief).
- **Evidence:** The gate's containment scan exits 1 (expected — the gate script's allowlist does not know
  the dev brief's path tokens), and the pm overrides it with a per-token owner map. The suite itself ran in
  a fresh clone at REF `18984335491c` (matching `1898433`), `env -i`, and passed 811; the frozen-item
  scanner also passed. The override is a pm-owned process artifact with recorded owners; nothing in the
  code or tests depends on it. I re-ran the four changed modules in this copy and got the same green
  counts. No defect; recorded because the review record should state that the gate's containment claim
  rests on the recorded override, which the §2.6 process rule accepts when owners are named — they are.
- **Facts not verified by this seat:** live Pi injection/TypeScript runtime, busy-turn queueing of a
  system head, real-extension dedup of `head:` ids, VPS behavior — brief-forbidden; QA-owned per plan
  Task 5. The developer's full-suite logs (`task1-full.err` … `task4-full.err`) and the plan's own
  `.devrun/pi2/dry/` author logs were not present in this clone (developer report says so); I accepted the
  pm's fresh-clone gate as the count evidence instead, which is the pm's obligation per plan Task 5.
- **Fix:** none for the code; pm carries the override record forward as usual.

## What the tests pin, and what they leave unpinned (test-strength note)

Pinned by execution: refusal of headless text incl. `""`/`None` with a live accepting endpoint (n02);
conv id/header unchanged (n02, and the p04 mutant); release-notice/waive/profile/handoff id and header
shapes (n01); per-call distinct ids for identical id-less text (n01); ack-only `sent` with the existing
absolute deadline on a system delivery (n01, no-ack injector); real `flush_notices` → real `Pi.deliver` →
socket row with back-reference and unchanged hops (n03); NOTICE_RATE suppression and 301 s re-flush with
notice back-references (n04); real `send_profile` → socket with `profile_sent`/no `profile_failed` (n07);
real `_deliver_seat_handoff` → socket with `claimed` state and no failure event (n08). Five manual mutants
kill each pinned mechanism (dev-mutation.txt; plan review round 2 re-executed all five and the 811 full
suite). Left unpinned by design/scope: TypeScript runtime behavior (QA), handover-notice path (out of
scope, finding 5), 48-bit id collision probability (accepted residual risk, finding 3), and extension-side
`seenIds` growth from per-call random ids (bounded by session lifetime; `head:` ids can only accumulate
one entry per profile/handoff delivery — no unbounded duplicate risk since each delivery has a fresh id
and the extension acks-and-dedups on the id alone, `anjir.ts:88`).

## Verdict summary

Production surface is exactly `anjirlib/core/adapters.py` (+27/−5) as the plan's Architecture requires;
`pi-extension/anjir.ts`, `envelope.py`, `notices.py`, `occupancy.py`, `handoffs.py` are byte-identical to
the base (my `git diff 80dcba0..1898433 --stat` over those paths is empty). No baseline test line changed
(`git diff 80dcba0..1898433 -- tests/ | grep '^-'` is empty apart from `---` headers). Conv parsing, the
10 s absolute deadline, the 65536-byte line limit, the byte-exact ack check
(`ack.get("ok") is True and ack.get("id") == msg_id`), and the refusal message are preserved verbatim. R1–R4
are satisfied on the evidence; no blocking or major finding.

OK

## pm answers (2026-10-16 23:30 WIB, pm seat, Opus 5.5)

Run: `glmf-fp1-pi2`, kenari `glm-5-3-flash`, `r-cb2e502f866c`, 22 min, exit 0. Verdict `OK`, 6 minor, 0 blocking.

1. Accepted as a boundary note, no code change in PI2. Both producers (`notices.py:171`, `:202`) emit `to=<session name>`; no producer emits `]` inside the head. Carried with finding 5 into one roadmap backlog row (Pi head hardening + handover notices to Pi).
2. Accepted as a note; refusal (R3) is the safe side. Goes in the same backlog row (one regex revision, shared pin test).
3. Agreed; accepted residual risk already in the plan. No action.
4. Agreed; kill property intact. No action.
5. Accepted. Task 6 writes the roadmap backlog row "handover notices to Pi" and the retro quotes the disposition.
6. Agreed; override owners recorded in `.devrun/pi2/facts/gate-override-dev.txt`. Final gate re-runs at release.
