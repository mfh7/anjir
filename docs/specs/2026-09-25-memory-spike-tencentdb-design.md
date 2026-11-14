# Spike: TencentDB Memory Core (no proxy) vs self-built pipeline for ANJIR memory

Status: draft rev 3.3, 2026-09-25 (rev 3.3: Luna Maya: explicit cost ceilings for the full corpus and monthly running cost) (rev 3.2: Luna Maya rev 3 review: B+ measured like A, an outcome for every combination) (rev 3.1: Luna Maya rev 2 review: approval order before any byte leaves, results as indications) (rev 2: Fabian `m-581d6fe4937f`: secret redaction gate, provider terms, audit copy, extra metrics; rev 3: Luna Maya `m-3927283c78f6`: B+ always runs, an inconclusive outcome, sampling fixed in advance, per-session review, fixed identities). Author: Claude Code (`claude-opus-5-5`, seat `pm`). Requested by the user (2026-09-25 20:34, "tulis spec rev 10 & 11 dan juga rancangan spike"). Parent: `docs/superpowers/specs/2026-09-25-anjir-foundation-design.md` AD7 (rev 11).

**Approval scope:** this document is a design only. Running the spike needs a separate, explicit approval from the user, because it:
- installs npm packages in a scratch directory;
- runs a local service;
- spends LLM tokens;
- sends a sample of personal chat history to an LLM provider.

## 1. Question

The user wants long-term knowledge that does not get lost: harvest → raw → summary + fact check → wiki → searchable and used by agents. brain-poc already does the harvest step (L0, 1299 sessions). The expensive steps are unbuilt: L1 facts, L2 wiki/scenarios, L3 core, and search. The last attempt was manual and was parked in 2026-07 because it cost too much.

**Does TencentDB Agent Memory's Memory Core, run alone without its proxy and fed from our raw corpus, produce usable facts and search at a cost we accept, so that ANJIR adopts it instead of building L1-L3 and search itself?**

## 2. Facts this rests on (verified 2026-09-25)

- Memory Core runs standalone.
  - Source: TencentDB-Agent-Memory `MemoryCore/README.md`, default branch `feat/server_team`.
  - It needs Node >= 22.16. Node v22.23.3 is installed at `/opt/homebrew/opt/node@22/bin/node`.
  - It listens on `127.0.0.1:8420`, and uses "SQLite, local files, and in-process state".
  - It "Disables remote embeddings by default and uses BM25 retrieval".
- Ingest without the proxy, per `MemoryCore/v3-api-memorycore-doc.md`:
  - `POST /v3/conversation/add` writes L0 and asynchronously triggers the L1 pipeline (`notifyPipeline`, doc line 111); L2/L3 follow in `pipeline-worker.ts`.
  - Auth: `Authorization: Bearer <KERNEL_AUTH_TOKEN>` (when configured) and `x-tdai-service-id`.
- Search without the proxy:
  - `POST /v3/conversation/search` (L0);
  - `POST /v3/atomic/search` (L1, scored items);
  - `/v3/scenario/ls` and `/read` (L2 listing);
  - `/v3/core/read` (L3).
- The LLM is configurable: `MEMORY_LLM_BASE_URL` / `TDAI_LLM_BASE_URL`, OpenAI or Anthropic protocol, no hardcoded model. The L1/L2/L3 prompts are in `MemoryCore/src/core/prompts/` and are written in Chinese.
- License: the root `LICENSE` says "TencentDB Agent Memory is licensed under the MIT" (GitHub's `NOASSERTION` is a detection artefact).
- The wiki (`MemoryKnowledge`, LLM-Wiki) is a **separate** document-ingestion service. It is **out of scope** here: the spike tests the chat-memory pipeline, L0-L3.
- The open issues #715, #672 and #1469 concern the proxy and cross-team access. The spike runs neither the proxy nor teams.

## 3. Arms

- **A: TencentDB Memory Core.**
  - A scratch checkout at a pinned commit, `npm ci`, run on 127.0.0.1 with a data dir inside the scratch folder.
  - The LLM is the user's OmniRoute gateway (OpenAI-compatible), with one cheap model fixed for the whole spike.
  - Sessions are ingested with `POST /v3/conversation/add`, one call per session.
  - Measurement starts after the pipeline has drained (`/health` `pipelineWorker` idle).
- **B: DIY baseline**, the design recommended by `docs/research/2026-09-25-memory-recall-alternatives.md`:
  - SQLite FTS5 (BM25) over the same raw sessions, no LLM;
  - one small script in the spike folder.
- **B+: the self-built pipeline we would actually build.** B plus one LLM pass per session with the same model as A: extract facts as short atoms, each with its source line, and index the atoms in the same FTS5 table. **B+ always runs** (Luna Maya rev 1, 1). Without it, a failed A would lead to "build ourselves with LLM distillation" without that option ever being tested. B (no LLM) stays as the floor.

## 4. Corpus and answer key

- **Sample:** 40 raw sessions from `brain-poc/raw/`, fixed before any arm runs (Luna Maya rev 1, note 3):
  - drawn only from the sessions that the 110 wiki pages cite in `sources:`;
  - limited to the domains `dev`, `homelab`, `network`, `apps` and `sap`;
  - 8 per domain, chosen by `random.Random(20260925)` over the sorted candidate list;
  - the list is frozen in `.scratch/memory-spike/sample.txt`.

  Excluding `health`/`personal` does not guarantee that nothing personal or third-party is sent (Luna Maya rev 1, note 1). So every redacted session is also read once by pm for personal or third-party data (names, addresses, customer data), and anything found is masked or the session is replaced. **The user approves the final 40-session list and the redacted bytes in `sent/` before arm A or B+ runs.**
- **Answer key: 25 questions**, taken from the 110 hand-written `brain-poc/wiki/` pages whose `sources:` point into the sample. Each question gets:
  - the expected fact;
  - the source session.

  The questions are written before either arm runs, and frozen in a file.
- **Hallucination probe:** 10 extra questions whose answer is *not* in the sample. The correct result is "not found". (10 instead of 5, so that one false positive is 10 %, not 20 %.)
- **Secret redaction gate (Fabian rev 1, blocking):** Claude Code and Codex transcripts contain command output, file contents, environment variables and sometimes credentials, and excluding `health`/`personal` does not remove those. Before any session reaches an LLM (arm A or B+):
  1. Redact the sample. pm has not verified whether brain-poc's harvest already redacts: step 1 of §7 checks the normalizers. If they do not, a spike-local redactor masks known secret patterns and long high-entropy tokens.
  2. Scan the redacted sample with `rg` for `AKIA[0-9A-Z]{16}`, `sk-[A-Za-z0-9_-]{20,}`, `ghp_`/`gho_`/`github_pat_`, `xox[bp]-`, `Bearer [A-Za-z0-9._-]{20,}`, `-----BEGIN [A-Z ]*PRIVATE KEY-----`, `password\s*[=:]`, `api[_-]?key\s*[=:]`, and `.env`-style `[A-Z_]{4,}=\S{16,}` lines. **Zero hits is the gate.** A session that cannot be cleaned is dropped from the sample and replaced.
  3. Keep the exact bytes that are sent in `.scratch/memory-spike/sent/`, one file per session, so that everything that left the machine can be audited.

## 5. Measurements

The same measurement for both candidates, A and B+; B is the floor (Luna Maya rev 3, 1).

| Metric | A (Memory Core) | B+ (FTS5 + LLM atoms) | B (FTS5 only) |
|---|---|---|---|
| recall@5: the expected fact appears in the top 5 results | `/v3/atomic/search`, falling back to `/v3/conversation/search` | FTS5 over atoms, falling back to FTS5 over sessions | FTS5 over sessions |
| atom quality: 30 random atoms, each judged correct / partial / wrong / unsupported against its source session | L1 atoms | B+ atoms | n/a |
| hallucination probe: false "found" among the 10 | yes | yes | yes |
| LLM tokens and cost per session ingested (from gateway logs) | yes | yes | 0 |
| projected monthly cost for daily harvest (§7 step 4) | yes | yes | 0 |
| wall time to ingest 40 sessions | yes | yes | yes |
| RSS and disk at rest and during ingest | Node service | Python script + SQLite file | same as B+ without LLM |
| search latency p50/p95 over the 35 queries | yes | yes | yes |
| setup time until the first successful search | yes | yes | yes |
| lag from ingest until a session's first atom is searchable | yes (async pipeline) | yes (atom pass) | immediate |
| atom language and readability (A's prompts are Chinese; the corpus is Indonesian/English) | yes | yes | n/a |
| re-ingest: the same session added twice, duplicate atoms counted | yes | yes | yes |
| portability: L1-L3 or atoms exportable to plain files | yes | yes (native) | n/a |

The atom judgment cannot be blind, because both candidates' atoms carry their own formats. It uses two independent judges, one reviewer seat (Luna Maya or Fabian) and pm, each checking against the source session. When they disagree, the atom is "unsupported". (Fabian rev 1, 7)

## 6. Decision rule (fixed before running)

With 25 questions, 10 probes and 30 atoms per candidate, this is an exploratory pilot. The report states its results as indications, not firm estimates (Luna Maya rev 1, note 3; rev 2 note).

**A candidate (A or B+) is viable when all of these hold:**
1. recall@5 is at least 10 points above B, so the LLM layer adds something;
2. at least 85 % of its atoms are correct or partial, and at most 5 % are unsupported;
3. at most 1 of the 10 hallucination probes returns a false "found";
4. the projected cost for the full corpus (1299 sessions) and the projected monthly running cost stay within ceilings (b) and (c) that the user approves in §9 before the run;
5. RSS at rest is at most 2 GB (it must fit the Oracle A1 VPS, 12 GB, with margin).

**Outcomes, covering every combination (Luna Maya rev 3, 2):**

| A viable | B+ viable | Outcome |
|---|---|---|
| yes | yes | recall@5 of A ≥ B+ + 10: **adopt A**. B+ ≥ A + 10: **build B+**. Otherwise **inconclusive**: the report names the one next measurement that would decide (for example 100 sessions), and nothing is adopted. |
| yes | no | **adopt A** |
| no | yes | **build B+** |
| no | no | **no viable candidate**: nothing is adopted. B (plain FTS5 search over raw) is the interim search. The report lists which criterion failed for each, and whether a different model or prompt is worth one more round. The redesign needs its own spec. |

## 7. Steps (after approval)

1. Check whether brain-poc's normalizers redact secrets (read the code). Freeze the answer key (25 + 5 questions) and the 40-session sample list in `.scratch/memory-spike/`, before either arm runs. Redact the sample, pass the zero-hit secret scan (§4), and write the audit copy to `sent/`.
2. Arm B and arm B+: build the FTS5 index (B+ after the LLM atom pass) and run the 35 queries (25 + 10).
3. Arm A:
   - pinned checkout and `npm ci` in `.scratch/memory-spike/tdb/`;
   - start the service with `.env` pointing at OmniRoute, and fixed identities (Luna Maya rev 1, note 2): one `team_id`, `agent_id` and `user_id` for the whole spike, sent with every call, so that nothing falls into the `default` bucket. The smoke test checks where the data lands (the data dir and the rows);
   - ingest the 40 sessions;
   - wait until the pipeline is idle;
   - run the 35 queries;
   - sample 30 atoms;
   - record tokens, RSS, disk and timings.
4. Judge the atoms, fill in the table, apply §6, and write the report `docs/research/2026-09-XX-memory-spike-result.md`. The report includes a **monthly running-cost projection** for daily harvest (average sessions per day from `brain-poc/stats/harvest_state.json` × tokens per session): that recurring cost is what the user's build-versus-adopt question is about, not the cost of the spike. (Fabian rev 1, 8) The projections come from 40 sessions that the wiki cites, which may not be typical of the corpus, so the report labels them indicative when it compares them with the ceilings (Luna Maya rev 3.3 note).
5. Stop the service. Keep the scratch data until the user decides; nothing is deleted without approval.

## 8. Constraints

- Everything local on the Mac mini, bound to 127.0.0.1, in `.scratch/memory-spike/`. No VPS, no proxy, no Knowledge service, no global config, and no change to Claude/Codex.
- The only data leaving the machine is the 40-session sample, sent to the LLM model chosen in step 3 through OmniRoute.
- A token budget cap is set in OmniRoute or in the run script; the run stops when it is hit.
- The spike's code is throwaway and is not merged into ANJIR. Only the report and the decision are kept.

## 9. What the user must approve before running

1. Installing TencentDB Memory Core's npm dependencies in a scratch folder, and running it locally.
2. The LLM provider and model, and **three cost limits**: (a) the spike budget for about 40 sessions; (b) the ceiling for a one-time ingest of the full corpus (1299 sessions); (c) the ceiling for the monthly running cost of daily harvest. (b) and (c) are the thresholds criterion 4 in §6 uses (Luna Maya rev 3.2). The provider must state that API data is not used for training and is not retained beyond abuse monitoring; pm names the provider, the model and a link to its data policy before the run (Fabian rev 1, 1b). After the approval, the run stops once after the first 3 sessions to show the measured cost against the budget.
3. Sending the 40-session sample to that provider: redacted, secret-scan clean, without `health`/`personal`, and with an audit copy kept in `sent/`.

**Order (Luna Maya rev 2, 2):** pm prepares the manifest (`sample.txt`), the redacted bytes in `sent/`, and the provider, model and data-policy link, with nothing sent anywhere yet. The user reviews all of it and gives one explicit approval covering items 1-3. Only then does the first byte go to OmniRoute or the provider.
