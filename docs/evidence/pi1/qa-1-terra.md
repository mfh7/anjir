# PI1 QA (Terra) round 1

- **AC1 pass** — `... -p test_pi_adapter.py -k test_p01_log_path_and_facts < /dev/null` → `Ran 1 test ... OK`; verifier exercises derived paths, missing/unreadable facts, and unknown liveness.
- **AC2 pass** — `... -p test_pi_adapter.py -k test_p02_model_and_idle < /dev/null` → `Ran 1 test ... OK`; covers model/null/missing facts, idle states, and no stale guard.
- **AC3 pass** — `... -p test_pi_adapter.py -k test_p03_liveness < /dev/null` → `Ran 1 test ... OK`; real child/socket covers alive/dead/missing endpoint and unknown exceptions.
- **AC4 pass** — `... -p test_pi_adapter.py -k test_p04_deliver < /dev/null` → `Ran 1 test in 42.689s ... OK`; verifies JSON-line framing, acknowledgement, shared deadline, retry/failure statuses, and malformed-envelope rejection.
- **AC5 pass** — `... -p test_pi_adapter.py -k test_p05_delivery_state_queued < /dev/null` → `Ran 1 test ... OK`; verifies header-only matching and queued state.
- **AC6 pass** — `... -p test_pi_adapter.py -k test_p06_delivery_state_busy < /dev/null` → `Ran 1 test ... OK`; verifies injected is busy and re-accept does not downgrade it.
- **AC7 pass** — `... -p test_pi_adapter.py -k test_p07_delivery_state_seen < /dev/null` → `Ran 1 test ... OK`; verifies injected-before-turn_done ordering and partial-line handling.
- **AC8 pass** — `... -p test_pi_adapter.py -k test_p08_offset_and_rotation < /dev/null` → `Ran 1 test ... OK`; verifies recorded-offset and rotated-log behavior.
- **AC9 pass** — `... -p test_send.py -k test_pi_delivery_through_send < /dev/null` → `Ran 1 test ... OK`; verifier observes queued, busy, and seen through `views.reply_state`.
- **AC10 pass** — `... -p test_pi_register.py -k test_p09_register_binding < /dev/null` → `Ran 1 test ... OK`; covers Pi binding, names/collisions, seats, row shape, and register-operation behavior.
- **AC11 pass** — `... -p test_pi_register.py -k test_p10_bind_flows_through_on_bind < /dev/null` → `Ran 1 test ... OK`; spy verifies `occupancy.on_bind` runs in the bind transaction.
- **AC12 pass** — `... -p test_pi_register.py -k test_p11_identity_paths < /dev/null` → `Ran 1 test ... OK`; covers Pi registration precedence, Codex→Claude→Pi identity order, `whoami`, and unregistered Pi behavior.
- **AC13 pass** — `... -p test_pi_register.py -k test_p12_marker_and_default_name < /dev/null` → `Ran 1 test ... OK`; `PI_SESSION_ID` marker/default naming and frozen-inventory script are asserted.
- **AC14 pass** — `... -p test_pi_register.py -k test_p13_views < /dev/null` → `Ran 1 test ... OK`; exercises status, roster, log, unknown harness, and unreadable-facts `alive=?` rendering.
- **AC15 not in this round** — live Mac Pi/Claude exchange is explicitly deferred.
- **AC16 not in this round** — live VPS exchange, crash, and restart checks are explicitly deferred.
- **AC17 pass** — `... -p test_pi_adapter.py -k test_p14_record_contract < /dev/null` → `Ran 1 test ... OK`; extension drive probe `node --experimental-strip-types .devrun/pi1/probe/drive.ts < /dev/null` → `45/45 checks passed`, including idle/busy transitions, follow-up injection, duplicate IDs, unmatched close-out, shutdown, and print-mode skip.
- **AC18 pass** — `rg -n "anjir send|anjir status|anjir extend|verdict|occupancy" pi-extension/anjir.ts` → exit `1`, `0` matches; `rg -n "anjir" pi-extension/anjir.ts` shows only root/socket references, registration-failure text, and one `pi.exec("anjir", ["register", "--harness", "pi"], ...)`; TypeScript syntax check exits `0`.
- **AC19 not in this round** — changelog/install-note review is not due yet.
- **AC20 not in this round** — release is not due yet.
- **AC21 pass** — PM gate evidence `devrun-facts/gate-f1a9505ca314-2.txt` records frozen pass and `Ran 805 ... OK`; independent `~/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null` → `Ran 805 tests in 174.986s ... OK`.
- **AC22 pass** — approved corrected verifier `... -p test_adapters.py -k test_f4_facade_reexports_are_identical < /dev/null` → `Ran 1 test ... OK`; `~/.anjir/venv/bin/python -B scripts/traceability.py docs/specs/2026-10-15-anjir-pi1-design.md < /dev/null` → `OK: 14 requirements, 24 criteria`; frozen check → `OK: 15 frozen items byte-identical to e0129c1`.
- **AC24 not in this round** — live VPS `pi -p`/seat-run observation is deferred; the non-live drive-probe print-mode check passed under AC17.
- **AC25 pass** — `... -p test_pi_adapter.py -k test_p15_unmatched_mapping < /dev/null` → `Ran 1 test ... OK`; verifies unmatched → `None`, ordered rollback/retry records, `unacked`/`stale` fallback, and unanswered visibility.

## Findings

None. I inspected the Pi adapter, extension, registration/identity paths, and their verifiers. The focused tests exercise the stated behaviors rather than merely importing symbols; the complete suite also passed, covering the existing Claude/Codex adapters and send/status/roster/log paths for regressions.

OK
