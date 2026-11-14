# F6 BA spec review (Fabian, claude-fable-5-1, headless plan mode), spec revision 1

Run 2026-09-28 14:46-14:49 WIB. Report verbatim:

Status: evidence reading finished (spec, intent, decisions, roadmap, foundation, `anjir.py`, tests); verdict follows. No file changed.

blocking: spec's patch-target rules break existing gate/register tests, `adopt`/`gate` placement contradicts logged decision, and step (b) plus `register`/caller identity dropped without decision

## Blocking

**B1. Facade patch exceptions wrong for moved `gate`; acceptance unreachable as written.**
- Spec §5 (`docs/specs/2026-09-28-anjir-f6-design.md:162-164`) keeps `tests/test_verdicts.py:190,357` as `anjir.project_id` facade patches "for facade render/gate callers".
- `gate` moves (spec :51) and calls `project_id` itself (`anjir.py:563`). After the move, a patch on `anjir.project_id` does not reach it.
- `TestGate.gate` helper (`tests/test_verdicts.py:189-191`) then gets real `project_id("/r")` = `None`; conversations carry `'p'`. `test_open_block_gates_until_ok` (:200-207) and `test_gate_cli_refusal_uses_exit_code_10` (:353-360) fail.
- Same spec says `TestGate` retargets to `core.sessions` (:151-152). Self-contradiction. Only `:285` and `tests/test_roster.py:235-340` (`status_text`/`standup_text`) are true facade callers.
- Foundation rule 3 (`foundation-design.md:275`) already names `sessions.project_id` as the target.

**B2. Default `ADAPTERS` seam not specified.**
- `upsert_session`, `adopt`, `gate` default to `ADAPTERS` (`anjir.py:138,536,556`). Facade callers pass none: `register_claude` (`anjir.py:1907`), CLI `gate` (:2781), `name` (:2858), `adopt` (:2908).
- Tests patch `anjir.ADAPTERS` around those paths: `tests/test_roster.py:122,156,167,187`, `tests/test_handover.py:537-707`, `tests/test_verdicts.py:358`.
- After the move, the default resolves in core; fakes are bypassed and real `lsof` liveness runs (`test_roster.py:182-188` rebinds a live-name case). Spec §5 lists no `ADAPTERS` patch at all.
- Spec must choose: facade callers pass `adapters=ADAPTERS`, or tests retarget to the core module. First option edits facade call sites, which §1 must then admit.

**B3. `adopt`/`gate` module placement contradicts the decision log.**
- `docs/decisions.md:19`: "They move into `protocol`". F5 spec `:120-121`: "F6 `protocol` completion". Foundation `:246`: `protocol.py` owns "gate rules".
- F6 spec puts both in `sessions.py` (:50-51) and forbids `protocol -> sessions` (:53). Without `adopt`/`gate`, `sessions` needs no `protocol` import, so both directions are cycle-free. This is an ownership choice, not a forced one. PM decision needed.

**B4. Scope reduction without logged decision.**
- Foundation `:247` gives `sessions.py` "register, caller identity". Spec :73 leaves `register_claude`, `caller_session`, `_caller_row`, `_caller_name` in the facade with no owner slice. Their only dependency is `session_by_native`/`upsert_session` (`anjir.py:873-879,1458-1463,1895-1908,2122-2129`).
- Foundation rule 1(b) and `:306` require the module's AD3 operations; list has `sessions` (read) and `register` (write) (`:109-110`). Spec :34 drops both. `decisions.md:19` defers only `extend`/`waive`/`adopt` to FA.
- Intent (`docs/intent/f6.md:16`) says foundation scope stays normative.

## Non-blocking

5. `sessions.adapters` as patch target (:166) collides with the `adapters` parameter in three moved functions. Name an import alias, as F3 did with `core_roster`.
6. `_session_dead` uses `adapter is Claude` and `_socket_accepts` (`anjir.py:494-495`); spec does not say how rule 3 applies to them.
7. Private reserved-name literal (§2.3) is acceptable. Add an equality assertion against `anjir.NOTICE_SENDER` to stop drift before F8.
8. `test_rename_keeps_the_block` (`tests/test_verdicts.py:143-161`) mixes `send`, `upsert_session`, `adopt`; spec should name its home.
9. Spec :104 prescribes that F7 `delivery_state` use the F6 lookup. `get_session` raises, while `delivery_state` returns `None` (`anjir.py:107-109`). Leave that to the F7 spec.
10. Baseline 492 matches `docs/reviews/f5-qa.md:33,43`.

## F7 parallel answer

"No" is correct. `send` calls `get_session` (`anjir.py:253,255`), so a `send.py` built from current master must import from the facade or duplicate the lookup; foundation rule 2 (`:274`) forbids both. No F6 name calls an F7 name.

# F6 BA spec re-review (Fabian, claude-fable-5-1, headless plan mode), spec revision 2

Run 2026-09-28 14:54-14:56 WIB. Report verbatim:

blocking: step (a) test count contradicts required new tests, F5 boundary test forbids the new `protocol` imports, `register_claude` adapter seam unspecified, `register` operation undefined for Codex

No file changed. Plan-mode plan file not written: task is a read-only review.

## Earlier findings

| Finding | Status |
| --- | --- |
| B1 | Resolved. Spec :81-89 retargets gate to `sessions.project_id`. True facade callers stay (`tests/test_verdicts.py:285`, `tests/test_roster.py:235-340`). |
| B2 | Partly resolved. See finding 3. |
| B3 | Resolved. Spec :14,30,43-45 matches `docs/decisions.md:25`. No cycle. |
| B4 | Resolved in scope (spec :29, :108-109 match `docs/decisions.md:26`). New gap in finding 4. |
| 5-10 | Resolved (spec :64, :67-69, :131-132, :152-154, :120-121). |

## Blocking

1. **Test count contradiction.**
   - Spec :122 says step (a) leaves count unchanged, and :121 says stop on a difference.
   - Spec :128-139 requires new tests: notice-value equality, re-export identity, import graph, patch classification, mutation controls.
   - Spec does not say which step holds them. Same defect as F5 B3 (`docs/specs/2026-09-28-anjir-f5-design.md:328`, fixed there with an explicit 486+3).

2. **Existing F5 boundary test fails under spec §2.**
   - `tests/test_protocol.py:431-434` allows only `anjirlib.core.db` and `anjirlib.core.errors` in `protocol`.
   - Spec :43-49 adds `core.sessions` and `core.adapters`.
   - Spec names no amendment to this test, nor to `MOVED_NAMES` (`tests/test_protocol.py:8-13`), which guards literal facade patches and lacks `adopt`/`gate`.

3. **`register_claude` adapter seam (B2 residue).**
   - Spec :35-36 and :77-78 require facade paths to pass `adapters=ADAPTERS` to `register_claude`.
   - `register_claude` has no `adapters` parameter (`anjir.py:1895`) and calls `upsert_session` without one (`anjir.py:1907`).
   - Rule :73 covers only functions that already have the argument. Spec :15-16 allows call-site changes only.
   - Without a signature change, `anjir.ADAPTERS` patches at `tests/test_roster.py:122,156,187` and `tests/test_handoffs.py:303` do not reach `upsert_session` through `main(["register"])` (`anjir.py:2844`) or `session_start` (`anjir.py:1989`).
   - Spec must state the new parameter as an admitted exception to the pure move.

4. **`register` operation undefined for Codex identity.**
   - Spec :111-113 accepts any session harness and "derives model".
   - Only Claude has a register body (`anjir.py:1895-1908`). Codex paths differ: `name` uses `Codex.current_model` with source `turn_context` and a required name (`anjir.py:2858`); `codex_stop` uses the payload model and `codex-<thread[-12:]>` (`anjir.py:1416-1417`).
   - Spec gives no default name, model source, or refusal for Codex. Acceptance :141-142 is not verifiable.
   - If Codex refusal versus support is a product choice, PM decides.

## Non-blocking

5. `_bind_session` has no `adapters` parameter (`anjir.py:154`). Spec :78-79 lists it among adapter pass-through paths. Handover accept calls it directly (`anjir.py:1197`). Reword.
6. `sessions` operation returns every project's rows, with `socket`, `cwd` and `native_id`, to any read-token holder (spec :108). F3 exposed only `harness` and `last_model` (`anjirlib/api/ops_roster.py:31`). No logged decision covers this field list. PM to confirm.
7. `sessions` output order not stated. Schema test cannot assert determinism.
8. Spec does not say the `register` operation skips `_send_profile` and `_deliver_seat_handoff`, which the CLI runs after binding (`anjir.py:2846-2848`). Foundation :295 keeps those in the CLI layer. State it.
9. `caller_session` and `_caller_name` read `os.environ` directly (`anjir.py:1459,2123`). Acceptable for core helpers. Spec :103-104 should say the operations do not call them.
10. A test can reach both a facade project computation and core `_bind_session`. Spec :94-97 classifies one reached path per patch. Allow dual patches explicitly.
11. `protocol` docstring says "Ledger-only" (`anjirlib/core/protocol.py:1`). After F6 it holds liveness-dependent rules. Update in step (a).

# F6 BA spec re-review (Fabian, claude-fable-5-1, headless plan mode), spec revision 3

Run 2026-09-28 14:59-15:03 WIB. Report verbatim:

OK

Tidak ada file diubah. Plan file tidak ditulis: task adalah review read-only. Suite tidak dijalankan; jumlah 492 dicek lewat hitungan `def test_` saja.

## Temuan sebelumnya

| Temuan | Status |
| --- | --- |
| Rev 1 B1-B4, 5-10 | Tetap resolved di rev 3 (spec :14, :30-31, :45-47, :65-71, :97-108, :205-209). |
| Rev 2 B1 (test count) | Resolved. Spec :159-173 menetapkan 492+4=496 lalu 496+6=502, tiap test bernama. Baseline cocok: 492 `def test_` di `tests/`. |
| Rev 2 B2 (boundary F5) | Resolved. Spec :117-128 cocok dengan `tests/test_protocol.py:8-13,395,403,431-434`. Tidak ada test yang patch `anjir.adopt`/`anjir.gate` sekarang. |
| Rev 2 B3 (`register_claude` seam) | Resolved. Spec :83-95 mengakui parameter baru. Call site benar: `anjir.py:1989,2844`. Test yang disebut benar: `tests/test_roster.py:120-123,155-157,186-188`, `tests/test_handoffs.py:303,323`. |
| Rev 2 B4 (Codex) | Resolved. Spec :142-149 cocok dengan `docs/decisions.md` baris F6 keempat. |
| Rev 2 5, 7-11 | Resolved (spec :79-81, :139, :150-155, :112-115, :190-192). |
| Rev 2 6 (field list) | Resolved sebagian, lihat temuan 1. |

## Non-blocking

1. **Field list `sessions` perlu konfirmasi PM.** Spec :139 menambah `model_source`, `tier`, `project_id`, `last_seen`. Decision row hanya menyebut "name, harness, last_model and the liveness/state fields the office view needs" dan "wider fields need a logged decision". `project_id` adalah sha root commit (`anjir.py:82-91`), bukan liveness. PM catat daftar final di `docs/decisions.md`.

2. **"Schema-valid error object" tidak bisa diverifikasi sebelum FA.** Spec :145-147 menyebut `{"error": string}`, tapi in-process `registry.call` melempar exception (`anjirlib/api/registry.py:40-47`) dan HTTP menolak write sebelum eksekusi (`anjirlib/api/http.py:126-127`). Nyatakan acceptance sebagai: `ValueError`, pesan menyebut `name`/`codex-stop`, tanpa baris session/event.

3. **Tipe error `register` lain tidak dinyatakan.** `upsert_session` melempar `AnjirError` untuk nama reserved dan nama live (`anjir.py:139-149`). `AnjirError` bukan `ValueError` (`anjirlib/core/errors.py:1`), sehingga edge HTTP memetakannya ke 500 (`http.py:145-148`). Tidak terjangkau sebelum FA; catat sebagai carry-over FA.

4. **`http.py` tidak disebut sebagai file yang berubah.** Operasi hanya terdaftar lewat import (`anjirlib/api/http.py:7`). Step (b) harus menambah `ops_sessions` di sana, juga di `tests/test_api.py:9`.

5. **Acceptance 1 versus count tetap.** Spec :178-180 meminta focused tests untuk semua nama, sementara :161 mengunci 496. Coverage yang ada tampak cukup (`tests/test_verdicts.py:158-179,237`, `tests/test_cli.py:183-190`). Nyatakan eksplisit: acceptance 1 dipenuhi test lama yang di-retarget, tanpa test baru di luar empat itu.

6. **Kasus dual-patch tidak disebut namanya.** `tests/test_outbox.py:126,148,165` meng-assign `anjir.project_id` lalu mencapai `_bind_session` lewat `codex_stop` (`anjir.py:1417,172`) dan komputasi facade (`anjir.py:1530,1560`). Assertion `:133` gagal tanpa patch `sessions.project_id`. Aturan spec :112-115 sudah menutupnya; plan harus menyebut tiga site ini.

7. **Patch facade atas nama yang pindah.** `tests/test_handoffs.py:323` (`register_claude`) dan `tests/test_handover.py:393` (`_bind_session`) tetap valid karena pemanggilnya facade (`anjir.py:1989,1197`). Spec :110-111 hanya mengatur `project_id`/`ADAPTERS`. Tambah satu kalimat bahwa dua patch ini sah.

8. **Pemindahan test class tidak dinyatakan.** Foundation :287 meminta class test modul pindah ke `tests/test_<module>.py` di commit (a). Spec tidak menyebut `tests/test_sessions.py` maupun lokasi empat test baru.

9. **Salah hitung dan label.** Spec :4-5 menyebut "three" PM decisions; ada lima baris F6. Header tabel :219 tertulis "Revision-2 change" padahal memuat perubahan rev 3.

Temuan 1 butuh keputusan PM; sisanya masukan untuk plan atau edit kecil pada spec.
