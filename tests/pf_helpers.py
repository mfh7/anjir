"""PF helpers (plan Task 2): isolated Git fixtures and direct Git calls. No test methods live here.

Every call runs with an explicitly isolated Git environment (global/system config disabled, author and
committer supplied, `GIT_*` redirection removed), stdin `/dev/null` and a 10 second timeout, so a fixture
never reads or writes a live repository, user config or caller input. Fixtures are created only under the
caller's temporary parent, which the launcher keeps outside every git worktree.
"""
import os, shutil, subprocess, sys, tempfile, time

TIMEOUT = 10
_FIXTURE_ENV = {
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_SYSTEM": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
    "GIT_AUTHOR_NAME": "pf-fixture",
    "GIT_AUTHOR_EMAIL": "pf-fixture@example.invalid",
    "GIT_COMMITTER_NAME": "pf-fixture",
    "GIT_COMMITTER_EMAIL": "pf-fixture@example.invalid",
}


def isolated_env():
    """The caller's environment with every `GIT_*` variable removed and the fixture settings applied."""
    env = {name: value for name, value in os.environ.items() if not name.upper().startswith("GIT_")}
    env.update(_FIXTURE_ENV)
    return env


def git(repo, *args):
    """Run one Git command in `repo`; return stdout. Raises on a non-zero exit (a fixture error, not a kill)."""
    proc = subprocess.run(["git", "-C", repo, *args], stdin=subprocess.DEVNULL, capture_output=True,
                          text=True, timeout=TIMEOUT, env=isolated_env(), check=True)
    return proc.stdout


def git_fixture(parent):
    """Create a fresh Git repository with one empty root commit under `parent`; return its path."""
    os.makedirs(parent, exist_ok=True)
    repo = tempfile.mkdtemp(prefix="repo-", dir=parent)
    git(repo, "init", "-q")
    git(repo, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "fixture root")
    return repo


def git_commit(repo, message):
    """Add one empty commit in `repo` (advancing only that worktree's branch) and return its HEAD sha."""
    git(repo, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", message)
    return git(repo, "rev-parse", "HEAD").strip()


# -----------------------------------------------------------------------------------------------------------
# PF Task 6 (spec R2/R7, AC1/AC8/AC12/AC20): the fixture machinery the wired recorder needs. Every helper
# writes only under the caller's temporary parent (outside every git worktree) and never runs a real harness
# or the real capacity reader.
# -----------------------------------------------------------------------------------------------------------
PRODUCT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# A direct-name fixture harness: a Python shebang script that reads the stdin the recorder owns, records
# argv/stdin/environment, and then runs code supplied through a fixture-owned file (`PF_FAKE_CODE`), never an
# extra argv prompt. It optionally handles signals because the supplied code can.
_FAKE_HARNESS_BODY = '''
"""PF fixture harness: capture the owned stdin/argv/env, then run the fixture-owned code file."""
import json, os, sys

capture = os.environ.get("PF_FAKE_CAPTURE")
data = sys.stdin.buffer.read()
if capture:
    os.makedirs(capture, exist_ok=True)
    record = {"argv": sys.argv[1:], "stdin_hex": data.hex(),
              "stdin": data.decode("utf-8", "backslashreplace"), "env": dict(os.environ)}
    with open(os.path.join(capture, "record.json"), "w", encoding="utf-8") as handle:
        json.dump(record, handle, sort_keys=True)
code = os.environ.get("PF_FAKE_CODE")
if code:
    with open(code, "rb") as handle:
        source = handle.read()
    exec(compile(source, code, "exec"), {"__name__": "__main__", "__file__": code, "argv": sys.argv})
'''

# The product-copy reader: emits well-framed contracted rows for the one lane PF selected, nothing else. It
# records its own invocation when the caller supplies `PF_CAPACITY_MARKER`, so a subprocess test can prove that a
# launch did (or did not) run the reader instead of inferring it from a missing file.
_CAPACITY_FIXTURE = '''#!/bin/sh
# PF fixture capacity reader (plan Task 6): fixture text only, no network and no harness.
if [ -n "${PF_CAPACITY_MARKER:-}" ]; then : > "$PF_CAPACITY_MARKER" || exit 2; fi
lane=${CAPACITY_SECTIONS:-codex}
now=$(date -u '+%Y-%m-%dT%H:%M:%SZ')
account=-
if [ "$lane" = claude ]; then
  if [ -n "${CLAUDE_CONFIG_DIR:-}" ]; then account=b; else account=a; fi
fi
emit() {
  printf 'lane=%s account=%s window=%s resets=- read_at=%s source=api state=ok %s\\n' \\
    "$lane" "$account" "$1" "$now" "$2"
}
case "$lane" in
  claude|codex) emit 5h 'used_pct=0'; emit 1wk 'used_pct=0' ;;
  kenari) emit 1wk 'remaining_rp=10000'; emit 1mo 'remaining_rp=10000' ;;
  zai) emit 5h 'used=0 limit=100'; emit 1wk 'used=0 limit=100' ;;
  *) exit 2 ;;
esac
'''

WINDOWS = {"claude": ("5h", "1wk"), "codex": ("5h", "1wk"), "kenari": ("1wk", "1mo"), "zai": ("5h", "1wk")}
NUMERIC = {"claude": {"used_pct": "0"}, "codex": {"used_pct": "0"}, "kenari": {"remaining_rp": "10000"},
           "zai": {"used": "0", "limit": "100"}}


def fake_harness(directory, name="claude"):
    """Write one direct-name fixture harness (a Python shebang script) and return its path."""
    os.makedirs(directory, exist_ok=True)
    path = os.path.join(directory, name)
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(f"#!{sys.executable}\n" + _FAKE_HARNESS_BODY)
    os.chmod(path, 0o755)
    return path


def write_code(parent, source, name="code.py"):
    """Write one fixture-owned code file for the fake harness and return its path."""
    os.makedirs(parent, exist_ok=True)
    path = os.path.join(parent, name)
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(source)
    return path


def product_copy(parent):
    """A product copy whose `scripts/capacity.sh` is the fixture reader; return its root.

    The copy is needed because the capacity adapter locates the reader relative to the installed product
    (`preflight.CAPACITY_SCRIPT`), never the seat cwd, so a subprocess CLI run cannot be patched in-process.
    """
    root = tempfile.mkdtemp(prefix="product-", dir=parent)
    shutil.copy2(os.path.join(PRODUCT, "anjir.py"), root)
    shutil.copy2(os.path.join(PRODUCT, "pyproject.toml"), root)
    shutil.copytree(os.path.join(PRODUCT, "anjirlib"), os.path.join(root, "anjirlib"),
                    ignore=shutil.ignore_patterns("__pycache__"))
    os.makedirs(os.path.join(root, "scripts"))
    script = os.path.join(root, "scripts", "capacity.sh")
    with open(script, "w", encoding="utf-8") as handle:
        handle.write(_CAPACITY_FIXTURE)
    os.chmod(script, 0o755)
    return root


def stored_brief(repo, slice_name, data=b"the brief\n", name="brief.md"):
    """Write a byte-equal stored brief under `<repo>/.devrun/<slice>/briefs/` and return its path."""
    directory = os.path.join(repo, ".devrun", slice_name, "briefs")
    os.makedirs(directory, exist_ok=True)
    path = os.path.join(directory, name)
    with open(path, "wb") as handle:
        handle.write(data)
    return path


def capacity_output(lane="codex", account="-", *, read_at=None, windows=None, state="ok", source="api",
                    resets="-", extra_rows=(), **numeric):
    """Well-framed contracted reader output for one lane/account; every override is a field value."""
    read_at = read_at or time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    windows = WINDOWS[lane] if windows is None else windows
    fields = dict(NUMERIC[lane])
    fields.update({name: str(value) for name, value in numeric.items()})
    numeric_text = " ".join(f"{name}={value}" for name, value in fields.items())
    rows = [f"lane={lane} account={account} window={window} resets={resets} read_at={read_at} "
            f"source={source} state={state} {numeric_text}" for window in windows]
    rows.extend(extra_rows)
    return "".join(row + "\n" for row in rows)
