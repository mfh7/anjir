# ANJIR FU: uv packaging Implementation Plan

Plan revision 5 (rev 5: Opus whole-branch review fixes 1-9, 11; 10 accepted as is). Rev 4 (rev 4: pm literal dry run of Tasks 1-5 on `fu-pm-dryrun`, 449/456/462/464/466 OK on 3.12 and 3.14 after 4 test fixes: WRAPPER path, cleanup order, doctor line match, TestDoctor venv fixture). Rev 3 ( Luna Maya `m-72256193a6d3`, the wrapper creates the marker's parent dir). Rev 2 ( Luna Maya `m-7aa7b43f9eaf` blocking 1, installer refuses paths sed cannot carry; Fabian `m-2e3403adaf0b` notes 1-7). Rev 1: pm `claude-opus-5-5`, 2026-09-25.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Run anjir from a uv-managed Python 3.12 venv at `~/.anjir/venv` through a wrapper at `~/.anjir/bin/anjir`, so a Homebrew Python upgrade cannot break it. A broken venv never blocks a session and is never silent.

**Architecture:** `pyproject.toml` + `uv.lock` make the repo a uv project with no dependencies and `package = false`: the venv only supplies a pinned interpreter, and the wrapper runs `<repo>/anjir.py` with it. So `sys.path[0]` stays the repo root (spec §4), edits in the master checkout are live, and there is no build backend. The wrapper applies the hook rule when the venv is broken. Gate hooks call the wrapper directly instead of `python anjir.py`.

**Tech Stack:** Python stdlib only, uv 0.12 (`/opt/homebrew/bin/uv`), POSIX `sh`.

**Spec:** `docs/specs/2026-09-25-anjir-foundation-design.md` rev 12, AD9 ("Stack and packaging") and §4.

**Approval scope:** the user chose FU before FV (2026-09-25 23:48). That covers writing this plan and its review. It does NOT cover executing Tasks 1-5, the live migration (Task 6: `uv python install 3.12`, `uv sync`, changing `~/.local/bin/anjir`, reinstalling gate hooks), or the merge. Each needs the user's explicit go after the reviews.

## Global Constraints

- Stdlib only. `dependencies = []`. Python floor 3.12 (`requires-python = ">=3.12"`).
- Hot path (`session-start`, `codex-stop`, `gate`, `send`) imports stdlib only; the wrapper adds one `exec`, no `uv` call at runtime.
- Venv: `~/.anjir/venv` (override `ANJIR_VENV`, used by tests). Wrapper: `~/.anjir/bin/anjir`. `~/.local/bin/anjir` points to the wrapper.
- Broken venv: exit 0 for `session-start`, `codex-stop`, `gate`; exit 2 otherwise; one stderr line naming the fix (`uv sync`). Gate's line is exactly `anjir gate: venv broken (run uv sync); NOT gating`.
- The wrapper touches the marker `<dir of ANJIR_DB, default ~/.anjir>/venv_was_broken`; the next working run records event `venv_was_broken` and removes the marker; `standup` shows it.
- `anjir doctor` reports `fail` for a broken venv.
- Hands-on tests of a worktree use `uv run --project <worktree> python anjir.py ...` (or `python3.12 anjir.py`), never re-pointing the global symlink.
- Tests stay runnable with `python3.12 -m unittest discover -s tests -t tests` and `python3` (3.14). Expected count: 449 before; each task states its additions.
- Gate after every task, from the worktree root: `python3.12 -m unittest discover -s tests -t tests > /tmp/fu12.log 2>&1; grep -E "^(Ran|OK|FAILED)" /tmp/fu12.log; python3 -m unittest discover -s tests -t tests > /tmp/fu3.log 2>&1; grep -E "^(Ran|OK|FAILED)" /tmp/fu3.log`.
- Work in worktree `~/work/worktrees/anjir/fu`, branch `fu` from `master` at or after `b8638e2` (the README merge: Task 5 edits its "Install once" section and `docs/reference.md`; the rev 4 dry run started before that merge and found neither).
- SemVer: FU merges before FV exists. FV has no spec yet (Fabian 2): Task 5 adds one row for FV to spec §6 (scope: version number, CHANGELOG, first tags). FV then tags FU's merge retroactively and writes its CHANGELOG entry; FU sets `version = "0.0.0"` in `pyproject.toml` (nothing reads it) and FV owns the real number.
- Commit messages end with the attribution lines given by the session running the task.

## Review Focus

1. **Venv python is a dangling symlink** (uv-managed Python removed or moved): `[ -x ]` follows the link, so the wrapper must take the broken path, not `exec` a missing file. Test in Task 2.
2. **`anjir.py` missing from the recorded repo path** (checkout moved or renamed): same broken path, message names the repo. Test in Task 2.
3. **Old-format gate hooks already installed** (current `"$PY" "$A" gate` with `A` = the wrapper would run python on a shell script and fail open forever): `install_hooks` must rewrite a marked hook whose content differs. Test in Task 4.
4. **Codex sandbox (read-only `~/.anjir`)**: the wrapper cannot touch the marker and Python cannot write the event; neither may fail the command. Test in Tasks 2 and 3.
5. **Running without the wrapper** (`python3 anjir.py` in a worktree hands-on test): doctor must say `warn` (not in the venv), not `fail`, so hands-on runs stay clean. Test in Task 3.

---

### Task 1: uv project files

**Files:**
- Create: `pyproject.toml`, `.python-version`, `uv.lock` (generated)
- Modify: `.gitignore`

- [ ] **Step 1: write `pyproject.toml`**

```toml
[project]
name = "anjir"
version = "0.0.0"  # FV owns the real version
description = "Local coordination for conversations between Claude Code and Codex sessions"
requires-python = ">=3.12"
dependencies = []

[tool.uv]
package = false  # the venv supplies Python only; the wrapper runs anjir.py from the checkout (spec §4, AD9)
```

- [ ] **Step 2:** `.python-version` contains `3.12`. Append `.venv/` to `.gitignore`.
- [ ] **Step 3:** `uv lock` (no network needed: no dependencies). Expected: `uv.lock` created, `uv lock --check` exits 0.
- [ ] **Step 4:** worktree smoke: `uv run --project . python anjir.py --help` prints `usage: anjir`. (This creates `.venv/` in the worktree, ignored.)
- [ ] **Step 5: gate** (449 on both).
- [ ] **Step 6: commit** `build(anjir): FU uv project, Python 3.12, no dependencies`.

### Task 2: the wrapper

**Files:**
- Create: `scripts/anjir-wrapper.sh` (template with `@REPO@`, `@VENV@`)
- Test: `tests/test_packaging.py` (new)

**Interfaces:**
- Produces: template placeholders `@REPO@` (absolute repo path) and `@VENV@` (absolute venv path); Task 5's `scripts/install.sh` renders it with `sed`.
- Produces: marker file name `venv_was_broken` in `dirname(${ANJIR_DB:-$HOME/.anjir/state.db})`, consumed by Task 3.

- [ ] **Step 1: write the failing tests**

```python
"""FU: the uv wrapper (spec AD9)."""
from support import *

WRAPPER = os.path.join(os.path.dirname(os.path.abspath(anjir.__file__)), "scripts", "anjir-wrapper.sh")
REPO = os.path.dirname(os.path.abspath(anjir.__file__))


class TestWrapper(Base):
    def render(self, repo=REPO, venv=None):
        venv = venv or os.path.join(self.tmp.name, "venv")
        with open(WRAPPER) as f:
            text = f.read().replace("@REPO@", shlex.quote(repo)).replace("@VENV@", shlex.quote(venv))
        path = os.path.join(self.tmp.name, "anjir")
        with open(path, "w") as f:
            f.write(text)
        os.chmod(path, 0o755)
        return path, venv

    def good_venv(self, venv):
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(sys.executable, os.path.join(venv, "bin", "python"))

    def run_w(self, path, *args):
        env = {**os.environ, "ANJIR_DB": self.db, "HOME": self.tmp.name}
        env.pop("ANJIR_VENV", None)
        return subprocess.run([path, *args], env=env, capture_output=True, text=True, timeout=30)

    def marker(self):
        return os.path.join(os.path.dirname(self.db), "venv_was_broken")

    def test_runs_anjir_with_the_venv_python(self):
        path, venv = self.render()
        self.good_venv(venv)
        r = self.run_w(path, "--help")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("usage: anjir", r.stdout)
        self.assertFalse(os.path.exists(self.marker()))

    def test_broken_venv_hook_commands_pass(self):
        path, _ = self.render()  # no venv at all
        r = self.run_w(path, "gate")
        self.assertEqual((r.returncode, r.stderr.strip()), (0, "anjir gate: venv broken (run uv sync); NOT gating"))
        for cmd in ("session-start", "codex-stop"):
            r = self.run_w(path, cmd, "claude")
            self.assertEqual(r.returncode, 0)
            self.assertIn("uv sync", r.stderr)
        self.assertTrue(os.path.exists(self.marker()))

    def test_broken_venv_other_commands_exit_2(self):
        path, venv = self.render()
        r = self.run_w(path, "status")
        self.assertEqual(r.returncode, 2)
        self.assertEqual(len(r.stderr.strip().splitlines()), 1)
        self.assertIn("uv sync", r.stderr)
        self.assertIn(venv, r.stderr)

    def test_dangling_python_symlink_is_broken(self):  # review focus 1
        path, venv = self.render()
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(os.path.join(self.tmp.name, "gone-python"), os.path.join(venv, "bin", "python"))
        self.assertEqual(self.run_w(path, "status").returncode, 2)

    def test_missing_repo_is_broken(self):  # review focus 2
        path, venv = self.render(repo=os.path.join(self.tmp.name, "moved"))
        self.good_venv(venv)
        r = self.run_w(path, "status")
        self.assertEqual(r.returncode, 2)
        self.assertIn("moved", r.stderr)

    def test_marker_parent_is_created(self):  # Luna Maya rev 2: fresh machine, no ~/.anjir yet
        path, _ = self.render()
        db = os.path.join(self.tmp.name, "fresh", "sub", "state.db")
        env = {**os.environ, "ANJIR_DB": db, "HOME": self.tmp.name}
        env.pop("ANJIR_VENV", None)
        r = subprocess.run([path, "gate"], env=env, capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0)
        self.assertTrue(os.path.exists(os.path.join(os.path.dirname(db), "venv_was_broken")))

    def test_unwritable_marker_dir_still_passes(self):  # review focus 4
        path, _ = self.render()
        ro = os.path.join(self.tmp.name, "ro")
        os.makedirs(ro)
        os.chmod(ro, 0o555)  # empty, so Base's tmp cleanup removes it without a chmod back (dry run rev 4)
        env = {**os.environ, "ANJIR_DB": os.path.join(ro, "state.db"), "HOME": self.tmp.name}
        r = subprocess.run([path, "gate"], env=env, capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0)
```

- [ ] **Step 2:** run `python3.12 -m unittest discover -s tests -t tests -p test_packaging.py`. Expected: errors, `scripts/anjir-wrapper.sh` not found.
- [ ] **Step 3: write `scripts/anjir-wrapper.sh`**

```sh
#!/bin/sh
# anjir wrapper (FU, spec AD9): run anjir.py from the checkout with the uv-managed venv's Python.
# Rendered by scripts/install.sh into ~/.anjir/bin/anjir; do not edit the rendered copy.
REPO=@REPO@
VENV=${ANJIR_VENV:-@VENV@}
PY="$VENV/bin/python"
if [ -x "$PY" ] && [ -f "$REPO/anjir.py" ]; then
  exec "$PY" "$REPO/anjir.py" "$@"
fi
# Broken: never block a session (hook rule), never stay silent (marker -> event venv_was_broken).
D=$(dirname "${ANJIR_DB:-$HOME/.anjir/state.db}")
{ mkdir -p "$D" && touch "$D/venv_was_broken"; } 2>/dev/null  # a fresh machine has no ~/.anjir yet; read-only: skip
FIX="UV_PROJECT_ENVIRONMENT=$VENV uv sync --project $REPO"
case "$1" in
  gate) echo "anjir gate: venv broken (run uv sync); NOT gating" >&2; exit 0 ;;
  session-start|codex-stop) echo "anjir: venv broken at $VENV, skipping $1 (run: $FIX)" >&2; exit 0 ;;
  *) echo "anjir: venv broken at $VENV or $REPO/anjir.py missing (run: $FIX)" >&2; exit 2 ;;
esac
```

`chmod 755 scripts/anjir-wrapper.sh`.

- [ ] **Step 4:** rerun the Step 2 command. Expected: 7 tests OK.
- [ ] **Step 5: gate** (456 on both).
- [ ] **Step 6: commit** `feat(anjir): FU wrapper runs anjir.py with the venv Python; broken venv fails open for hooks`.

### Task 3: marker event, doctor venv check, standup line

**Files:**
- Modify: `anjir.py` (`main`, `doctor`, `standup_text`)
- Test: `tests/test_packaging.py`; `tests/test_cli.py` (`TestDoctor.setUp`)

**Interfaces:**
- Consumes: marker `venv_was_broken` next to `db_path()` (Task 2).
- Produces: `venv_marker() -> str`, `note_venv_was_broken() -> None`, `venv_dir() -> str` in `anjir.py`; event kind `"venv_was_broken"` with detail `{"marker_mtime": float}`.

- [ ] **Step 1: write the failing tests** (append to `tests/test_packaging.py`)

```python
class TestVenvHealth(Base):
    def setUp(self):
        super().setUp()
        self._env = mock.patch.dict(os.environ, {"ANJIR_DB": self.db,
                                                 "ANJIR_VENV": os.path.join(self.tmp.name, "venv")})
        self._env.start()
        self.addCleanup(self._env.stop)

    def test_marker_becomes_event_once(self):
        open(anjir.venv_marker(), "w").close()
        anjir.note_venv_was_broken()
        rows = self.conn.execute("SELECT kind FROM events WHERE kind='venv_was_broken'").fetchall()
        self.assertEqual(len(rows), 1)
        self.assertFalse(os.path.exists(anjir.venv_marker()))
        anjir.note_venv_was_broken()  # no marker: no second event
        self.assertEqual(self.conn.execute("SELECT COUNT(*) FROM events WHERE kind='venv_was_broken'").fetchone()[0], 1)

    def test_marker_kept_when_db_unwritable(self):  # review focus 4
        open(anjir.venv_marker(), "w").close()
        with mock.patch.object(anjir, "connect", side_effect=sqlite3.OperationalError("readonly")):
            anjir.note_venv_was_broken()  # must not raise
        self.assertTrue(os.path.exists(anjir.venv_marker()))

    def doctor_venv_line(self):
        lines, _ = anjir.doctor(self.conn, self.tmp.name, adapters={}, which=lambda _: None)
        return next(l for l in lines if l.split()[1].rstrip(":") == "venv")  # "venv: reason" (dry run rev 4)

    def test_doctor_fail_when_venv_missing(self):
        self.assertTrue(self.doctor_venv_line().startswith("fail  venv"))

    def test_doctor_warn_when_not_running_from_venv(self):  # review focus 5
        venv = os.environ["ANJIR_VENV"]
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(sys.executable, os.path.join(venv, "bin", "python"))
        self.assertTrue(self.doctor_venv_line().startswith("warn  venv"))

    def test_doctor_ok_when_running_from_venv(self):
        with mock.patch.object(anjir.sys, "prefix", os.environ["ANJIR_VENV"]):
            os.makedirs(os.path.join(os.environ["ANJIR_VENV"], "bin"))
            os.symlink(sys.executable, os.path.join(os.environ["ANJIR_VENV"], "bin", "python"))
            self.assertTrue(self.doctor_venv_line().startswith("ok    venv"))

    def test_standup_shows_the_gap(self):
        anjir.event(self.conn, "venv_was_broken", marker_mtime=time.time())
        text = anjir.standup_text(self.conn, since="1h", all_projects=True, adapters={})
        self.assertIn("venv was broken", text)
        self.assertIn("gate did not run", text)
```

- [ ] **Step 2:** run the packaging tests. Expected: `AttributeError: module 'anjir' has no attribute 'venv_marker'`.
- [ ] **Step 3: implement** in `anjir.py`, next to `install_hooks`:

```python
def venv_dir():
    """FU (spec AD9): the uv-managed venv the wrapper runs anjir with."""
    return os.environ.get("ANJIR_VENV", os.path.expanduser("~/.anjir/venv"))


def venv_marker():
    """FU: the wrapper touches this file when the venv is broken (scripts/anjir-wrapper.sh)."""
    return os.path.join(os.path.dirname(db_path()), "venv_was_broken")


def note_venv_was_broken():
    """FU: turn the wrapper's marker into one event, so standup shows the gap. Never fails a command."""
    marker = venv_marker()
    if not os.path.exists(marker):
        return
    try:
        mtime = os.path.getmtime(marker)
        conn = connect()
        with tx(conn):
            event(conn, "venv_was_broken", marker_mtime=mtime)
        os.remove(marker)
    except (OSError, sqlite3.Error):
        pass  # read-only sandbox: keep the marker for the next writable run
```

In `main`, first line after argument parsing: `note_venv_was_broken()`.

In `doctor`, after the codex SessionStart check:

```python
    vpy = os.path.join(venv_dir(), "bin", "python")
    if not os.access(vpy, os.X_OK):
        add("fail", "venv", f"{vpy} missing or not executable; run `uv sync` (see scripts/install.sh)")
    elif os.path.realpath(sys.prefix) != os.path.realpath(venv_dir()):
        add("warn", "venv", f"this run uses {sys.executable}, not the venv (fine for hands-on tests)")
    else:
        add("ok", "venv", f"{venv_dir()} (Python {sys.version.split()[0]})")
```

In `standup_text`, inside the NEEDS ATTENTION block before `lines += items if items else ["  (none)"]`:

```python
    last = conn.execute("SELECT MAX(at) FROM events WHERE kind='venv_was_broken' AND at>=? AND at<=?",
                        (start, now)).fetchone()[0]
    if last:  # FU: the gate failed open while the venv was broken
        items.append(f"  venv was broken: gate did not run for agent sessions, noticed {_fmt_full(last)}")  # Fabian 7
```

(`items` is built as a new list by the `+` expression, so appending is safe.)

- [ ] **Step 4: existing doctor tests.** Without `ANJIR_VENV`, the new check reads the real `~/.anjir/venv`; on a machine without it, 6 `TestDoctor` tests get `fail  venv` and rc 1 (dry run rev 4). At the end of `TestDoctor.setUp` in `tests/test_cli.py` add:

```python
        venv = os.path.join(self.tmp.name, "fu-venv")  # FU: never read the real ~/.anjir/venv; warn, not fail
        os.makedirs(os.path.join(venv, "bin"))
        os.symlink(sys.executable, os.path.join(venv, "bin", "python"))
        p = mock.patch.dict(os.environ, {"ANJIR_VENV": venv})
        p.start()
        self.addCleanup(p.stop)
```

Rerun the packaging tests and `test_cli`. Expected: all OK.
- [ ] **Step 5: gate** (462 on both).
- [ ] **Step 6: commit** `feat(anjir): FU venv_was_broken event, doctor venv check, standup line`.

### Task 4: gate hooks call the wrapper directly; upgrade old hooks

**Files:**
- Modify: `anjir.py` (`install_hooks`)
- Test: `tests/test_packaging.py`; existing `tests/test_verdicts.py::test_install_hooks`, `tests/test_foundation.py::test_install_hooks_names_the_entry_script` must still pass unchanged.

**Interfaces:**
- Produces: `install_hooks` returns `"<name>: updated"` for a marked hook whose content changed; `"<name>: already installed"` only when identical.

- [ ] **Step 1: write the failing tests** (append)

```python
class TestHooksWithWrapper(Base):
    def repo(self):
        repo = os.path.join(self.tmp.name, "r")
        subprocess.run(["git", "init", "-q", repo], check=True)
        return repo

    def wrapper(self, body):
        path = os.path.join(self.tmp.name, "anjir")
        with open(path, "w") as f:
            f.write("#!/bin/sh\n" + body)
        os.chmod(path, 0o755)
        return path

    def test_non_py_entry_is_executed_directly(self):
        repo = self.repo()
        anjir.install_hooks(repo, anjir_bin=self.wrapper("exit 10\n"))
        with open(os.path.join(repo, ".git", "hooks", "pre-commit")) as f:
            text = f.read()
        self.assertIn('"$A" gate', text)
        self.assertNotIn('"$PY" "$A"', text)
        env = {**os.environ, "CLAUDE_CODE_SESSION_ID": "sid", "PATH": "/usr/bin:/bin"}
        r = subprocess.run([os.path.join(repo, ".git", "hooks", "pre-commit")], env=env,
                           capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 1)  # exit 10 from anjir gate is a refusal

    def test_old_marked_hook_is_updated(self):  # review focus 3
        repo = self.repo()
        anjir.install_hooks(repo, anjir_bin=os.path.abspath(anjir.__file__), python=sys.executable)
        out = anjir.install_hooks(repo, anjir_bin=self.wrapper("exit 0\n"))
        self.assertEqual(out[0], "pre-commit: updated")
        self.assertFalse(os.path.exists(os.path.join(repo, ".git", "hooks", "pre-commit.local")))
        self.assertEqual(anjir.install_hooks(repo, anjir_bin=self.wrapper("exit 0\n"))[0],
                         "pre-commit: already installed")
```

- [ ] **Step 2:** run them. Expected: FAIL (`'"$A" gate'` not in text; `already installed` instead of `updated`).
- [ ] **Step 3: implement.** In `install_hooks`, build the hook text once per call before the loop, choosing the run line by the resolved target:

```python
    direct = not os.path.realpath(anjir_bin).endswith(".py")  # FU: the wrapper picks its own Python
    run = ('"$A" gate; rc=$?\n' if direct else '"$PY" "$A" gate; rc=$?\n')
    check = ('if [ ! -x "$A" ]; then\n'
             '  printf \'anjir gate: %s not found; not gating\\n\' "$A" >&2; exit 0\nfi\n' if direct else
             '[ -x "$PY" ] || PY=$(command -v python3)\n'
             'if [ ! -e "$A" ] || [ -z "$PY" ]; then\n'
             '  printf \'anjir gate: %s or python3 not found; not gating\\n\' "$A" >&2; exit 0\nfi\n')
    text = (f"#!/bin/sh\n{HOOK_MARK}: refuse commits and pushes while this session has an open blocking "
            "verdict\n"
            'if [ -x "$0.local" ]; then "$0.local" "$@" || exit $?; fi\n'
            '[ -z "$CLAUDE_CODE_SESSION_ID$CODEX_THREAD_ID" ] && exit 0\n'
            + (f"A={shlex.quote(anjir_bin)}\n" if direct
               else f"A={shlex.quote(anjir_bin)}; PY={shlex.quote(python)}\n")
            + check + run +
            '[ "$rc" -eq 10 ] && exit 1\n'
            '[ "$rc" -ne 0 ] && printf \'anjir gate: failed (exit %s); not gating\\n\' "$rc" >&2\n'
            'exit 0\n')
```

Keep the existing comments (review #1, Fable B-2/B-3) on the matching lines. In the loop, replace the "already installed" branch:

```python
            with open(path, encoding="utf-8", errors="replace") as f:
                old = f.read()
            if HOOK_MARK in old:
                if old == text:
                    done.append(f"{name}: already installed")
                    continue
                with open(path, "w", encoding="utf-8") as f:  # FU: an older anjir hook; .local stays as it is
                    f.write(text)
                done.append(f"{name}: updated")
                continue
```

and write `text` for a fresh install.

- [ ] **Step 4:** rerun the packaging tests plus `test_verdicts` and `test_foundation`. Expected: OK. Note: `test_install_hooks` calls `install_hooks(repo)` twice with the same default entry, so its "already installed" assertion still holds.
- [ ] **Step 5: gate** (464 on both).
- [ ] **Step 6: commit** `feat(anjir): FU gate hooks exec the wrapper; reinstall updates older anjir hooks`.

### Task 5: install script and docs

**Files:**
- Create: `scripts/install.sh`
- Modify: `README.md` ("Install once" section), `docs/reference.md` (new "Packaging" section)
- Test: `tests/test_packaging.py`

- [ ] **Step 1: failing test** (append): `install.sh --render-only` renders the wrapper into a temp dir without running uv.

```python
class TestInstallScript(Base):
    def test_render_only(self):
        script = os.path.join(REPO, "scripts", "install.sh")
        home = os.path.join(self.tmp.name, "home")
        env = {**os.environ, "HOME": home}
        env.pop("ANJIR_VENV", None)
        r = subprocess.run(["sh", script, "--render-only"], env=env, capture_output=True, text=True, timeout=30)
        self.assertEqual(r.returncode, 0, r.stderr)
        with open(os.path.join(home, ".anjir", "bin", "anjir")) as f:
            text = f.read()
        self.assertIn(f"REPO='{REPO}'", text)
        self.assertNotIn("@REPO@", text)
        self.assertNotIn("@VENV@", text)
        self.assertTrue(os.access(os.path.join(home, ".anjir", "bin", "anjir"), os.X_OK))

    def test_refuses_path_sed_cannot_carry(self):  # Luna Maya rev 1, blocking 1
        script = os.path.join(REPO, "scripts", "install.sh")
        home = os.path.join(self.tmp.name, "home")
        for bad in ("a|b", "a&b", "a\\b", "a'b"):
            env = {**os.environ, "HOME": home, "ANJIR_VENV": os.path.join(self.tmp.name, bad, "venv")}
            r = subprocess.run(["sh", script, "--render-only"], env=env, capture_output=True, text=True, timeout=30)
            self.assertEqual(r.returncode, 2, bad)
            self.assertIn("unsupported character", r.stderr)
            self.assertFalse(os.path.exists(os.path.join(home, ".anjir")), bad)  # nothing written
```

- [ ] **Step 2:** run it. Expected: FAIL, script missing.
- [ ] **Step 3: write `scripts/install.sh`**

```sh
#!/bin/sh
# FU (spec AD9): install anjir with a uv-managed Python 3.12 venv. Run from anywhere; idempotent.
#   sh scripts/install.sh               python + venv + wrapper + ~/.local/bin/anjir symlink
#   sh scripts/install.sh --render-only wrapper only (tests)
set -eu
REPO=$(cd "$(dirname "$0")/.." && pwd)
VENV=${ANJIR_VENV:-$HOME/.anjir/venv}
NL='
'
case "$REPO$VENV" in  # sed replacement specials and the single quotes the wrapper wraps paths in
  *"|"*|*"&"*|*"\\"*|*"'"*|*"$NL"*)
    echo "anjir install: unsupported character (| & \\ ' or newline) in $REPO or $VENV; move it first" >&2; exit 2 ;;
esac
mkdir -p "$HOME/.anjir/bin"
sed -e "s|@REPO@|'$REPO'|" -e "s|@VENV@|'$VENV'|" "$REPO/scripts/anjir-wrapper.sh" > "$HOME/.anjir/bin/anjir.new"
chmod 755 "$HOME/.anjir/bin/anjir.new"
mv "$HOME/.anjir/bin/anjir.new" "$HOME/.anjir/bin/anjir"
[ "${1:-}" = "--render-only" ] && exit 0
uv python install 3.12
UV_PROJECT_ENVIRONMENT="$VENV" uv sync --project "$REPO" --managed-python --python 3.12
mkdir -p "$HOME/.local/bin"
ln -sfn "$HOME/.anjir/bin/anjir" "$HOME/.local/bin/anjir"
"$HOME/.local/bin/anjir" doctor || true
echo "anjir: installed. Reinstall gate hooks in each gated repo: (cd <repo> && anjir gate --install-hooks)"
```

(Rev 2: paths with `|`, `&`, `\`, `'` or a newline are refused before anything is written, so `sed` and the single quotes carry every accepted path verbatim.)

- [ ] **Step 4:** rerun. Expected: 2 tests OK.
- [ ] **Step 5: docs.** README "Install once": replace the `ln -sf ... anjir.py` block with `sh scripts/install.sh` (needs `uv`: `brew install uv`), one sentence on what it creates (`~/.anjir/venv`, `~/.anjir/bin/anjir`, `~/.local/bin/anjir`), and that a broken venv never blocks a session (`anjir doctor` shows `fail  venv`). `docs/reference.md` "Packaging": the wrapper rule table (gate/session-start/codex-stop exit 0, others exit 2), marker and `venv_was_broken`, hands-on testing a worktree with `uv run --project <worktree> python anjir.py ...`, rollback `ln -sfn <repo>/anjir.py ~/.local/bin/anjir`; after moving the checkout, run `sh scripts/install.sh` again (the wrapper records the repo path; Fabian 5); custom hook code goes in `<hook>.local`, because `anjir gate --install-hooks` rewrites a marked hook (Fabian 6). Spec: add to AD9 a rev 13 note: `package = false`, the venv supplies Python only and the wrapper runs `anjir.py` from the checkout, so §4's `sys.path[0]` reasoning holds (Fabian 1); add the FV row to §6 (Fabian 2).
- [ ] **Step 6: gate** (466 on both).
- [ ] **Step 7: commit** `feat(anjir): FU install script; README, reference and spec describe the uv install`.

### Task 6: review, merge, live migration (user go required for each)

- [ ] **Step 1:** Opus whole-branch review (post-execution batch review), fixes committed on `fu`.
- [ ] **Step 2 (user go: merge):** merge `fu` into `master` with `--no-ff`.
- [ ] **Step 3 (user go: install + symlink change):** Steps 3 and 4 run back to back with no pause: between them an agent session's commit prints `anjir gate: failed (exit 1); not gating` (Fabian 3). From `~/VSCode/anjir`, record the current state first: `readlink ~/.local/bin/anjir` and `find ~ -maxdepth 6 -path '*/.git/hooks/pre-commit' 2>/dev/null | xargs grep -l 'anjir-gate (B2b)'` (rev 5: `grep -l` alone only checks CWD; this actually finds every gated repo under `~`). Then `sh scripts/install.sh`. Expected: `uv python install 3.12` done, `~/.anjir/venv/bin/python --version` = 3.12.x from `~/.local/share/uv/python/`, `readlink ~/.local/bin/anjir` = `~/.anjir/bin/anjir`, doctor shows `ok    venv`.
- [ ] **Step 4 (same go):** reinstall gate hooks in every repo the Step 3 find/grep listed (on 2026-09-25: `~/VSCode/anjir`, `~/VSCode/agent-orchestrator`; use the grep result, not this list): `(cd <repo> && anjir gate --install-hooks)`. Expected: `updated` for each hook; `grep -c '"$A" gate' .git/hooks/pre-commit` = 1.
- [ ] **Step 5: smoke** from `~/VSCode/anjir`: `anjir whoami`, `anjir status`, `anjir doctor`; the hooks reach the wrapper through the symlink (Fabian 4): a fresh Claude session shows `anjir session-start claude` ran; a Codex session's SessionStart and one Codex turn drain its outbox (`anjir log` shows `sent`). `anjir doctor` in each repo the Step 3 find/grep listed shows no `gate hooks` warn (rev 5: confirms Step 4's reinstall actually moved every hook to the wrapper form). Suite under the venv: `~/.anjir/venv/bin/python -m unittest discover -s tests -t tests` = 466 OK.
- [ ] **Step 6: broken-venv drill:** `mv ~/.anjir/venv ~/.anjir/venv.off`; in a Claude session `git commit --allow-empty -m drill` on a scratch branch prints `anjir gate: venv broken (run uv sync); NOT gating` and succeeds; `anjir status` exits 2 with the fix line; `mv ~/.anjir/venv.off ~/.anjir/venv`; next `anjir status` records `venv_was_broken`; `anjir standup --since 1h` shows the line. Delete the scratch branch (it is this task's own artefact).
- [ ] **Rollback:** `ln -sfn /Users/user/VSCode/anjir/anjir.py ~/.local/bin/anjir` and `(cd <repo> && anjir gate --install-hooks)` in both repos (rewrites the hooks to the python form) -- reinstall the hooks immediately after the symlink change, in the same breath; between the two, a direct-form hook (still naming the old wrapper path) run under a minimal `PATH` falls back to `/usr/bin/python3`, which on an unpatched machine is 3.9 and fails the `sys.version_info < (3, 12)` guard, so `anjir gate` fails open (exit 2, `not gating`) for that window. The venv can stay.

### Task 7: report

- [ ] Report commits, test counts (3.12, 3.14, venv), doctor output, drill output, and what is left for the user: the MacBook (`brew install uv`, clone, `sh scripts/install.sh`, reinstall hooks). Note for FV: FU's merge commit gets the first tag after C4/C5.
