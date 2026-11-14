# S6-Plafon — Atria ceiling mapping [DEV-RUN]

## Measurement method (review-8-B + review-9 decided BEFORE probing)
- Provider count endpoint: NONE (404 on `/v1/tokenizer/count`,
  `/v1/count-tokens`; `/v1/models` 200 lists `Atria-Dawn-Preview` — auth works).
- Estimator: tiktoken 0.14.0 `cl100k_base` in dev venv
  (`/tmp/spike-dev/work-pi/tokvenv/`) run on EXACT payload files. Calibration:
  validation probe EST 6013 vs provider VERIFIED 6025 (0.2%); 150K EST 150001
  vs VERIFIED 150013 (0.008%); 165K/180K/200K/220K/250K all ±12 tokens.
  Estimator UNCERTAINTY: ±0.2% (worst observed). Filler BPE rate ~12.0
  tok/rep on long strings (NOT 4 chars/token — the n×4 heuristic overshoots
  ~20%; corrected by direct measurement, recorded here).
- Authoritative: response `usage.prompt_tokens` on success (VERIFIED).
- Credential: `-H @<(printf 'Authorization: Bearer '; tr -d '\n' < keyfile)`
  (process substitution — no argv, no temp file, no log; `ps` check clean;
  `tr -d` strips key trailing newline). Content-Type application/json +
  `--data-binary @path` (byte-exact). Payloads python-built + `json.load`
  validated.

## Probe rows (output budget 16, 0 retries needed, key atria-oc.key)
| target | EST | VERIFIED prompt_tokens | HTTP | error | verdict |
|--------|-----|------------------------|------|-------|---------|
| ~5K (validation) | 6013 | 6025 | 200 | none | SHAPE+AUTH OK |
| 150K | 150001 | 150013 | 200 | none | PASS |
| 165K | 165001 | 165013 | 200 | none | PASS |
| 180K | 180001 | 180013 | 200 | none | PASS |
| 200K (extension) | 200005 | 200017 | 200 | none | PASS |
| 220K (extension) | 219997 | 220009 | 200 | none | PASS |
| 250K (extension) | 249997 | 250009 | 200 | none | PASS |

Extension beyond plan's 150/165/180 justified: all three plan probes PASSED,
leaving NO rejected bound — without extension the "ceiling" would be
unbounded-below. Stopped at 250K: sufficient headroom proven for any Anjir
PM session (plan needs successful bound + margin, not the true ceiling);
higher probes burn quota without decision value.

## Prior contradiction (recorded honestly)
Plan priors (135K success / ~207K `not_found_error`) do NOT reproduce on this
endpoint+key: 220K and 250K both HTTP 200. Possible causes (NOT adjudicated):
different key tier (dev `atria-oc.key` vs the key used for priors), endpoint
behavior change, or the prior failure being request-shape-related (review-7-B
warning validated in hindsight). Conclusion: NO REJECTED BOUND observed in
this spike → ceiling reported as ">250K VERIFIED" (lower bound only), NOT a
precision number. The old 70/80-of-256K PX5 thresholds are still INVALID, but
their replacement is now "no ceiling pressure below 250K" rather than a new
ceiling figure.

## Safety margin + thresholds (review-8-B range rule applied)
- Successful lower bound (VERIFIED): 250009 prompt tokens.
- Rejected bound: NONE observed → margin computed against the VERIFIED lower
  bound only: 80% × 250009 ≈ 200K (conservative operating ceiling for
  refresh/gate design). Certainty: ESTIMATE-WITH-ONE-SIDED-BOUND (true ceiling
  higher, unknown how much).
- Recovery behavior at ceiling: UNOBSERVED (no rejection hit) — recorded as
  gap, not as "recovers fine". Port slice MUST still probe-to-rejection once
  (with abort criteria) to characterize recovery; this spike does not claim it.
- Refresh/gate numbers: no ceiling pressure below 200K operating bound;
  ANJIR refresh thresholds can treat 200K as the planning figure (annotated
  ESTIMATED-one-sided, source: this file).

## Quota (S6-Plafon total)
Validation 6K + 150K + 165K + 180K + 200K + 220K + 250K ≈ 1.17M prompt tokens
+ 7×16 completion. No 429, no timeout (max response well under limits).
