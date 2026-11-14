# F4 code review: code-review seat (claude-opus-5-5, headless read-only), commits 0a720a7 and e439184

Run 2026-09-28 11:36-11:39 WIB (rerouted from gpt-5.6-terra after the Codex usage limit; see docs/decisions.md). Report verbatim:

OK

F4 review done. No blocking or major findings. Commit 1 is a true pure move, and the full suite passes: `Ran 489 tests ... OK` on python3.

**Evidence:**
- Lines removed from `anjir.py` in commit 1 match `anjirlib/core/adapters.py:14-end` exactly, ignoring blank lines (`diff` rc=0). Nothing else was removed, so `delivery_state` is unchanged in the net diff. The developer's second deviation (removed and restored) left no trace.
- The only facade addition is the import at `anjir.py:24-27`. It sits inside the hook-safe `try` block, as spec §2 requires.
- `adapters.py` imports only stdlib and `AnjirError`. An AST scan finds no unresolved global names.
- No test patches a moved name through the facade. `anjir.socket.socket` (`tests/test_cli.py:267`) and `anjir.time.time` (`tests/test_foundation.py:176`) patch the shared stdlib modules. `adapters.py` imports those as modules, so the patches still reach adapter code.
- Test counts are conserved: `test_outbox.py` 38→28, `test_adapters.py` 18→28, same thread id. `TestDeliveryParsers.H` exists at `tests/test_adapters.py:199`. `TestDeliveryState` stays on the facade.
- First deviation (fully qualified patch string): it resolves to the same object as the plan's `adapters.subprocess.run`. Accepted.
- Focused reruns: `test_adapters.py` 31 OK (python3), `test_outbox.py` 28 OK (python3.12).

**Findings:**
1. **minor**, `anjir.py:24`: `from anjirlib.core import adapters` creates a module-level name `adapters`. About 18 facade functions use a local variable with the same name, for example `anjir.py:63`. Nothing breaks today because the locals shadow it. A future function that uses `adapters` without defining it would pick up the module instead of raising `NameError`, and then fail confusingly on `.get`. The facade never uses the module, but the plan requires this import. Optional fix in a later slice: drop the import or alias it as `_adapters_mod`.
2. **minor**, `tests/test_adapters.py` `TestF4Extraction._definitions`: the duplicate-definition check has two gaps.
   - It misses tuple assignment (`A, B = ...`), `AugAssign`, and `for`/`with … as` targets. A duplicate bound that way would pass.
   - It also walks into function and class bodies, so a local with a moved name would fail the test wrongly.

   Fix: walk tuple/list targets and skip def/class bodies. The current tree has no such binding.
3. **minor (note)**: the third structural test patches the shared `subprocess.run`, not a seam private to the adapter module. Spec §4/§5 explicitly allows this, so no fix is needed.

The review is also saved at `/Users/user/.claude/plans/seat-profile-binding-floating-emerson.md`. No repo files were changed.
