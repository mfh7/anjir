# ANJIR foundation F0-F2 Implementation Plan

Plan revision 6 (rev 6: Luna Maya `m-396574bcaecb`, the Codex SessionStart doctor test requires `warn`).
- Rev 5 (Fabian `m-5f07449d2e24`): a negative Content-Length is refused with 413; tests for the socket timeout and the registry cleanup; the Task 8 wording about the live gate.
- Process note (Fabian review 4): the executor ran Tasks 1-6 in the worktree before the rev 3 verdict. Nothing merged, and the results match the dry runs (427 after Task 6). The agreed order is verdict first, then execution; pm follows it from here on.
- Rev 4 (Luna Maya `m-72a38cd9151f`): the read-only setup order in Task 3. Her other two findings were already fixed in rev 3.
- Rev 2 (Luna Maya dry run `m-fd28ffd66fea`): the obsolete tomllib test is removed, so the count is 409; SSE polling is aligned with spec rev 9.
- Rev 3 (Fabian dry run `m-c3c1b7254d09`): a terminating SSE test; a deterministic snapshot fixture; `server_state` works on a read-only dir; `health` returns no path and reads no env; operations carry allowed principals; hardening (bytes compare, 1 MB body cap, socket timeout, Host check, token mode check); the gate command prints the summary lines; `waive` is characterised; Task 8 lists what the merge makes live.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix the `doctor` false fail and move to the Python 3.12 floor (F0). Close the seven test gaps (F1). Create the `anjirlib` package with the `db` module and the API skeleton: operation registry, `health`, identity resolver, and `anjir serve` with the read token, `serve.lock`, `/v1/events` and a 403 for writes (F2).

**Architecture:** `anjir/anjir.py` stays the CLI entry and the compatibility facade. New code lives in `anjir/anjirlib/` (imported as `anjirlib.*`, because `sys.path[0]` is `anjir/` when the script runs). No behaviour of existing commands changes. `anjir serve` is new and is started only by the user.

**Tech Stack:** Python stdlib only (`http.server.ThreadingHTTPServer`, `sqlite3`, `fcntl`, `secrets`, `hmac`), Python 3.12 floor, tested on `python3.12` and `python3` (3.14).

**Spec:** `docs/superpowers/specs/2026-09-25-anjir-foundation-design.md` rev 9 (AD3, AD4, AD8, AD9, §4, §5, §6 rows F0-F2).

**Approval scope:** the user approved (2026-09-25 17:50, "ye. lanjutkan tanpa hitl") writing this plan, the peer review, execution in a worktree, the Opus review and the merge. It does NOT cover global config changes, launchd, or starting `anjir serve` permanently.

## Global Constraints

- Stdlib only. Python 3.12 floor; the 3.9 compatibility code goes (Task 1).
- Work in worktree `~/work/worktrees/agent-orchestrator/f0f2`, branch `f0f2` from `master`.
- Gate after every task: `cd anjir && python3.12 -m unittest test_anjir > /tmp/f.log 2>&1; grep -E "^(Ran|OK|FAILED)" /tmp/f.log; python3 -m unittest test_anjir > /tmp/g.log 2>&1; grep -E "^(Ran|OK|FAILED)" /tmp/g.log`. Both must print `OK` with no skips. Output goes to a file because the shell filters it, and grep because tests also write to stdout.
- Tests never touch the real `~/.anjir`, `~/.claude`, `~/.codex` or tmux. `Base` sets `ANJIR_DB`, `CLAUDE_HOME` and `CODEX_HOME`, and `anjir serve` derives its token and lock paths from `dirname(ANJIR_DB)`.
- Expected counts: baseline 408 (3.12: OK, 0 skips; verified 2026-09-25). After Task 1: 409. After Tasks 2-4: 409 + the F1 tests you add (count them in the commit message). Tasks 5-7 add the numbers stated in each task. Fabian's rev 2 dry run: 408 → 409 → 412 → 415 → 420 → 420 → 426 → 436; rev 3 adds 1 test in Task 6 and 4 in Task 7.
- Commit messages end with the two attribution lines given by the session running the task.

## Review Focus

1. A second `anjir serve` while one runs must refuse and name the pid, and must not truncate the running server's pid file (Task 7 `test_second_serve_refused_and_pid_kept`).
2. Every write operation over HTTP returns 403 even with a valid token (Task 7 `test_write_refused_over_http`). F2 has no write operation yet, so the test registers a throwaway write operation.
3. A token file created by `serve` has mode 0600 and is not recreated on the next start (Task 7 `test_token_file_mode_and_reuse`).
4. The SSE stream delivers an event written through a *separate* connection after the stream started (Task 7 `test_events_stream_sees_a_later_write`).
5. The script still runs through a symlink from another cwd after `anjirlib` exists (Task 2 test, re-run in Task 5).

---

### Task 1 (F0): doctor SessionStart check; Python 3.12 floor

**Files:** Modify `anjir/anjir.py` (top of file; `_read_roster_file` near line 136; `doctor` near line 3150), `anjir/test_anjir.py` (lines 9-14 `HAS_TOMLLIB`/`NEEDS_TOMLLIB` and every `@NEEDS_TOMLLIB`; `TestDoctor`), `anjir/README.md`.

- [ ] **Step 1: failing tests** (in `TestDoctor`; the class writes hook files through a fixture list near line 1228, so follow its pattern for writing `settings.json`/`hooks.json`)

```python
    def test_session_start_hook_is_recognised(self):
        path = os.path.join(os.environ["CLAUDE_HOME"], "settings.json")
        with open(path, "w") as f:
            json.dump({"hooks": {"SessionStart": [{"hooks": [{"type": "command",
                       "command": "anjir session-start claude 2>/dev/null || true"}]}]}}, f)
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertTrue(any(l.startswith("ok") and "claude SessionStart hook" in l for l in lines), "\n".join(lines))

    def test_codex_session_start_missing_is_warn(self):
        lines, rc = anjir.doctor(self.conn, self.tmp.name, adapters=self.ad, which=self.host("exit 0"))
        self.assertTrue(any(l.startswith("warn") and "codex SessionStart hook" in l for l in lines), "\n".join(lines))
```

The `TestDoctor` fixture (near line 1228) writes a Codex `hooks.json` with only the Stop hook, so the second test requires `warn` exactly (Luna Maya rev 4: accepting `ok` too would hide a doctor that wrongly reports a missing hook as present).

- [ ] **Step 2: run, expect the first test to fail** (`python3.12 -m unittest test_anjir.TestDoctor`).

- [ ] **Step 3: implement**

In `doctor`, replace the claude SessionStart `add(...)` with:

```python
    add(*(("ok", "claude SessionStart hook")
          if any("anjir session-start claude" in c or "anjir register" in c
                 for c in _hook_commands(claude_settings, "SessionStart"))
          else ("fail", "claude SessionStart hook",
                f"`anjir session-start claude` not found under SessionStart in {claude_settings}")))
    add(*(("ok", "codex SessionStart hook")
          if any("anjir session-start codex" in c for c in _hook_commands(codex_hooks, "SessionStart"))
          else ("warn", "codex SessionStart hook",
                f"`anjir session-start codex` not found under SessionStart in {codex_hooks}")))
```

(`anjir register` stays accepted, so installs that predate C4 are not reported as broken.)

The 3.12 floor. At the very top of `anjir.py`, directly after the module docstring and before the existing `import argparse, ...` line, add:

```python
import sys
if sys.version_info < (3, 12):  # foundation spec AD9: the tested floor
    sys.stderr.write(f"anjir needs Python 3.12+ (this is {sys.version.split()[0]})\n")
    sys.exit(0 if sys.argv[1:2] in (["session-start"], ["codex-stop"], ["gate"]) else 2)  # hooks never fail a session
import tomllib
```

In `_read_roster_file`, delete the `try: import tomllib / except ImportError: raise RosterError(...)` block (tomllib is now imported at module level) and update its docstring: drop the sentence about Python 3.9. In `test_anjir.py`, delete lines 9-14 (the `try: import tomllib` block, `HAS_TOMLLIB` and `NEEDS_TOMLLIB`) and every `@NEEDS_TOMLLIB` decorator line, and delete `TestRoster.test_tomllib_missing_is_invalid_roster` (it tests the Python 3.9 path that no longer exists; Luna Maya dry run). Add one line to `README.md`: `Requires Python 3.12+ (tested on 3.12 and 3.14).`

- [ ] **Step 4: gate** (409 on both, no skips: 408 + 2 new − 1 obsolete).
- [ ] **Step 5: commit** `fix(anjir): F0 doctor recognises session-start hooks; Python 3.12 floor`.

---

### Task 2 (F1 items 1, 2, 7): entry path, import surface, pre-C4 migration

**Files:** Create `anjir/testdata/import_surface.txt`. Modify `anjir/test_anjir.py` (new class `TestFoundationNet` at the end).

- [ ] **Step 1: create the import-surface snapshot** from the current code, in the worktree:

```bash
cd ~/work/worktrees/agent-orchestrator/f0f2/anjir && mkdir -p testdata && python3.12 -c "import anjir; print('\n'.join(sorted(n for n in dir(anjir) if not n.startswith('__'))))" > testdata/import_surface.txt && wc -l testdata/import_surface.txt
```

- [ ] **Step 2: tests**

```python
class TestFoundationNet(Base):
    HERE = os.path.dirname(os.path.abspath(__file__))

    def run_entry(self, path, *args, cwd=None):
        env = {k: v for k, v in os.environ.items() if k not in ("CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID")}
        return subprocess.run([sys.executable, path, *args], cwd=cwd or self.tmp.name, env=env,
                              capture_output=True, text=True, timeout=60)

    def test_entry_runs_from_another_cwd_and_through_a_symlink(self):
        script = os.path.join(self.HERE, "anjir.py")
        link = os.path.join(self.tmp.name, "anjir-link")
        os.symlink(script, link)
        for path in (script, link):
            r = self.run_entry(path, "--help")
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertIn("session-start", r.stdout)
        r = self.run_entry(link, "roster")
        self.assertEqual(r.returncode, 0, r.stderr)

    def test_import_surface_is_kept(self):
        with open(os.path.join(self.HERE, "testdata", "import_surface.txt")) as f:
            expected = {l.strip() for l in f if l.strip()}
        missing = sorted(expected - set(dir(anjir)))
        self.assertEqual(missing, [], "names the facade must keep")

    def test_pre_c4_database_gets_handoffs_and_lineages(self):
        path = os.path.join(self.tmp.name, "prec4.db")
        old = sqlite3.connect(path)
        schema = anjir.SCHEMA
        for table in ("handoffs", "lineages"):
            start = schema.index(f"CREATE TABLE IF NOT EXISTS {table}(")
            schema = schema[:start] + schema[schema.index(";", start) + 1:]
        schema = schema.replace("CREATE UNIQUE INDEX IF NOT EXISTS handoffs_open_key ON handoffs(key) "
                                "WHERE state='open' AND key IS NOT NULL;", "")
        old.executescript(schema)
        old.commit(); old.close()
        rw = anjir.connect(path)
        tables = {r[0] for r in rw.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        self.assertTrue({"handoffs", "lineages"} <= tables)
        hid, _, _ = anjir.write_handoff(rw, "claude", "sid", "cc", self.tmp.name, "t", "body")
        self.assertEqual(rw.execute("SELECT state FROM handoffs WHERE id=?", (hid,)).fetchone()[0], "open")
        rw.close()
```

(`Base` must already import `sys`/`subprocess`/`sqlite3`; they are in the first import line of `test_anjir.py`. If `SCHEMA` spells the index statement differently, copy its exact text; the assertion is what matters.)

- [ ] **Step 3: run the class** (these characterise current behaviour, so they pass now). **Step 4: gate. Step 5: commit** `test(anjir): F1 entry path, import surface, pre-C4 migration`.

---

### Task 3 (F1 items 3, 4): read-only guards, install_hooks entry path

**Files:** Modify `anjir/test_anjir.py` (`TestFoundationNet`).

- [ ] **Step 1: characterise the read-only behaviour.** For each command below, run it against a truly read-only database, with `CLAUDE_CODE_SESSION_ID` set to a registered session. Build it in this order (Luna Maya dry run: a writable DB file inside a 0555 directory still accepts writes):
  1. Create the DB and the rows. Record the "before" row counts on that open connection.
  2. Close every connection, including `self.conn`, so the last close checkpoints and removes `-wal`/`-shm`.
  3. `chmod 0o444` the DB file, and any `-wal`/`-shm` file that is still there.
  4. `chmod 0o555` the directory.
  5. Restore the modes in `finally`; reopen `self.conn` if the test class needs it for tearDown. Record the exit code and the first line of stderr the *current* code gives:
  - `send --conv c --to x hi`
  - `wrap --title t` (body "b")
  - `handover --seat pm --file <file>`
  - `extend --conv c --reason r`
  - `adopt --block m-x`
  - `register --name n`
  - `waive --msg m-x --reason r --by-user` (reviewer observed exit 4, `waive needs --by-user from the user's own terminal`)

  Pin them as a table test (`test_read_only_database_refusals`) that asserts each exit code and a stable substring of the message, plus that no command changed row counts. Restore the directory mode in `finally`. This pins current behaviour. If a command crashes with a traceback today, pin the exit code and add a `# F1 finding:` comment naming it; do not fix it here.

- [ ] **Step 2: install_hooks names the entry script**

```python
    def test_install_hooks_names_the_entry_script(self):
        repo = os.path.join(self.tmp.name, "r")
        subprocess.run(["git", "init", "-q", repo], check=True)
        with mock.patch.object(anjir.shutil, "which", return_value=None):
            anjir.install_hooks(repo)
        with open(os.path.join(repo, ".git", "hooks", "pre-commit")) as f:
            text = f.read()
        self.assertIn(shlex.quote(os.path.abspath(anjir.__file__)), text)
        self.assertTrue(os.path.abspath(anjir.__file__).endswith(os.path.join("anjir", "anjir.py")))

    def test_generated_hook_passes_when_anjir_is_missing(self):
        repo = os.path.join(self.tmp.name, "r2")
        subprocess.run(["git", "init", "-q", repo], check=True)
        anjir.install_hooks(repo, anjir_bin=os.path.join(self.tmp.name, "gone"), python=sys.executable)
        env = dict(os.environ, CLAUDE_CODE_SESSION_ID="sid")
        r = subprocess.run([os.path.join(repo, ".git", "hooks", "pre-commit")], env=env,
                           capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0)
        self.assertIn("not found; not gating", r.stderr)
```

(Add `shlex` to the first import line of `test_anjir.py` if it is missing.) The first test turns into the regression guard for Task 5 and later moves: `install_hooks` must keep naming `anjir/anjir.py` after the code moves into `anjirlib`.

- [ ] **Step 3: run, gate, commit** `test(anjir): F1 read-only refusals and install_hooks entry path`.

---

### Task 4 (F1 items 5, 6): output snapshots, tail helpers

**Files:** Create `anjir/testdata/snapshot_status.txt`, `snapshot_standup.txt`, `snapshot_log.txt`. Modify `anjir/test_anjir.py` (`TestFoundationNet`).

- [ ] **Step 1: a fixed fixture.** Add a helper `fixture_db(self)` that builds a small deterministic DB with fixed timestamps: two sessions (`cc` claude, `terra` codex), one conversation with a question, an answer and a `--verdict` request, one open handoff. While the fixture is built and while the renderers run, these must be pinned:
- every `time.time()`: `mock.patch.object(anjir.time, "time", return_value=1790000000.0)`;
- ids: patch `anjir.uuid.uuid4` with a counter that returns `uuid.UUID(int=n << 80)` for n = 1, 2, 3 …;
- the timezone: set `os.environ["TZ"] = "UTC"` and call `time.tzset()`, restoring the old value and calling `time.tzset()` again in cleanup, because the renderers print local time.

Fake adapters: the `Fake` class, all alive.

- [ ] **Step 2: generate the snapshots from the current code**, once, and commit them:
  - `status_text(conn, all_projects=True, adapters=fake)`;
  - `standup_text(conn, since="24h", all_projects=True, adapters=fake, now=1790000000.0)`;
  - `log_text(conn, "<conv>", adapters=fake)`.

  The test compares against the files byte for byte. If the temp dir path appears in an output, replace it with `<TMP>` in both places; if it never appears, skip the replacement. `doctor` is not snapshotted: it probes live binaries. Its checks are covered by `TestDoctor`.

- [ ] **Step 3: tail helper unit tests** (direct, no session-start):
  - `_tail` keeps the newest exchange and puts the assistant text first within the budget;
  - `_fit` output is at most `max_tokens` by `tokens()` and ends with `DELIM_CLOSE`;
  - `_cc_chain` returns the live branch when an abandoned branch exists (two assistant rows sharing a parent);
  - `codex_messages` drops user texts starting with `<` or `# AGENTS.md`.

  Write them with literal inputs, asserting exact outputs.

- [ ] **Step 4: run, gate, commit** `test(anjir): F1 renderer snapshots and tail helper units`.

---

### Task 5 (F2a): package skeleton and `db` move

**Files:** Create `anjir/anjirlib/__init__.py`, `anjir/anjirlib/core/__init__.py`, `anjir/anjirlib/core/errors.py`, `anjir/anjirlib/core/db.py`. Modify `anjir/anjir.py`.

- [ ] **Step 1: pure move.** Create:

`anjir/anjirlib/__init__.py`:
```python
"""anjirlib: the ANJIR core and API (foundation spec docs/superpowers/specs/2026-09-25-anjir-foundation-design.md)."""
```
`anjir/anjirlib/core/__init__.py`: an empty file with the docstring `"""Core: ledger, protocol, adapters, operations."""`.

`anjir/anjirlib/core/errors.py`: move `class AnjirError` there, verbatim.

`anjir/anjirlib/core/db.py`: move these verbatim, in this order, with the imports they need (`contextlib, json, os, sqlite3, time`):
- `SCHEMA`
- `MIGRATIONS`
- `db_path`
- `connect`
- `tx`
- `event`
- `_col`
- `_try_event` (near line 1231)
- `_checkpoint` (near line 2111)

Keep their comments. Header docstring: `"""SQLite ledger (foundation spec AD2): schema, migrations, connections, transactions, events."""`.

In `anjir.py`, delete those definitions. Directly after the stdlib import lines (after `import tomllib` and `from datetime import datetime`), add:

```python
from anjirlib.core.errors import AnjirError  # noqa: F401  foundation F2: facade re-exports (spec §5)
from anjirlib.core.db import (SCHEMA, MIGRATIONS, db_path, connect, tx, event, _col, _try_event,  # noqa: F401
                              _checkpoint)
```

`HOP_UNIT, HOP_CEILING` stay in `anjir.py` (protocol). Callers inside `anjir.py` keep calling the bare names. `mock.patch.object(anjir, "connect")` still reaches them, because they look up `anjir`'s globals.

- [ ] **Step 2: gate** (count unchanged from Task 4). The Task 2 entry test and the import-surface test must pass. **Step 3: commit** `refactor(anjir): F2 anjirlib package and db module (pure move)`.

---

### Task 6 (F2b): operation registry, schema check, `health`, identity resolver

**Files:** Create `anjir/anjirlib/api/__init__.py`, `anjir/anjirlib/api/registry.py`, `anjir/anjirlib/api/ops_core.py`, `anjir/anjirlib/core/identity.py`. Test: new class `TestApiRegistry(Base)`.

- [ ] **Step 1: failing tests**

```python
class TestApiRegistry(Base):
    def setUp(self):
        super().setUp()
        from anjirlib.api import registry, ops_core  # noqa: F401
        from anjirlib.core import identity
        self.registry, self.identity = registry, identity

    def test_health_is_a_read_operation_matching_its_schema(self):
        op = self.registry.get("health")
        self.assertEqual(op.kind, self.registry.READ)
        out = self.registry.call("health", self.conn, {"principal": "terminal"})
        self.assertEqual(self.registry.check(op.output, out), [])
        self.assertTrue(out["ok"])

    def test_schema_lists_operations_and_is_json(self):
        doc = json.loads(json.dumps(self.registry.schema()))
        self.assertIn("health", doc["operations"])
        self.assertEqual(doc["operations"]["health"]["kind"], "read")
        self.assertEqual(doc["operations"]["health"]["principals"], ["any"])

    def test_write_operations_default_to_paired(self):
        name = "test_registry_write_probe"
        self.addCleanup(self.registry._OPS.pop, name, None)
        self.registry.operation(name, self.registry.WRITE, {"type": "object"}, {"type": "object"})(
            lambda conn, identity: {})
        self.assertEqual(self.registry.get(name).principals, ("paired",))

    def test_unknown_input_is_refused(self):
        with self.assertRaises(ValueError):
            self.registry.call("health", self.conn, {"principal": "terminal"}, {"bogus": 1})

    def test_duplicate_registration_refused(self):
        with self.assertRaises(ValueError):
            self.registry.operation("health", self.registry.READ, {}, {})(lambda conn, identity: {})

    def test_check_validator(self):
        s = {"type": "object", "required": ["a"], "properties": {"a": {"type": "integer"}, "b": {"type": "array",
             "items": {"type": "string"}}}, "additionalProperties": False}
        self.assertEqual(self.registry.check(s, {"a": 1, "b": ["x"]}), [])
        self.assertTrue(self.registry.check(s, {"a": True}))  # bool is not an integer
        self.assertTrue(self.registry.check(s, {"b": [1]}))
        self.assertTrue(self.registry.check(s, {"a": 1, "c": 0}))

    def test_identity_from_env_mirrors_caller_row(self):
        anjir.upsert_session(self.conn, "cc", "claude", "sid", None, "/w", None, "t", adapters={"claude": Fake()})
        f = self.identity.from_env
        self.assertEqual(f(self.conn, {"CLAUDE_CODE_SESSION_ID": "sid"})["name"], "cc")
        self.assertEqual(f(self.conn, {"CODEX_THREAD_ID": "t9", "CLAUDE_CODE_SESSION_ID": "sid"})["name"], "cc")
        self.assertEqual(f(self.conn, {"CODEX_THREAD_ID": "t9"}),
                         {"principal": "session", "harness": "codex", "native_id": "t9", "name": None})
        self.assertEqual(f(self.conn, {}), {"principal": "terminal"})
        self.assertEqual(self.identity.http_agent(), {"principal": "agent_http"})
```

- [ ] **Step 2: run, expect ImportError.**

- [ ] **Step 3: implement**

`anjir/anjirlib/api/__init__.py`: docstring only, `"""API: operation registry and the localhost HTTP server (foundation spec AD3/AD4)."""`.

`anjir/anjirlib/api/registry.py`:
```python
"""Operation registry (foundation spec AD3/AD4): the one contract behind the CLI, hooks and HTTP.
Only public use cases from the spec's closed list are registered; internal helpers never are."""
API_VERSION = 1
READ, WRITE = "read", "write"
_OPS = {}


ANY, PAIRED = "any", "paired"  # allowed principals (spec AD3/AD8); FA adds the pairing that proves "paired"


class Operation:
    __slots__ = ("name", "kind", "fn", "input", "output", "doc", "principals")

    def __init__(self, name, kind, fn, input, output, doc, principals):
        self.name, self.kind, self.fn, self.input, self.output = name, kind, fn, input, output
        self.doc, self.principals = doc, principals


def operation(name, kind, input, output, principals=None):
    """Register fn(conn, identity, **args) -> dict under NAME. Default principals: reads ANY, writes PAIRED."""
    if kind not in (READ, WRITE):
        raise ValueError(f"operation {name}: kind must be read or write")
    principals = tuple(principals or ((ANY,) if kind == READ else (PAIRED,)))

    def deco(fn):
        if name in _OPS:
            raise ValueError(f"operation {name} is registered twice")
        _OPS[name] = Operation(name, kind, fn, input, output, (fn.__doc__ or "").strip(), principals)
        return fn
    return deco


def get(name):
    return _OPS.get(name)


def names():
    return sorted(_OPS)


def call(name, conn, identity, args=None):
    """In-process call, the way the CLI and hooks use operations. Raises KeyError or ValueError (bad input)."""
    op = _OPS[name]
    args = {} if args is None else args
    errors = check(op.input, args)
    if errors:
        raise ValueError(f"{name}: " + "; ".join(errors))
    return op.fn(conn, identity, **args)


def schema():
    return {"$schema": "https://json-schema.org/draft/2020-12/schema", "title": "anjir API",
            "api_version": API_VERSION,
            "operations": {n: {"kind": o.kind, "doc": o.doc, "principals": list(o.principals),
                               "input": o.input, "output": o.output}
                           for n, o in sorted(_OPS.items())}}


_TYPES = {"object": dict, "array": list, "string": str, "integer": int, "number": (int, float),
          "boolean": bool, "null": type(None)}


def check(schema, value, path="$"):
    """A small JSON-schema subset (type, enum, required, properties, additionalProperties, items).
    ponytail: enough for our own schemas; switch to a full validator only if schemas outgrow this."""
    t = schema.get("type")
    if t:
        types = t if isinstance(t, list) else [t]
        if not any(isinstance(value, _TYPES[x]) and not (x in ("integer", "number") and isinstance(value, bool))
                   for x in types):
            return [f"{path}: expected {t}"]
    errs = []
    if "enum" in schema and value not in schema["enum"]:
        errs.append(f"{path}: not one of {schema['enum']}")
    if isinstance(value, dict):
        errs += [f"{path}.{k}: required" for k in schema.get("required", []) if k not in value]
        props = schema.get("properties", {})
        for k, v in value.items():
            if k in props:
                errs += check(props[k], v, f"{path}.{k}")
            elif schema.get("additionalProperties") is False:
                errs.append(f"{path}.{k}: not allowed")
    if isinstance(value, list) and "items" in schema:
        for i, v in enumerate(value):
            errs += check(schema["items"], v, f"{path}[{i}]")
    return errs
```

`anjir/anjirlib/api/ops_core.py`:
```python
"""Core operations available from F2 (foundation spec §6)."""
from anjirlib.api import registry


@registry.operation("health", registry.READ,
                    input={"type": "object", "additionalProperties": False},
                    output={"type": "object", "required": ["ok", "api_version", "events_max_id"],
                            "additionalProperties": False,
                            "properties": {"ok": {"type": "boolean"}, "api_version": {"type": "integer"},
                                           "events_max_id": {"type": "integer"}}})
def health(conn, identity):
    """The API and the ledger are reachable; events_max_id lets a client resume /v1/events.
    No paths and no environment reads: operations get everything from conn and identity (spec AD3)."""
    return {"ok": True, "api_version": registry.API_VERSION,
            "events_max_id": conn.execute("SELECT COALESCE(MAX(id), 0) FROM events").fetchone()[0]}
```

`anjir/anjirlib/core/identity.py`:
```python
"""Caller identity (foundation spec AD3/AD8): resolved once at the edge and passed to operations as data.
Operations never read the environment, cwd or tty themselves."""


def from_env(conn, env):
    """A harness session, as whoami/_caller_row resolve it (CODEX_THREAD_ID first); else the plain terminal.
    'terminal' is not 'user': nothing here proves a human (AD8)."""
    tid, sid = env.get("CODEX_THREAD_ID"), env.get("CLAUDE_CODE_SESSION_ID")
    for harness, nid in (("codex", tid), ("claude", sid)):
        if nid:
            row = conn.execute("SELECT name FROM sessions WHERE harness=? AND native_id=?", (harness, nid)).fetchone()
            if row is not None:
                return {"principal": "session", "harness": harness, "native_id": nid, "name": row[0]}
    if tid or sid:
        harness, nid = ("codex", tid) if tid else ("claude", sid)
        return {"principal": "session", "harness": harness, "native_id": nid, "name": None}
    return {"principal": "terminal"}


def http_agent():
    """Anyone holding the disk read token: a local agent at best, never the user (AD8)."""
    return {"principal": "agent_http"}
```

- [ ] **Step 4: class green, gate (+7), commit** `feat(anjir): F2 operation registry, health, identity resolver`.

---

### Task 7 (F2c): `anjir serve`, token, lock, `/v1/events`, 403 writes, doctor check

**Files:** Create `anjir/anjirlib/api/http.py`. Modify `anjir/anjir.py` (`main()` parser and dispatch; `doctor`). Test: new class `TestApiServer(Base)`.

- [ ] **Step 1: failing tests**

```python
import urllib.request, urllib.error, threading  # add to the first import line instead if you prefer


class TestApiServer(Base):
    def setUp(self):
        super().setUp()
        from anjirlib.api import http as api_http, registry
        self.api, self.registry = api_http, registry
        self.srv = api_http.make_server("127.0.0.1", 0)
        self.addCleanup(self.srv.server_close)
        self.addCleanup(self.srv.shutdown)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.base = f"http://127.0.0.1:{self.srv.server_address[1]}"
        self.token = api_http.read_token()

    def req(self, path, token="ok", data=None):
        r = urllib.request.Request(self.base + path, data=None if data is None else json.dumps(data).encode(),
                                   method="GET" if data is None else "POST")
        if token:
            r.add_header("Authorization", f"Bearer {self.token if token == 'ok' else token}")
        try:
            with urllib.request.urlopen(r, timeout=10) as resp:
                return resp.status, json.loads(resp.read())
        except urllib.error.HTTPError as e:
            return e.code, json.loads(e.read())

    def test_auth_required(self):
        self.assertEqual(self.req("/v1/health", token=None)[0], 401)
        self.assertEqual(self.req("/v1/health", token="wrong")[0], 401)

    def test_health_over_http_matches_schema(self):
        code, body = self.req("/v1/health")
        self.assertEqual(code, 200)
        self.assertEqual(self.registry.check(self.registry.get("health").output, body), [])

    def test_unknown_route_and_operation(self):
        self.assertEqual(self.req("/v1/nope")[0], 404)
        self.assertEqual(self.req("/v2/health")[0], 404)

    def test_write_refused_over_http(self):
        name = "test_write_probe"
        self.addCleanup(self.registry._OPS.pop, name, None)
        self.registry.operation(name, self.registry.WRITE, {"type": "object"}, {"type": "object"})(
            lambda conn, identity, **a: {"done": True})
        code, body = self.req(f"/v1/{name}", data={})
        self.assertEqual(code, 403)
        self.assertIn("paired principal", body["error"])
        self.doCleanups()  # the probe must not leak into the global registry
        self.assertIsNone(self.registry.get(name))

    def test_token_file_mode_and_reuse(self):
        path = self.api.token_path()
        self.assertEqual(os.stat(path).st_mode & 0o777, 0o600)
        self.assertEqual(self.api.read_token(create=True), self.token)

    def test_events_stream_sees_a_later_write(self):
        with anjir.tx(self.conn):
            anjir.event(self.conn, "old_event")
        start = self.req("/v1/health")[1]["events_max_id"]
        r = urllib.request.Request(f"{self.base}/v1/events?after={start}")
        r.add_header("Authorization", f"Bearer {self.token}")
        resp = urllib.request.urlopen(r, timeout=10)
        other = anjir.connect(self.db)  # a separate connection writes after the stream started
        with anjir.tx(other):
            anjir.event(other, "probe_event", x=1)
        other.close()
        seen, deadline = "", time.monotonic() + 10
        while '"kind": "probe_event"' not in seen and time.monotonic() < deadline:
            line = resp.readline().decode()
            if not line:  # stream closed
                break
            seen += line
        resp.close()
        self.assertIn('"kind": "probe_event"', seen)
        self.assertIn('"x": 1', seen)
        self.assertNotIn("old_event", seen)  # ?after= skips what came before

    def test_second_serve_refused_and_pid_kept(self):
        lock = self.api.acquire_lock()
        self.addCleanup(lock.close)
        with self.assertRaises(RuntimeError) as cm:
            self.api.acquire_lock()
        self.assertIn(str(os.getpid()), str(cm.exception))
        with open(self.api.lock_path()) as f:
            self.assertEqual(f.read().strip(), str(os.getpid()))
        self.assertEqual(self.api.server_state(), ("running", str(os.getpid())))

    def test_foreign_host_header_refused(self):
        r = urllib.request.Request(self.base + "/v1/health", headers={"Host": "evil.example:80",
                                                                      "Authorization": f"Bearer {self.token}"})
        with self.assertRaises(urllib.error.HTTPError) as cm:
            urllib.request.urlopen(r, timeout=10)
        self.assertEqual(cm.exception.code, 403)

    def test_body_too_large_and_non_ascii_auth(self):
        r = urllib.request.Request(self.base + "/v1/health", data=b"{}", method="POST",
                                   headers={"Authorization": f"Bearer {self.token}",
                                            "Content-Length": str(2 << 20)})
        with self.assertRaises(urllib.error.HTTPError) as cm:
            urllib.request.urlopen(r, timeout=10)
        self.assertEqual(cm.exception.code, 413)
        neg = urllib.request.Request(self.base + "/v1/health", data=b"{}", method="POST",
                                     headers={"Authorization": f"Bearer {self.token}", "Content-Length": "-1"})
        with self.assertRaises(urllib.error.HTTPError) as cm:
            urllib.request.urlopen(neg, timeout=10)
        self.assertEqual(cm.exception.code, 413)
        s = socket.create_connection(("127.0.0.1", self.srv.server_address[1]), timeout=10)
        s.sendall("GET /v1/health HTTP/1.0\r\nHost: 127.0.0.1\r\nAuthorization: Bearer é\r\n\r\n".encode())
        self.assertIn(b" 401 ", s.recv(200))
        s.close()

    def test_stalled_client_is_dropped(self):
        with mock.patch.object(self.api.Handler, "timeout", 1):
            s = socket.create_connection(("127.0.0.1", self.srv.server_address[1]), timeout=10)
            s.sendall(b"GET /v1/health HTTP/1.1\r\n")  # never finishes the headers
            t0 = time.monotonic()
            self.assertEqual(s.recv(100), b"")  # the server closes the connection
            self.assertLess(time.monotonic() - t0, 5)
            s.close()

    def test_group_readable_token_refused(self):
        os.chmod(self.api.token_path(), 0o644)
        with self.assertRaises(RuntimeError):
            self.api.read_token()
        os.chmod(self.api.token_path(), 0o600)

    def test_server_state_on_read_only_dir(self):
        lock = self.api.acquire_lock()
        lock.close()
        d = os.path.dirname(self.api.lock_path())
        os.chmod(self.api.lock_path(), 0o444)
        os.chmod(d, 0o555)
        try:
            self.assertEqual(self.api.server_state()[0], "stopped")
        finally:
            os.chmod(d, 0o755)
            os.chmod(self.api.lock_path(), 0o644)

    def test_non_local_host_refused(self):
        with self.assertRaises(ValueError):
            self.api.make_server("0.0.0.0", 0)

    def test_cli_schema(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(anjir.main(["serve", "--schema"]), 0)
        self.assertIn("health", json.loads(out.getvalue())["operations"])
```

In `TestDoctor`, add a test that asserts `warn` with "api server" when no server runs (the default in tests).

- [ ] **Step 2: run, expect ImportError.**

- [ ] **Step 3: implement** `anjir/anjirlib/api/http.py`:

```python
"""`anjir serve` (foundation spec AD3/AD4/AD8): localhost HTTP over the operation registry.
The disk token grants reads and the event stream only; every write answers 403 until the principal slice (FA)."""
import fcntl, hmac, json, os, secrets, time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

from anjirlib.api import ops_core, registry  # noqa: F401  ops_core registers its operations on import
from anjirlib.core import db, identity

LOCAL_HOSTS = ("127.0.0.1", "localhost")
EVENTS_POLL_S = 0.5  # ponytail: polls max(events.id) every 0.5 s (spec AD4 rev 9); kqueue only if latency matters
HEARTBEAT_S = 15
WRITE_REFUSED = "write operations need a paired principal (FA)"


def anjir_dir():
    return os.path.dirname(db.db_path())


def token_path():
    return os.path.join(anjir_dir(), "api-token")


def lock_path():
    return os.path.join(anjir_dir(), "serve.lock")


def read_token(create=False):
    """The read token (AD3). Created once with mode 0600, never rewritten; refused if group or others can read it."""
    path = token_path()
    if create:
        os.makedirs(os.path.dirname(path), exist_ok=True)
        try:
            fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        except FileExistsError:
            pass
        else:
            with os.fdopen(fd, "w") as f:
                f.write(secrets.token_urlsafe(32))
    if os.stat(path).st_mode & 0o077:
        raise RuntimeError(f"{path} must be mode 0600 (chmod 600 {path})")
    with open(path) as f:
        return f.read().strip()


def acquire_lock():
    """One server per machine (AD3). Returns the open lock file; a second caller gets RuntimeError with the pid."""
    os.makedirs(anjir_dir(), exist_ok=True)
    f = open(lock_path(), "a+")
    try:
        fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError:
        f.seek(0)
        pid = f.read().strip() or "?"
        f.close()
        raise RuntimeError(f"anjir serve is already running (pid {pid})")
    f.seek(0)
    f.truncate()
    f.write(str(os.getpid()))
    f.flush()
    return f


def server_state():
    """('running', pid), ('stopped', None) or ('unknown', reason), for doctor; never keeps the lock.
    Opens the lock read-only, so doctor works in a read-only ~/.anjir (the Codex sandbox)."""
    if not os.path.exists(lock_path()):
        return "stopped", None
    try:
        with open(lock_path(), "r") as f:
            try:
                fcntl.flock(f, fcntl.LOCK_SH | fcntl.LOCK_NB)
            except BlockingIOError:
                return "running", f.read().strip() or None
            fcntl.flock(f, fcntl.LOCK_UN)
    except OSError as e:
        return "unknown", str(e)
    return "stopped", None


MAX_BODY = 1 << 20  # 1 MB


class Handler(BaseHTTPRequestHandler):
    server_version = "anjir"
    timeout = 30  # socket timeout: a client that stalls cannot hold a thread forever

    def log_message(self, fmt, *args):  # quiet: the events table is the audit trail
        pass

    def _send(self, code, obj):
        body = json.dumps(obj, ensure_ascii=False).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def _route(self, method):
        url = urlparse(self.path)
        host = (self.headers.get("Host") or "").rsplit(":", 1)[0]
        if host not in LOCAL_HOSTS:  # DNS rebinding: only localhost names reach the API
            return self._send(403, {"error": "host not allowed"})
        got = self.headers.get("Authorization", "").encode("utf-8", "replace")
        if not hmac.compare_digest(got, f"Bearer {self.server.token}".encode()):
            return self._send(401, {"error": "missing or wrong bearer token"})
        parts = url.path.strip("/").split("/")
        if len(parts) != 2 or parts[0] != "v1":
            return self._send(404, {"error": f"no route {url.path}"})
        if parts[1] == "events" and method == "GET":
            return self._events(parse_qs(url.query))
        op = registry.get(parts[1])
        if op is None:
            return self._send(404, {"error": f"unknown operation {parts[1]}"})
        if op.kind == registry.WRITE:
            return self._send(403, {"error": WRITE_REFUSED})
        args = {}
        if method == "POST":
            try:
                size = int(self.headers.get("Content-Length") or 0)
            except ValueError:
                return self._send(400, {"error": "bad Content-Length"})
            if size < 0 or size > MAX_BODY:  # -1 would read until the client closes (Fabian rev 4)
                return self._send(413, {"error": f"body over {MAX_BODY} bytes"})
            try:
                args = json.loads(self.rfile.read(size) or b"{}")
            except ValueError:
                return self._send(400, {"error": "body is not JSON"})
        conn = db.connect(self.server.db, readonly=True)
        try:
            result = registry.call(op.name, conn, identity.http_agent(), args)
        except ValueError as e:
            return self._send(400, {"error": str(e)})
        finally:
            conn.close()
        self._send(200, result)

    def do_GET(self):
        self._route("GET")

    def do_POST(self):
        self._route("POST")

    def _events(self, query):
        try:
            last = int((query.get("after") or ["0"])[0])
        except ValueError:
            return self._send(400, {"error": "after must be an integer"})
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.end_headers()
        conn = db.connect(self.server.db, readonly=True)
        beat = time.monotonic()
        try:
            while not self.server.stopping:
                rows = conn.execute("SELECT id, at, kind, conv_id, msg_id, detail FROM events WHERE id>? "
                                    "ORDER BY id LIMIT 500", (last,)).fetchall()
                for r in rows:
                    last = r["id"]
                    data = json.dumps({"id": r["id"], "at": r["at"], "kind": r["kind"], "conv_id": r["conv_id"],
                                       "msg_id": r["msg_id"], "detail": json.loads(r["detail"] or "{}")},
                                      ensure_ascii=False)
                    self.wfile.write(f"id: {last}\nevent: {r['kind']}\ndata: {data}\n\n".encode())
                if rows:
                    self.wfile.flush()
                    beat = time.monotonic()
                elif time.monotonic() - beat > HEARTBEAT_S:
                    self.wfile.write(b": ping\n\n")
                    self.wfile.flush()
                    beat = time.monotonic()
                else:
                    time.sleep(EVENTS_POLL_S)
        except (BrokenPipeError, ConnectionResetError):
            pass
        finally:
            conn.close()


class Server(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, addr, token, db_file):
        super().__init__(addr, Handler)
        self.token, self.db, self.stopping = token, db_file, False

    def shutdown(self):
        self.stopping = True
        super().shutdown()


def make_server(host="127.0.0.1", port=7788):
    if host not in LOCAL_HOSTS:
        raise ValueError(f"anjir serve binds to localhost only, not {host}")
    path = db.db_path()
    db.connect(path).close()  # create or migrate the schema before read-only readers attach
    return Server((host, port), read_token(create=True), path)


def serve(host, port):
    lock = acquire_lock()
    try:
        srv = make_server(host, port)
        print(f"anjir serve on http://{host}:{srv.server_address[1]} (read token: {token_path()})", flush=True)
        srv.serve_forever()
    finally:
        lock.close()
```

`main()` parser (next to the other `sub.add_parser` lines):
```python
    sv = sub.add_parser("serve"); sv.add_argument("--host", default="127.0.0.1")
    sv.add_argument("--port", type=int, default=7788); sv.add_argument("--schema", action="store_true")
```
Dispatch, inside the main `try:` right after the `doctor` branch:
```python
        if a.cmd == "serve":  # foundation F2: started by the user only, never by a hook (spec AD3)
            from anjirlib.api import http as api_http
            if a.schema:
                print(json.dumps(api_http.registry.schema(), indent=2, ensure_ascii=False))
                return 0
            try:
                api_http.serve(a.host, a.port)
            except (RuntimeError, ValueError) as ex:
                raise AnjirError(str(ex), 2)
            except KeyboardInterrupt:
                pass
            return 0
```
`doctor`, after the hook checks:
```python
    from anjirlib.api import http as api_http
    state, info = api_http.server_state()
    add(*(("ok", "api server", f"running (pid {info})") if state == "running"
          else ("warn", "api server", f"state unknown: {info}") if state == "unknown"
          else ("warn", "api server", "not running; start it with `anjir serve` (nothing depends on it)")))
```

- [ ] **Step 4: class green; gate (+15: 14 `TestApiServer` tests and 1 doctor test).** If an existing `TestDoctor` test asserts the exact list of check lines, add the new line to it, and say so in the commit message.
- [ ] **Step 5: commit** `feat(anjir): F2 anjir serve - localhost API, read token, lock, events stream, 403 writes`.

---

### Task 8 (pm): review, merge, report

- [ ] Opus whole-branch review; fix the accepted findings with tests.
- [ ] Know what goes live (Fabian review 10). Commits in the worktree already run the live `anjir gate` hooks against the real `~/.anjir/state.db`. They read it, and they may write best-effort events through `_try_event`; that is harmless. The merge switches the live `anjir` at once through the `~/.local/bin/anjir` symlink: the 3.12 guard, the `anjirlib` imports, and the new doctor lines. All hooks call it.
- [ ] Merge `f0f2` into `master`; gate on master (`python3.12` and `python3`). Right after the merge, run `anjir --help`, `anjir whoami` and `echo '{}' | anjir session-start claude; echo rc=$?` through the symlink from another cwd. If any of them fails, `git revert -m 1` the merge at once and report.
- [ ] Smoke on master: `anjir doctor` shows no `fail` for SessionStart; `anjir serve --schema` prints `health`. Starting `anjir serve` is allowed only as a short foreground smoke test with `ANJIR_DB` pointing to a scratch dir, never against `~/.anjir`.
- [ ] Update memory `project_anjir_foundation.md`; report to the user.
