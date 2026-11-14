# PI2 code review (Sol) round 1

1. **minor — Side-head captures can consume a closing bracket and subsequent body text.**
   - **Component / file:line:** Pi system-head parsing, `anjirlib/core/adapters.py:131–143`; boundary-test coverage, `tests/test_pi_adapter.py:829–844`.
   - **Evidence:** The profile/handoff captures use `([^ ]+)`, which excludes only literal spaces, not `]` or newlines. For `[anjir profile seat=pm]\nbody]`, the parser therefore takes the last bracket as the head terminator, includes body text in `header`, and derives the id from `pm]\nbody` rather than `pm`. This also applies to the handoff alternative. The notice alternative accepts a head without its producer's `to=` field. n02 checks plain/empty/None inputs but does not pin these malformed or ambiguous head boundaries.
     Command run in this copy:
     ```sh
     ~/.anjir/venv/bin/python -B -c 'from anjirlib.core.adapters import Pi; h, i = Pi._side_head("[anjir profile seat=pm]\nbody]"); print(repr(h)); print(repr(i.split("#")[0]))' < /dev/null
     ```
     Output (also retained in `devrun-review/greedy-head.txt`):
     ```text
     '[anjir profile seat=pm]\nbody] '
     'head:pm]\nbody'
     ```
   - **Boundary / severity:** Non-blocking under the approved producer-failure model in `docs/intent/pi2.md` and plan revision 3 R1–R4. The real profile producer inserts `Your seat in this team...` immediately after the head, and the handoff producer inserts its established source delimiter; these prevent this particular greedy extension past the head. Arbitrary hostile heads are not an additional PI2 acceptance requirement. This is a concrete parsing-hardening issue, not a failure of the delivered notice/profile/handoff callers. The first-pass review's missing-bracket refusal, statistical-uniqueness limitation, `subTest` usage and gate override are not independent code defects; none warrants another finding. Its broader head-hardening follow-up covers this issue, but its description does not identify the greedy seat capture demonstrated here.
   - **Fix:** In the already-dispositioned head-hardening follow-up, exclude closing brackets and whitespace from captured ids/seats (for example `[^\s\]]+`), constrain the notice suffix to the intended producer grammar, and add boundary tests with a later `]` in the body. Assert that valid headers stop at the first head terminator and that malformed heads are refused before endpoint access. No PI2 scope expansion is required to clear this review.

OK

## pm answers (2026-10-16 23:28 WIB, pm seat, Opus 5.5)

Run: `sol-cr1-pi2`, `openai/gpt-6.1-sol` via Pi, `r-2bd94a7cf44b`, 1.9 min, exit 0, copy at `83b8254`. Verdict `OK`, 1 minor.

1. Accepted, no PI2 code change. pm probe on the real producer shapes (`occupancy.py:731` profile head + `_PROFILE_INFO`, `handoffs.py:581` handoff head + `<past-session-memory …>`): `_side_head` returns `'[anjir profile seat=pm] '` / `head:pm` and `'[anjir handoff seat=pm@abc] '` / `head:pm@abc`, so the greedy capture does not reach a producer head. Added to the same roadmap backlog row as first-pass findings 1, 2 and 5 (Pi head hardening: exclude `]` and whitespace from ids/seats, producer grammar for notices, boundary tests with a later `]`).

Code review verdict `OK`; QA next.
