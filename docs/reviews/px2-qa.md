# PX2 QA (Luna Maya seat, GLM via codex-p zai-codex)

## Round 2 (2026-09-30, fresh clone qa-px2-2, HEAD d3960c6, full access)

OK

The two literal §4 Point 12 gates now pass in this QA environment:

```text
HOME=<clone>/.home env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests < /dev/null
exit 0
Ran 647 tests in 84.804s
OK

HOME=<clone>/.home CLAUDE_CODE_SESSION_ATTENDED=0 python3 -m unittest discover -s tests -t tests < /dev/null
exit 0
Ran 647 tests in 77.597s
OK
```

The focused session gate also passes:

```text
HOME=<clone>/.home python3 -m unittest discover -s tests -t tests -p test_sessions.py < /dev/null
exit 0
Ran 7 tests in 0.676s
OK
```

`HOME` was set to a directory inside this disposable clone before expanding the literal commands, so test/runtime caches could not write outside the QA writable root. Evidence is in `.devrun/px2/qa-round2/{suite-env-i,suite-attended0,test_sessions}.{log,exit}`.

The only implementation-facing change since Round 1 (`00c4efe → d3960c6`) is the code-review N3 boolean-token test case plus fixtures/docs. The affected focused gate passes:

```text
HOME=<clone>/.home python3 -m unittest discover -s tests -t tests -p test_context.py < /dev/null
exit 0
Ran 23 tests in 0.464s
OK
```

Evidence is in `.devrun/px2/qa-round2/test_context.{log,exit}`. The other Round 1 PASS results remain valid because `d3960c6` changes only `tests/test_context.py`, a new context fixture, and review/decision documentation; it does not change the product paths exercised by those checks. The PM's claim that the Round 1 failures reproduced at base `e0129c1` inside the old sandbox was not independently rechecked: with the prescribed full-access QA environment, the current gates pass, so that historical sandbox claim is no longer needed to clear the Round 1 blocker.

## Round 1 (2026-09-30 17:36 WIB, fresh clone qa-px2-1, HEAD 00c4efe, Codex workspace-write sandbox)

blocking: kedua suite gate wajib masih exit 1 dengan `Ran 647` tetapi bukan `OK`; ini belum memenuhi §4 Point 12.

**Verdict Per Criterion**
| Baris §4 | Hasil | Bukti |
|---|---|---|
| Point 1 guard/map | PASS | `test_support.py`: `Ran 14`, `OK` di `.devrun/px2/qa-logs/test_support-focused.log:3`. |
| Frozen scanners | PASS | `python3 scripts/verify_frozen_items.py` → `OK: 15 frozen items byte-identical to e0129c1` di `.devrun/px2/qa-logs/verify-frozen.out:1`. |
| Ownership input | PASS | Fixture report menghasilkan header + row `reply_state` dan exit 0 di `.devrun/px2/qa-logs/ownership-fixture.out:1`. `tests.test_ownership`: `Ran 10`, `OK`. |
| Containment | PASS | Kontrol exit 0/output kosong; token terlarang exit 1 di `.devrun/px2/qa-logs/containment-token.out:1`; post-stamp effect exit 1 di `.devrun/px2/qa-logs/containment-effect.out:1`. `tests.test_containment`: `Ran 18`, `OK`. |
| Release | PASS | Temporary Git fixture `v0.10.0 → 0.10.1` exit 0, mengubah tepat `pyproject.toml`, `uv.lock`, `CHANGELOG.md`, `docs/roadmap.md` di `.devrun/px2/qa/release-fixture/release.out:1`. `tests.test_release`: `Ran 22`, `OK`. |
| Forward rules | PASS | `docs/process.md` memiliki §§2.8–2.11; template dan `roster.example.toml` memuat pointer yang dituntut. |
| Point 11 ignore | PASS | `git check-ignore .devrun/px2/example` → `.gitignore:5:.devrun/`. |
| Point 12 suite | FAIL | Suite `env -i`: `Ran 647`, `FAILED (failures=10, errors=33, skipped=2)` di `.devrun/px2/qa-logs/suite-env-i.log:1310`. Suite ambient: `Ran 647`, `FAILED (failures=12, errors=33, skipped=2)` di `.devrun/px2/qa-logs/suite-attended0.log:1332`. |
| PM context/gate | PASS | Real CLI context menghasilkan `context: 62% (624466/1000000) model=claude-opus-5-5` di `.devrun/px2/qa/context/context.out:1`; PM gate exit 10 dengan refusal di `.devrun/px2/qa/context/gate.err:1`; setelah rename holder exit 0. `tests.test_context`: `Ran 23`, `OK`. |
| PM refresh process | PASS | `docs/process.md` §2.11 memuat threshold 40%, gate 50%, dan wrap/handover/pm-relay setelah merged-and-tagged slice. |
| Z.ai | PASS | Literal invocation exit 0, heading benar, dua baris `resets=-` di `.devrun/px2/qa-logs/capacity-zai.out:1`. `tests.test_capacity`: `Ran 11`, `OK`. |
| F8 lint | PASS | `tests.test_notices`: `Ran 34`, `OK` di `.devrun/px2/qa-logs/test_notices.log:7`. |

**Regresi & Reproduksi**
- `python3 -m unittest discover -s tests -t tests -p test_sessions.py < /dev/null` gagal 2 subtest `gate` dan `adopt`: facade adapter tidak melakukan liveness probe. Log: `.devrun/px2/qa-logs/test_sessions-focused.log:42`.
- Versi `env -i HOME="$HOME" PATH="$PATH" ... test_sessions.py` menghasilkan `Ran 7`, `OK`, jadi kecurigaan kuat ini ambient-environment leak, bukan logika inti; tetapi literal acceptance suite tetap gagal.
- 33 error API berasal dari sandbox `socket.bind(): Operation not permitted`; 10 failure release berasal dari `uv` mencoba cache `/Users/user/.cache/uv` yang tidak diizinkan. Itu membuat bukti suite `OK` belum bisa dikumpulkan di environment ini.
- `git diff --stat e0129c1 -- anjirlib/core/handoffs.py anjirlib/core/protocol.py` kosong. Worktree tetap bersih di HEAD `00c4efe`.
