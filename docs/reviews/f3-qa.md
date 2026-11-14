# F3 post-implementation QA: luna-maya seat (GLM 5.3 via codex-p zai-codex, workspace-write sandbox), commit a1b891b

Run 2026-09-28 03:06-03:17 WIB in copy ~/work/worktrees/anjir/f3-qa. Final answer verbatim:

blocking: full-suite acceptance belum terpenuhi—kedua perintah wajib exit 1 dengan 24 HTTP socket-bind errors; selain itu plan wajib belum mencatat AD1/§4 discrepancy

**Verdict**
- Aku tidak bisa memberi `OK` karena acceptance §5 menuntut full suite `486 OK`, tetapi kedua perintah persis yang diminta gagal di environment QA ini.
- Ini juga ditemukan deviation dokumen: spec mewajibkan plan merekam AD1/§4 placement wording discrepancy, tetapi tidak ada record tersebut di plan atau decision log.

**Full Suite**
- Command: `python3 -m unittest discover -s tests`
  - Exit: `1`
  - Key output: `Ran 486 tests in 31.734s`, `FAILED (errors=24, skipped=2)`
  - Error inti: `PermissionError: [Errno 1] Operation not permitted` saat `api_http.make_server("127.0.0.1", 0)` melakukan `self.socket.bind(...)`.
- Command: `UV_CACHE_DIR=/private/tmp/anjir-f3-uv-cache uv run python -m unittest discover -s tests`
  - Exit: `1`
  - Key output: `Using CPython 3.12.14`, `Ran 486 tests in 41.414s`, `FAILED (errors=24, skipped=2)`
  - Error inti sama: TCP bind `Operation not permitted`.
- Isolasi penyebab:
  - Command: `python3 -m unittest discover -s tests -p test_api.py`
  - Exit: `1`
  - Key output: `Ran 36 tests`, `FAILED (errors=24)`
  - `PermissionError` count: `24`
  - Assertion failure count: `0`
  - Jadi semua error adalah HTTP server setup yang diblokir sandbox; aku tidak menyimpulkannya sebagai regression produk, tetapi gate `486 OK` tetap tidak terpenuhi di QA ini.

**Commit Ordering**
- Command: `git rev-parse HEAD`
  - Exit: `0`
  - Output: `a1b891b23f97b533d54cb536cf2d667b30c0701a`
- Command: `git log --oneline --decorate --graph -6`
  - Exit: `0`
  - Key output:
    ```text
    * a1b891b feat(anjir): add roster and whoami read operations
    * 9dce478 refactor(anjir): extract roster and envelope helpers
    * 9a27a28 (tag: v0.12.1, origin/master, master) ...
    ```
  - Dua commit F3 ada dalam urusan pure move → operation wrappers.

**CLI Compatibility**
- Setup current:
  - Command: `env ANJIR_DB=/private/tmp/anjir-f3-cli-fixed2-32904/current-whoami/state.db HOME=/private/tmp/anjir-f3-cli-fixed2-32904/home CODEX_THREAD_ID=f3-qa-current-whoami ./anjir.py register --name qa`
  - Exit: `0`
  - Output: `qa`
- Setup base:
  - Command: `env PYTHONPATH=/Users/user/work/worktrees/anjir/f3-qa ANJIR_DB=/private/tmp/anjir-f3-cli-fixed2-32904/base-whoami/state.db HOME=/private/tmp/anjir-f3-cli-fixed2-32904/home CODEX_THREAD_ID=f3-qa-base-whoami /private/tmp/anjir-f3-cli-fixed2-32904/base-9a27a28-anjir.py register --name qa`
  - Base file dibuat dengan: `git show 9a27a28:anjir.py > /private/tmp/anjir-f3-cli-fixed2-32904/base-9a27a28-anjir.py`
  - Exit: `0`
  - Output: `qa`
- `roster` current:
  - Command: `env ANJIR_DB=/private/tmp/anjir-f3-cli-fixed2-32904/current-roster/state.db HOME=/private/tmp/anjir-f3-cli-fixed2-32904/home CODEX_THREAD_ID=f3-qa-current-roster ./anjir.py roster`
  - Exit: `0`
  - Output:
    ```text
    SEATS  F3 QA
      qa     Luna Maya      QA Engineer          -      vacant
    ```
- `roster` base:
  - Command: `env PYTHONPATH=/Users/user/work/worktrees/anjir/f3-qa ANJIR_DB=/private/tmp/anjir-f3-cli-fixed2-32904/base-roster/state.db HOME=/private/tmp/anjir-f3-cli-fixed2-32904/home CODEX_THREAD_ID=f3-qa-base-roster /private/tmp/anjir-f3-cli-fixed2-32904/base-9a27a28-anjir.py roster`
  - Exit: `0`
  - Output sama dengan current.
- `whoami` current:
  - Command: `env ANJIR_DB=/private/tmp/anjir-f3-cli-fixed2-32904/current-whoami/state.db HOME=/private/tmp/anjir-f3-cli-fixed2-32904/home CODEX_THREAD_ID=f3-qa-current-whoami ./anjir.py whoami`
  - Exit: `0`
  - Output:
    ```text
    qa claude model=?
    seat: Luna Maya (QA Engineer)
    duties: Exercise delivered behavior
    ```
- `whoami` base:
  - Command: `env PYTHONPATH=/Users/user/work/worktrees/anjir/f3-qa ANJIR_DB=/private/tmp/anjir-f3-cli-fixed2-32904/base-whoami/state.db HOME=/private/tmp/anjir-f3-cli-fixed2-32904/home CODEX_THREAD_ID=f3-qa-base-whoami /private/tmp/anjir-f3-cli-fixed2-32904/base-9a27a28-anjir.py whoami`
  - Exit: `0`
  - Output sama dengan current.
- Byte comparison:
  - `cmp current-roster.roster.out base-roster.roster.out` → exit `0`
  - `cmp current-roster.roster.err base-roster.roster.err` → exit `0`
  - `cmp current-whoami.whoami.out base-whoami.whoami.out` → exit `0`
  - `cmp current-whoami.whoami.err base-whoami.whoami.err` → exit `0`

**CLI Edge Modes**
- Invalid roster, current vs base:
  - Current `roster` dan `whoami` exit `2`.
  - Base `roster` dan `whoami` exit `2`.
  - Stderr sama:
    ```text
    anjir: /private/tmp/anjir-f3-cli-edge2-36939/invalid/roster.toml: Expected '=' after a key in a key/value pair (at line 1, column 5)
    ```
  - Semua `cmp` exit `0`.
- Missing roster, current vs base:
  - `roster` exit `0`, output `SEATS`
  - `whoami` exit `0`, output:
    ```text
    qa codex model=model
    no seat: name qa is not in roster.toml
    ```
  - Semua `cmp` exit `0`.

**Schema**
- Command: `env ANJIR_DB=/private/tmp/anjir-f3-schema-34384/state.db HOME=/private/tmp/anjir-f3-schema-34384 ./anjir.py serve --schema`
- Exit: `0`
- Key output:
  - Operations: `health`, `roster`, `whoami`
  - `roster` dan `whoami` keduanya read.
  - `envelope` tidak ada.
  - Input keduanya `{}` only dengan `additionalProperties: false`.

**HTTP Read API**
Karena TCP listen diblokir sandbox, aku menjalankan real `anjirlib.api.http.Handler._route` melalui `socket.socketpair()` dengan bearer token dan served DB yang sama; ini mengeksekusi handler asli tanpa memalsukan routing.

- Command inti: `python3 - <<'PY'` menggunakan `anjirlib.api.http.Handler`, `FakeServer(token=..., db=...)`, dan request HTTP `GET/POST /v1/...`.
- `GET /v1/roster`
  - Status: `200`
  - Key body:
    ```json
    {
      "team": "F3 QA",
      "seats": [
        {
          "name": "qa",
          "nickname": "Luna Maya",
          "position": "QA Engineer",
          "character": "Independent verifier",
          "duties": "Exercise delivered behavior",
          "profile": null,
          "occupant": {
            "harness": "codex",
            "last_model": "recorded-model"
          }
        }
      ]
    }
    ```
- `GET /v1/whoami`
  - Status: `200`
  - Body:
    ```json
    {
      "principal": "agent_http",
      "name": null,
      "harness": null,
      "last_model": null,
      "seat": null
    }
    ```
- `GET /v1/envelope`
  - Status: `404`
  - Body: `{"error":"unknown operation envelope"}`
- `POST /v1/roster` dengan `{"extra":1}`
  - Status: `400`
  - Body: `{"error":"roster: $.extra: not allowed"}`
- Invalid roster:
  - Status: `422`
  - Body: `{"error":".../roster.toml: Expected '=' after a key in a key/value pair (at line 1, column 5)"}`
- Served-path check:
  - Served DB: `/private/tmp/anjir-f3-handler2-rn4tu0lh/served/state.db`
  - Decoy `ANJIR_DB`: `/private/tmp/anjir-f3-handler2-rn4tu0lh/decoy/state.db`
  - Result tetap membaca roster di sebelah served DB, bukan decoy.

**Recorded State / No Probe**
- Command: `python3 - <<'PY'` dengan `registry.call("roster"/"whoami", ...)`
- Session `qa` memakai socket `/definitely/not/a/live/socket` dan `last_seen=0`; tetap muncul sebagai:
  ```json
  {"harness":"codex","last_model":"recorded-model"}
  ```
- Roster file order preserved: `zebra` lalu `qa`.
- Optional kosong menjadi `null`.
- `whoami` named session mengembalikan seat tanpa `occupant`.
- Named session tanpa seat → `seat: null`.
- Unnamed session → `name`, `last_model`, `seat` semua `null`.
- Non-session → semua identity fields `null`.

**Envelope Compatibility**
- Command: `python3 - <<'PY'` membandingkan `9a27a28:anjir.py` dengan `anjirlib.core.envelope`.
- Build envelope cases: `5`
  - Mismatches: `0`
  - Cases: normal, reply/resend, FYI Claude, verdict, final hop.
- Reply/verdict parse cases: `7`
  - Mismatches: `0`
- Facade aliases:
  ```text
  build_envelope=True
  parse_reply_header=True
  parse_verdict=True
  ```

**Entry Surface**
- Direct dari cwd lain:
  - Exit: `0`
  - Output roster normal.
- Symlink dari cwd lain:
  - Exit: `0`
  - Output roster normal.
- `cmp direct.out symlink.out` → exit `0`
- `cmp direct.err symlink.err` → exit `0`

**Spec Deviation**
- Spec requirement: `docs/specs/2026-09-27-anjir-f3-design.md:158` sampai `:160` meminta plan merekam AD1/section-4 placement wording discrepancy sebagai foundation-doc correction.
- Evidence:
  - Command: `rg -n -i 'AD1|discrepan' docs/plans/2026-09-28-anjir-f3.md docs/decisions.md`
  - Exit: `1`
  - Output: tidak ada match.
  - `docs/plans/2026-09-28-anjir-f3.md:111` hanya memuat mapping F4–F11.
  - `docs/plans/2026-09-28-anjir-f3.md:113` bahkan menyatakan `docs/decisions.md stays as is`.
- Jadi acceptance procedural ini tidak dipenuhi.

**Final State**
- Command: `git status --short --branch`
- Exit: `0`
- Worktree kembali hanya berisi untracked F3 docs yang memang sudah ada di awal:
  ```text
  ?? docs/decisions.md
  ?? docs/intent/
  ?? docs/plans/2026-09-28-anjir-f3.md
  ?? docs/reviews/
  ?? docs/specs/2026-09-27-anjir-f3-design.md
  ```



## PM response (2026-09-28)

| Finding | PM response |
| --- | --- |
| Full suite exit 1 (24 errors) | Not a product defect. All 24 are `PermissionError` at TCP `bind` inside the QA sandbox; QA itself counted 0 assertion failures and exercised the real `Handler._route` via `socketpair` with correct results. The pm reran the suite on the host at 03:02 WIB: a1b891b = 486 OK on python3 3.14.7 and uv Python 3.12. |
| AD1/§4 discrepancy not recorded | Accepted. Plan revision 5.1 dropped it while fixing Opus m3. Recorded now as a `docs/decisions.md` row (2026-09-28, foundation-doc correction). No code change. |
