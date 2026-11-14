Task 3

- Plan line 97/99/101 (Task 3 Files/Count), `.devrun/px8/facts/spikes-45-49/s48-sc.c:4`: **that path does not exist in this
  copy.** `ls -la .devrun/px8/facts/spikes-45-49/s48-sc.c` → `No such file or directory` (rc 1); the only surviving
  record of the helper source is `docs/evidence/px8/probes-pm.md:279,281`, which names `s48-sc.c` and says the raw files
  live under `.devrun/px8/facts/spikes-45-49/s48-*` (a `.devrun/` tree that this clone does not carry). Resolved: the
  convention the plan and spec §8 both state in words — `file-write-data`, the filter value `1 | 0x40000000` — is what the
  shim implements and what `test_native_helper` asserts on the source line; the anchor drift is recorded here rather than
  cited as read. The plan's own Task 3 line 102 already labels the helper's native precedence a Task-16 hands-on
  assumption, so nothing in Task 3 depends on the missing raw file.

- Plan line 101, `self_test(expanded, backend, run_id, python) -> dict`: the signature carries **no project id**, but the
  profile path is `<profile_root>/<p8>/<run>/seat.sb` and the plan's own step says "Runtime profiles immutable 0600".
  Resolved: the run area is `<area_root>/<p8>/<run>` (spec §14), so `self_test` reads the project prefix back out of
  `expanded["area"]` (`_area_project_prefix`) instead of inventing a second parameter, and writes the profile through the
  existing single `write_profile` writer. In production `profile_root` equals `area_root`, so the file is exactly the spec §6
  `<area>/seat.sb`; the carrier pins `profile_path(expanded, "p", run_id)` and the fixture keeps `profile_root == area_root`.

- Plan line 101, "Add `complete_mac(...) -> bool` ... return false with diagnostics on inability to prove emptiness": the
  declared return type is `bool`, so the "diagnostics" cannot be a return value. Resolved: the boolean is the whole return
  contract (the plan's step 1 says Task 3 "asserts only complete_mac's boolean return and lifecycle order flags"), and the
  diagnostic channel is the module's existing seams — every unprovable case (census error, helper error, reused pid, missing
  control file) returns `False` so the caller leaves the row active, which is the spec §8 behaviour. The row/diagnostic text
  belongs to the Task-8 orchestration that consumes this boolean.

- Plan line 99, "start−1s plus group": the plan does not say whether `SIGTERM` goes to the group when no member of the
  group was identified. Resolved: spec §8 says "send SIGTERM to the group **and** every profile-identified pid", so
  `_signal_round` signals each identity-checked pid and always the group, and `_signal_group` swallows `ProcessLookupError`
  for a group that has already exited. The carrier asserts both the pid and the group signal.

- Plan line 99, "unavailable backend/helper refuses before harness sentinel": the plan does not name how the backend binary
  itself is resolved. Resolved: one private seam `_backend_binary(backend)` returns the installed executable (`sandbox-exec`
  on Mac, `bwrap` on VPS) and refuses an unknown backend name; `self_test` also refuses the VPS backend on this branch
  (`sandbox-unavailable`) because spec §7/§8's bwrap/strace self-test is Task 4's step, so a Mac profile can never stand in
  for the VPS backend. The absent-binary refusal is its own patched subtest.

- Plan line 99, "Inject the backend execution callable as well as process census, clock and signal functions": the plan
  names no seam names. Resolved: `_run_backend`, `_clock`, `_sleep`, `_process_table`, `_signal_pid`, `_signal_group`,
  `_cancel_requested` (all private), plus the public `load_native_helper`/`self_test`/`complete_mac`; `_cancel_requested` is
  the cancellation seam Task 7 wires to the connection-bound cancel event, and Task 3's carrier patches it.

- Plan line 100, C return contract: the plan gives `int anjir_seat_member(...)` as the only exported name, but the return
  contract then cannot be asserted without a sandboxed process. Resolved: the decision is factored into an exported pure
  function `anjir_seat_verdict(int allow, int deny)` that `anjir_seat_member` returns, so the compiled shim's own decision
  code is what the carrier asserts (0/1/0/-1 matrix), and the two `sandbox_check` calls stay in `anjir_seat_member`.

- Plan line 97, Count "+3 (`test_self_test`, `test_mac_completion`, `test_native_helper`)": resolved as exactly three new
  methods in `tests/test_seat_sandbox.py` (5 → 8), with every case matrix a `subTest`, so discovery is 828.
