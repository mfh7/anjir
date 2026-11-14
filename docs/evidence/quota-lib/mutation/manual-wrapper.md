# Tabel mutasi manual — scripts/capacity.sh (T7 Step 5)

Test per mutasi: 11 golden manusia (tests.test_capacity) + uji wrapper sh --machine (T5, test_wrapper_sh_capacity_machine_ok).

| # | Mutasi | Verdict | Ekor output |
|---|--------|---------|-------------|
| M1 hapus `"$@"` dari baris exec (mutant hidup review-2) | KILLED | FAILED (failures=1) |
| M2 `"$@"` -> `"$1"` | SURVIVES | OK |
| M3 hapus `--once ` | SURVIVES | OK |
| M4 `$(dirname "$0")` -> `.` | KILLED | FAILED (failures=9) |
| M5 `python3` -> `python` | KILLED | FAILED (failures=12) |
