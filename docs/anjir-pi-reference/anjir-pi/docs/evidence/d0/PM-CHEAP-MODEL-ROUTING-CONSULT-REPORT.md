# PI-CHEAP-MODEL-ROUTING-CONSULT-20261015-01 — pm consult (2026-10-15 07:45 WIB). No runs.

Sources: pm memory and SO run records only (no new inference/research). "Observed" = recorded run; "expected" = untested.

## Shortlist (IDs as listed by local `pi --list-models`, 07:44 WIB)

| model | task fit | evidence | cost (observed run) |
|---|---|---|---|
| `kenari/deepseek-v4-1-flash` | multi-file code tasks from a precise brief; measurement/probing | Observed: SO Task 4 (742 OK, ~120 min, looped once on a gap), Task 5 (748 OK, 111 min, 0 questions); b06 diagnosis found the real cause but its high-thinking mode looped twice ("Let me write. Go.") until `--thinking low`. 2026-09-26 pilot: executor role. | $0.039 (T4), $0.047 (T5), b06 3 rounds ~$0.05 |
| `kenari/mimo-v2-6-flash` | same as above; asks sharp file:line questions | Observed: Task 4 DONE (742 OK, ~61 min, 3 real plan gaps); Task 5 DONE (747/748, only the known b06 timing flake), but one design deviation from spec (hook warning silenced by env markers). Shadow only, never committed. | ~$0.094+ (T4), $0.196 (T5) |
| `kenari/glm-5-3-flash` | objective screens: first-pass review, QA checklist against a report | Observed: PX5 first-pass + QA `OK`, PX7 QA report OK (its harness exited 1 after the report). 2026-09-26 pilot: QA role. Calibration 2026-09-27: no cheap model above 1/4 on the judgment brief. | not recorded here |
| `zai/glm-5.3` (Z.ai Coding Plan, subscription) | text drafting, plan/spec review | Observed: SO plan review round 4 `OK` (9.8 min, agentic); tool-less curl validation OK. | subscription quota, Lite unit=6 32% used (07:37) |

Not recommended (evidence): `kenari/qwen3-8-flash` — Task 4: no writes, 10 upstream "terminated" errors; Task 5: 3 rounds each ended on a text-only reply, no tool call; dropped by the user 2026-10-15. `kenari/gpt-6-luna` — Task 4: asked the pm to debug its own fixture, 3 rounds, not finished (and OpenAI quota is held). Atria: held by the user (slow).

Banned/excluded: kenari `*:free` (since 2026-10-04: kenari hides the upstream host, data policy unverifiable); `muse-spark-*-contributor` (trains on prompts, dev.meta.ai checked 2026-10-14 23:08); Nemotron (paid policy unknown).
Untested but listed: `kenari/muse-spark-1-3` standard (privacy OK per 2026-10-14 check; price Rp20k in / Rp80k out per 1M — not cheap), `kenari/mimo-v2-5-pro`, `kenari/glm-5-3`.

## Prices
Only point-in-time: your DeepSeek figure (Rp275/Rp550 per 1M to 19 Oct 07:00 WIB, then Rp2750/Rp5500). Others: per-run USD above from Pi JSONL `usage.cost`; list prices not re-checked (unknown). Kenari weekly balance at 07:37 not re-read.

## Private-repo input policy
Kenari paid models: the upstream host is hidden, so the data policy is NOT verifiable; the user nevertheless approved paid kenari models for SO private code (2026-10-14 23:06). Z.ai: policy not verified (unknown); routing approved by the user 2026-10-11. Treat both as user-accepted risk, not checked policy.

## Launch mechanisms (existing, pm-run, permitted today)
- `pi -p --mode json --session-dir <dir> --model <id> "<prompt>" < /dev/null` (used for all SO runs); `-c` for round N; `--thinking low` stops DeepSeek loops.
- Tool restriction: `--no-tools` / `--tools read,bash` allowlist / `--no-mcp --no-extensions --no-skills`. This is not OS containment.
- Caps: Pi has NO output-token flag; enforce by wall-clock (`timeout`), round cap (3), and scoring cost from JSONL. Tool-less + `max_tokens` exists only via direct HTTP, which the classifier blocks for the pm (needs a user-approved wrapper + allow rule).

## Cheap delegation from Pi without an Opus consult per microtask
No existing route avoids one pm (Opus) turn per Pi message: the bridge delivers into the pm session. Cheapest today: Pi batches several microtasks into ONE request file, the pm launches them as headless cheap runs in one turn and writes results to the outbox. Pi itself running cheap models on the VPS would avoid Opus entirely, but whether the VPS Pi has kenari credentials is unknown.

Envelope template (one per microtask, many per request):
```
task_id: <ID>
model: <one of the shortlist> | thinking: low
tools: none | read-only (read,bash) ; cwd: <scratch clone path>
inputs: <file paths + sha256> (no secrets, no transcripts)
output: <file path>, <= N words, format <...>
deadline: <minutes> ; rounds: 1 ; no retry/fallback
check: <script/command the pm runs to accept/reject>
```
Gates: the user's 07:36 WIB authorization covers running Pi's requests; classifier denials, installs/deletes and settings stay gated. Decisive review and architecture/security choices stay on an independent strong model (Opus gate), never on a cheap screen alone.
