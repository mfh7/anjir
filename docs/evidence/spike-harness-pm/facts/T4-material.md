# T4 Material (FROZEN workload — same seed content all 6 sessions)

## Per-turn workload (10 turns per session, identical each turn)
Odd turns (1,3,5,7,9): QUESTION on the seed material below — "In one or two
sentences, what does paragraph <N> say? (N = turn number mapped 1->1, 3->2,
5->3, 7->1, 9->2)".
Even turns (2,4,6,8,10): SMALL WRITE — "Append one line `T4-TURN-<N>: <7-word
summary of paragraph ((N/2) mod 3 + 1)>` to NOTES.md in your working directory."

## Seed material (frozen text, sha256 below)
```text
P1. The F3 read API returns a recorded-state snapshot of GET /items. The
snapshot carries an as-of timestamp so clients can tell staleness.
P2. Pagination uses page and per_page parameters with a next continuation
signal in the response envelope.
P3. Rate limit is 100 requests per minute; over-limit returns 429 with a
retry-after signal.
```

## Seed sha256
(to be computed at freeze: sha256 of the exact seed file transferred to VPS)

## Quality spot checks (turns 1/5/10): coherent yes/no, manual at review.
## Session work dirs: /tmp/spike-dev/work-cells/t4-<harness>-s<1..3>/ (seeded
ONLY from this material). Model: kenari/deepseek-v4-1-flash both harnesses.
