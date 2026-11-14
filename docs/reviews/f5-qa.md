# F5 post-implementation QA: luna-maya seat (GLM 5.3 via codex-p zai-codex, workspace-write sandbox), commit 0cd19c7

Run 2026-09-28 11:24-11:35 WIB in copy ~/work/worktrees/anjir/f5-qa. Final answer verbatim:

OK

**Temuan QA**
- **Suite gate:** `env -i HOME="$HOME" PATH="$PATH" python3 -m unittest discover -s tests -t tests` → `Ran 489 tests`; `python3.12 ...` → `Ran 489 tests`. Keduanya menemukan 24 error yang identik di `tests/test_api.py`, semuanya `PermissionError: [Errno 1] Operation not permitted` saat `socket.bind`. Ini sesuai batas TCP sandbox, bukan defect F5; sesuai rerun host PM, kedua interpreter 489 OK.
- **Focused F5:** `test_protocol.py` → `Ran 36 tests, OK`; `test_verdicts.py` → `Ran 33 tests, OK (skipped=1)`; `test_send.py` → `Ran 38 tests, OK`; `test_outbox.py` → `Ran 38 tests, OK`.
- **Invariant §4.1:** 13 targeted tests lolos, termasuk concurrent reserve, stale reservation, automatic cap growth, duplicate conversation, project-scope rejection, `claim_replies`, block clearing, waiver/adoption visibility, peer extension, terminal-origin refusal, dan extension reason enforcement. Output akhir: `Ran 13 tests, OK`.
- **Ekstraksi murni:** tiga structural tests wajib lolos: facade identity, no duplicate facade definition/patch target, dan late-bound `core.db` collaborators. Verifikasi manual juga menghasilkan `identity_checked=18 failed=[]` dan `facade_duplicate_definitions=[]`.
- **Import/CLI surface:** `test_foundation.TestFoundationNet.test_import_surface_is_kept` → `Ran 1 test, OK`; symlink/direct-script another-cwd test → `Ran 2 tests, OK`. Dari `/tmp`, symlink terpasang dan direct `anjir.py` sama-sama mengembalikan `anjir 0.13.0` dengan exit `0`.
- **Merge-order F4/F5:** di temporary clones dari `ef3786a`, kombinasi kedua urutan menghasilkan `STALE_RESERVED=300`, `STALE_AFTER=600`, import surface OK, dan tidak ada import silang `protocol`↔`adapters`. Suite gabungan kedua urutan dan kedua interpreter tepat `Ran 492 tests`; 24 error hanya batas TCP yang sama. Naive merge memang conflict di `anjir.py`, tapi resolusi rebase-equivalent sesuai spek membuat kedua urutan lolos.
- **Hygiene QA:** HEAD tetap `0cd19c7`; tidak ada tracked file berubah oleh QA. Status awal slice docs yang sudah dirty/untracked tetap dipertahankan.

**Catatan**
- Release `0.13.1`/`0.13.2` belum bisa diverifikasi di disposable copy karena menunggu keputusan merge/release; bukan defect implementasi F5.
- F5 aggregate diff hanya menyentuh `anjir.py`, `anjirlib/core/protocol.py`, `tests/test_protocol.py`, dan `tests/test_verdicts.py`, konsisten dengan pure extraction plus boundary tests.


PM note: the 24 `test_api.py` socket-bind errors are the QA sandbox TCP limit; the pm reran the full suite on the host at 11:23 WIB: 489 OK on python3 3.14.7 and python3.12.

---

# Post-rebase QA on the combined tree (GLM 5.3 via codex-p zai-codex), commit f35cc7f on master c5bebd5

Run 2026-09-28 14:12-14:19 WIB in copy ~/work/worktrees/anjir/f5-qa2. Final answer verbatim:

OK

**Verdict QA**
- **Combined tree:** `HEAD=f35cc7f`, rebased di atas `master=c5bebd5`; diff tracked hanya perubahan F5 (`anjir.py`, `anjirlib/core/protocol.py`, `tests/test_protocol.py`, `tests/test_verdicts.py`). F4 sudah ada di master.
- **Full suite:** keduanya `Ran 492 tests` pada `python3` dan `python3.12` dengan `env -i HOME="$HOME" PATH="$PATH"`. Di sandbox muncul tepat 24 error dan semuanya pola yang sama: `PermissionError: [Errno 1] Operation not permitted` di `http.server`/`socketserver` saat bind. Ini cocok batas TCP sandbox. Host rerun PM melaporkan 492 OK di kedua interpreter; itu bukan output yang aku amati langsung.
- **Focused runs:** `test_protocol.py` → 36 OK; `test_adapters.py` → 31 OK, 1 skipped; `test_verdicts.py` → 33 OK, 1 skipped; `test_send.py` → 38 OK; `test_outbox.py` → 28 OK.
- **Structural extraction:** `TestProtocolExtraction` → 3 OK dan `TestF4Extraction` → 3 OK. Ini meng-cover facade identity, no duplicate facade definition/patch target, late-bound DB collaborator, dan F4 backedge.
- **Constants/import boundary:** `anjir.STALE_RESERVED is anjirlib.core.protocol.STALE_RESERVED` = True, nilai 300; `anjir.STALE_AFTER is anjirlib.core.adapters.STALE_AFTER` = True, nilai 600. AST menunjukkan `forbidden_cross_imports=[]` di kedua module.
- **Import surface:** `tests/test_foundation.py` → 13 OK, termasuk `test_import_surface_is_kept`.
- **CLI another cwd:** direct script dan symlink dari `/tmp` sama-sama `--help` exit 0, stdout 448 bytes, stderr kosong, ada `session-start`; output byte-for-byte identik dengan master untuk direct dan symlink.
- **Nonblocking observation:** `--version` lewat symlink di directory terpisah gagal mencari `pyproject.toml`, tetapi perilaku identik juga terjadi di `c5bebd5`; ini bukan regression F5 dan tidak masuk acceptance yang diuji (`--help`/import surface).
- **Hygiene:** `git diff` dan `git diff --cached` kosong. Tidak ada tracked file yang berubah; untracked dokumen F5 sudah ada sejak awal.


PM note: host rerun 14:11 WIB, 492 OK on python3 3.14.7 and python3.12. The `--version` through a symlink in a separate directory is identical on `c5bebd5`, so it is not an F5 regression; logged as a follow-up.
