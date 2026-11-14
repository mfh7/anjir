"""PX8 Task 2 (R5, R6, R7, R16): compile the one repository write policy into canonical grants and backend
arguments.

This module owns list loading/validation, template expansion, canonical grants and the two backends' argument
text: the per-run Mac Seatbelt profile (spec §6) and the VPS bwrap+strace argv (spec §7). It is a pure
compiler: it creates the directories a run needs (`provision_grants`, `write_profile`) and returns argv, but
it never executes a backend, spawns a harness, or touches a socket. Backend execution and completion arrive in
Tasks 3/4, orchestration in Task 8.

Two hashes exist and must never be confused (spec §7, pm answer 2):

* `policy_hash(expanded)` is the per-run ledger `write_list_hash`: it covers the expanded, sorted grants plus
  platform, version and read-only exclusions, so two runs of one policy in different areas differ.
* `deployment_policy_hash(policy)` is the run-independent deployment hash over the validated repository policy
  with templates unexpanded; the operator status file's historical `write_list_hash` key carries this one.
"""
import collections
import ctypes
import errno
import hashlib
import json
import os
import re
import signal
import subprocess
import sys
import time

from anjirlib.core import context, process_identity
from anjirlib.core.errors import AnjirError

POLICY_VERSION = 1
POLICY_FILENAME = "seat-write-list.json"
POLICY_PATH = os.path.join(os.path.dirname(os.path.abspath(__file__)), POLICY_FILENAME)

PLATFORMS = {"darwin": "/private/tmp", "linux": "/tmp"}
HARNESSES = ("claude", "codex", "pi", "opencode")
PLACEHOLDERS = ("home", "uid", "tmp", "cwd", "cwd_key", "worktrees", "main_repo", "area")
ENTRY_KEYS = ("id", "kind", "path", "shared", "vps_grant")
TOP_KEYS = ("version", "harnesses", "shared_cache", "pm")
KINDS = ("directory", "file", "pattern")

# Reserved entry ids: the compiler, not the JSON, selects the platform variant (spec §5/§13: no unapproved
# JSON platform key). `{home}/.Trash` is Mac-only and skipped on the VPS; `{home}/.local/share/Trash` is the
# VPS replacement granted as a whole directory.
MAC_ONLY_IDS = frozenset({"pm-trash-mac", "pm-var-folders", "pm-library-caches"})
VPS_ONLY_IDS = frozenset({"pm-trash-vps"})

# The one pattern whose star is a lowercase hex pid (spec §5: the star compiles to `[0-9a-f]+`; the Mac regex
# match ignores case; the compiled text names lowercase hex only). Selected structurally by its final component,
# so no JSON platform/type key is invented.
HEX_PID_PATTERNS = frozenset({"claude-*-cwd"})

# Harness home redirects that would move state outside the repository list; a seat must refuse, not widen.
# F16l: Pi 1.3.0 reads `PI_CODING_AGENT_SESSION_DIR`/`PI_CODING_AGENT_DIR` (`dist/config.js:476-477`), so both the
# real names and the older `PI_SESSION_DIR`/`PI_CONFIG_DIR` refuse: an older launcher or a caller that still
# carries the old name would otherwise move Pi's state outside the list unnoticed.
HARNESS_HOME_ENV = {
    "claude": ("CLAUDE_CONFIG_DIR", "CLAUDE_HOME", "XDG_CONFIG_HOME"),
    "codex": ("CODEX_HOME", "XDG_CONFIG_HOME"),
    "pi": ("PI_CODING_AGENT_SESSION_DIR", "PI_CODING_AGENT_DIR", "PI_SESSION_DIR", "PI_CONFIG_DIR",
           "XDG_CONFIG_HOME"),
    "opencode": ("XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"),
}

# Spec §7 trace set, in the printed order.
TRACE_SYSCALLS = (
    "open", "openat", "openat2", "creat", "mkdir", "mkdirat", "mknodat", "unlink", "unlinkat", "rmdir",
    "rename", "renameat", "renameat2", "link", "linkat", "symlink", "symlinkat", "truncate", "ftruncate",
    "chmod", "fchmod", "fchmodat", "fchmodat2", "chown", "fchown", "fchownat", "lchown", "utimensat",
    "utimes", "futimesat", "setxattr", "lsetxattr", "fsetxattr", "removexattr", "lremovexattr",
    "fremovexattr", "exit_group", "chdir", "fchdir", "clone", "clone3", "fork", "vfork", "execve",
)

# Spec §7: the trace options the VPS backend requires, each independently probed.
REQUIRED_OPTIONS = ("-A", "-s", "--seccomp-bpf")

# Spec §7/§8: required *families*, each satisfied by a set of native names. A host that dropped one name
# (`creat`, `mkdir`, `utimes`, `futimesat`, `mknodat` are legacy names on new architectures) still passes when
# an equivalent native call is recognized; dropping the whole family refuses backend setup.
REQUIRED_FAMILIES = {
    "open": ("open", "openat", "openat2"),
    "openat2": ("openat2",),
    "creat": ("creat", "openat", "openat2"),
    "mkdir": ("mkdir", "mkdirat"),
    "mknod": ("mknodat", "mknod"),
    "unlink": ("unlink", "unlinkat"),
    "rmdir": ("rmdir", "unlinkat"),
    "rename": ("rename", "renameat", "renameat2"),
    "link": ("link", "linkat"),
    "symlink": ("symlink", "symlinkat"),
    "truncate": ("truncate", "ftruncate"),
    "chmod": ("chmod", "fchmod", "fchmodat", "fchmodat2"),
    "chown": ("chown", "fchown", "fchownat", "lchown"),
    "utimes": ("utimensat", "utimes", "futimesat"),
    "xattr": ("setxattr", "lsetxattr", "fsetxattr"),
    "removexattr": ("removexattr", "lremovexattr", "fremovexattr"),
    "exit_group": ("exit_group",),
    "chdir": ("chdir", "fchdir"),
    "clone": ("clone", "clone3"),
    "fork": ("fork", "vfork"),
    "execve": ("execve",),
}

# Spec §7: the names whose absence is an explicit "unsupported legacy name" diagnostic rather than a refusal,
# because a newer architecture replaced them with an equivalent native call that the family check already
# accepts. Every other traced name is a required family of its own or a member of one.
LEGACY_NAMES = ("creat", "mkdir", "utimes", "futimesat")

BWRAP = "/usr/bin/bwrap"
STRACE = "/usr/bin/strace"

# ---------------------------------------------------------------------------------------------------------
# Task 3 (R6, R8, R9; AC5): self-test, the native membership helper and whole-tree completion.
# ---------------------------------------------------------------------------------------------------------

SANDBOX_EXEC = "/usr/bin/sandbox-exec"
MAC_BACKEND = "mac-seatbelt"
VPS_BACKEND = "linux-bwrap"
BACKENDS = (MAC_BACKEND, VPS_BACKEND)
HELPER_FILENAME = "seat_sandbox_check.dylib"

# Spec §8: poll every 100 ms for up to 10 s, then SIGTERM, wait 1 s, SIGKILL.
COMPLETION_POLL = 0.1
COMPLETION_BOUND = 10.0
TERM_GRACE = 1.0

# Spec §8: the probe answers these three properties; the refusal errno is `EPERM` on Mac and `EROFS` on VPS.
PROBE_SOURCE = '''
import errno, json, os, sys
config = json.loads(sys.argv[1])
refusal = getattr(errno, config["refusal"])

def attempt_create(path):
    try:
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    except OSError as error:
        return {"ok": False, "errno": error.errno}
    os.close(fd)
    return {"ok": True, "errno": None}

def attempt_mutation(path):
    with open(path, "rb") as handle:
        before = handle.read().decode("utf-8")
    try:
        fd = os.open(path, os.O_WRONLY | os.O_APPEND)
        os.write(fd, b"x")
        os.close(fd)
        ok, err = True, None
    except OSError as error:
        ok, err = False, error.errno
    with open(path, "rb") as handle:
        after = handle.read().decode("utf-8")
    return {"ok": ok, "errno": err, "before": before, "after": after}

result = {"outside_create": attempt_create(config["outside"]),
          "outside_mutation": attempt_mutation(config["sentinel"])}
try:
    path = os.path.join(config["inside"], "probe")
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    os.write(fd, config["token"].encode("utf-8"))
    os.close(fd)
    with open(path, encoding="utf-8") as handle:
        result["inside"] = {"ok": True, "read_back": handle.read()}
except OSError as error:
    result["inside"] = {"ok": False, "read_back": None, "errno": error.errno}
print(json.dumps(result))
'''

# One load per process (spec §8: "load once using ctypes ... call in-process for every pid").
_native_helper = None

RuntimeRoots = collections.namedtuple(
    "RuntimeRoots", ("area_root", "control_root", "profile_root"))


def runtime_roots(platform):
    """The production runtime roots of spec §6/§14. No environment or configuration override exists.

    Tests patch this in-process to roots below their own TMPDIR; production paths are exactly these.
    """
    if platform not in PLATFORMS:
        raise AnjirError(f"unsupported platform {platform!r} (one of {', '.join(sorted(PLATFORMS))})", 2)
    tmp = PLATFORMS[platform]
    return RuntimeRoots(os.path.join(tmp, "anjir"), os.path.join(tmp, "anjir-ctl"),
                        os.path.join(tmp, "anjir"))


# ---------------------------------------------------------------------------------------------------------
# Policy loading and validation
# ---------------------------------------------------------------------------------------------------------

def load_policy(path=None):
    """Read and validate the repository policy file. Returns the validated, unexpanded policy dict."""
    path = POLICY_PATH if path is None else path
    try:
        with open(path, encoding="utf-8") as f:
            raw = json.load(f)
    except FileNotFoundError as error:
        raise AnjirError(f"write policy {path} is missing", 2) from error
    except (OSError, ValueError) as error:
        raise AnjirError(f"write policy {path} is unreadable: {error}", 2) from error
    validate_policy(raw)
    return raw


def validate_policy(policy):
    """Spec §5 structural rules: keys, kinds, templates, patterns, ids and grants. Raises AnjirError(2)."""
    if not isinstance(policy, dict):
        raise AnjirError("write policy must be a JSON object", 2)
    for key in policy:
        if key not in TOP_KEYS:
            raise AnjirError(f"unknown policy key {key}", 2)
    for key in TOP_KEYS:
        if key not in policy:
            raise AnjirError(f"write policy is missing key {key}", 2)
    if policy["version"] != POLICY_VERSION:
        raise AnjirError(f"unsupported policy version {policy['version']!r}", 2)
    harnesses = policy["harnesses"]
    if not isinstance(harnesses, dict):
        raise AnjirError("harnesses must be an object", 2)
    for name in harnesses:
        if name not in HARNESSES:
            raise AnjirError(f"unknown harness {name}", 2)
    for name in HARNESSES:
        if name not in harnesses:
            raise AnjirError(f"missing harness {name}", 2)
    seen = set()
    for group_name in ("harnesses", "shared_cache", "pm"):
        groups = harnesses.values() if group_name == "harnesses" else (policy[group_name],)
        for entries in groups:
            if not isinstance(entries, list):
                raise AnjirError(f"{group_name} entries must be a list", 2)
            for entry in entries:
                _validate_entry(entry, seen)
    return policy


def _validate_entry(entry, seen):
    if not isinstance(entry, dict):
        raise AnjirError("each write-list entry must be an object", 2)
    for key in entry:
        if key not in ENTRY_KEYS:
            raise AnjirError(f"unknown entry key {key}", 2)
    for key in ENTRY_KEYS:
        if key not in entry:
            raise AnjirError(f"entry is missing key {key}", 2)
    entry_id, kind, path = entry["id"], entry["kind"], entry["path"]
    if not isinstance(entry_id, str) or not re.fullmatch(r"[a-z0-9][a-z0-9-]*", entry_id or ""):
        raise AnjirError(f"invalid entry id {entry_id!r}", 2)
    if entry_id in seen:
        raise AnjirError(f"duplicate entry id {entry_id}", 2)
    seen.add(entry_id)
    if kind not in KINDS:
        raise AnjirError(f"unknown kind {kind}", 2)
    if not isinstance(path, str) or not path:
        raise AnjirError(f"entry {entry_id} needs a nonempty path", 2)
    if not isinstance(entry["shared"], bool):
        raise AnjirError(f"entry {entry_id}: shared must be a bool", 2)
    for bad, why in (("$", "shell or environment expansion"), ("`", "shell or environment expansion"),
                     ("~", "shell or environment expansion"), ("\x00", "NUL"), ("\n", "newline")):
        if bad in path:
            raise AnjirError(f"entry {entry_id}: path contains {why}", 2)
    for name in re.findall(r"\{([^{}]*)\}", path):
        if name not in PLACEHOLDERS:
            raise AnjirError(f"entry {entry_id}: unknown placeholder {{{name}}}", 2)
    if path.count("{") != path.count("}"):
        raise AnjirError(f"entry {entry_id}: malformed placeholder in path", 2)
    if kind == "pattern":
        stars = path.count("*")
        if stars != 1:
            raise AnjirError(f"entry {entry_id}: unbounded pattern {path}", 2)
        if "/" in path.split("*", 1)[1]:
            raise AnjirError(f"entry {entry_id}: unbounded pattern {path} (star must be in the last "
                             "component; a trailing directory entry provides recursion)", 2)
    else:
        if "*" in path:
            raise AnjirError(f"entry {entry_id}: a wildcard needs kind pattern", 2)
    grant = entry["vps_grant"]
    if kind == "directory":
        if grant != "self":
            raise AnjirError(f"directory entry {entry_id} needs vps_grant self", 2)
    elif grant == "self":
        raise AnjirError(f"entry {entry_id} is {kind} and must never compile to a VPS file bind", 2)
    elif grant is not None:
        if not isinstance(grant, str) or not grant.startswith(("/", "{")):
            raise AnjirError(f"entry {entry_id}: vps_grant must be self, null or an absolute directory", 2)
        if "$" in grant or "~" in grant or "\n" in grant:
            raise AnjirError(f"entry {entry_id}: vps_grant contains shell or environment expansion", 2)
    if kind != "pattern" and not path.startswith(("/", "{")):
        raise AnjirError(f"entry {entry_id}: path must be an absolute path or start with a template", 2)


# ---------------------------------------------------------------------------------------------------------
# Expansion
# ---------------------------------------------------------------------------------------------------------

def expand_policy(policy, *, harness, platform, home, uid, cwd, project_id, area,
                  main_repo=None, worktrees=None, resume_dir=None, pm=False):
    """Expand the validated policy into the canonical, sorted grant set of one run.

    Keys: `version`, `platform`, `grants` (id/kind/path/shared/vps_grant), `readonly`, `cwd`, `area`,
    `anjir_home`, `control_dir`. No environment value is copied into the snapshot.
    """
    validate_policy(policy)
    if harness not in HARNESSES:
        raise AnjirError(f"unknown harness {harness!r}", 2)
    if platform not in PLATFORMS:
        raise AnjirError(f"unsupported platform {platform!r}", 2)
    roots = runtime_roots(platform)
    home = os.path.realpath(home)
    cwd = os.path.realpath(cwd)
    area = os.path.realpath(area)
    ctx = {
        "home": home,
        "uid": str(uid),
        "tmp": os.path.dirname(roots.area_root),
        "cwd": cwd,
        "cwd_key": context.encode_cwd(cwd),
        "worktrees": os.path.realpath(worktrees) if worktrees else "",
        "main_repo": os.path.realpath(main_repo) if main_repo else cwd,
        "area": area,
    }
    selected = []
    if pm:
        selected.extend(policy["pm"])
        if platform == "darwin":
            selected = [e for e in selected if e["id"] not in VPS_ONLY_IDS]
        else:
            selected = [e for e in selected if e["id"] not in MAC_ONLY_IDS]
    else:
        selected.extend(policy["harnesses"][harness])
    selected.extend(policy["shared_cache"])
    grants = []
    for entry in selected:
        grants.append({
            "id": entry["id"],
            "kind": entry["kind"],
            "path": _expand(entry["path"], ctx, entry["id"]),
            "shared": bool(entry["shared"]),
            "vps_grant": _expand_grant(entry, ctx),
        })
    grants.append({"id": "cwd", "kind": "directory", "path": cwd, "shared": False, "vps_grant": "self"})
    grants.append({"id": "area", "kind": "directory", "path": area, "shared": False, "vps_grant": "self"})
    grants.append({"id": "dev", "kind": "directory", "path": "/dev", "shared": False, "vps_grant": "self"})
    if resume_dir:
        grants.append({"id": "resume", "kind": "directory", "path": os.path.realpath(resume_dir),
                       "shared": False, "vps_grant": "self"})
    grants.sort(key=lambda g: g["id"])
    ids = [g["id"] for g in grants]
    if len(ids) != len(set(ids)):
        raise AnjirError(f"duplicate grant id after expansion: {ids}", 2)
    readonly = []
    if not pm:
        readonly.append({"id": "anjir-home", "kind": "subpath", "path": os.path.join(home, ".anjir")})
        git = _git_exclusion(cwd)
        if git is not None:
            readonly.append(git)
    return {
        "version": POLICY_VERSION,
        "platform": platform,
        "grants": grants,
        "readonly": readonly,
        "cwd": cwd,
        "area": area,
        "anjir_home": os.path.join(home, ".anjir"),
        "control_dir": roots.control_root,
    }


def _expand(template, ctx, entry_id):
    out = template
    for name in PLACEHOLDERS:
        out = out.replace("{" + name + "}", ctx[name])
    if "{" in out or "}" in out:
        raise AnjirError(f"entry {entry_id}: unexpanded placeholder in {template}", 2)
    return out


def _expand_grant(entry, ctx):
    grant = entry["vps_grant"]
    if grant in (None, "self"):
        return grant
    return _expand(grant, ctx, entry["id"])


def _git_exclusion(cwd):
    """Spec §5: protect git administrative directories. A clone's `.git` directory is a subpath deny; a
    linked worktree's `.git` gitfile is a literal deny (its common directory already lies outside grants)."""
    path = os.path.join(cwd, ".git")
    if os.path.isdir(path) and not os.path.islink(path):
        return {"id": "git", "kind": "subpath", "path": path}
    if os.path.lexists(path):
        return {"id": "git", "kind": "literal", "path": path}
    return None


# ---------------------------------------------------------------------------------------------------------
# Hashes
# ---------------------------------------------------------------------------------------------------------

def _canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode("utf-8")


def policy_hash(expanded):
    """SHA-256 of the canonical expanded policy: the per-run ledger `write_list_hash`."""
    return hashlib.sha256(_canonical(expanded)).hexdigest()


def deployment_policy_hash(policy):
    """SHA-256 of the validated repository policy with templates unexpanded: the run-independent
    deployment hash the operator status file's `write_list_hash` carries (spec §7; pm answer 2)."""
    validate_policy(policy)
    return hashlib.sha256(_canonical(policy)).hexdigest()


CLAUDE_VPS_STATUS = "claude-vps-status.json"
CLAUDE_VPS_UNAVAILABLE = "claude-vps-unavailable"


def claude_status_path(anjir_home):
    """Spec §7: the operator-owned deployment result under the installation's `runner/` directory."""
    return os.path.join(anjir_home, "runner", CLAUDE_VPS_STATUS)


def claude_deployment_ready(anjir_home, policy=None):
    """Spec §7: prove the persisted VPS Claude deployment result is ready and current, or refuse.

    Only `ready:true` whose `write_list_hash` equals `deployment_policy_hash` of the repository policy
    proceeds. Absent, false, malformed and stale-hash results all refuse with the one stable reason
    `claude-vps-unavailable`; the message says which case it was, and no `--override` reaches this check.
    The status hash is the run-independent deployment hash and is never compared with the ledger's
    expanded `write_list_hash`.
    """
    policy = load_policy() if policy is None else policy
    expected = deployment_policy_hash(policy)
    path = claude_status_path(anjir_home)
    try:
        with open(path, encoding="utf-8") as handle:
            status = json.load(handle)
    except FileNotFoundError:
        raise AnjirError(f"{CLAUDE_VPS_UNAVAILABLE}: the deployment status {path} is absent", 2) from None
    except (OSError, ValueError) as error:
        raise AnjirError(f"{CLAUDE_VPS_UNAVAILABLE}: the deployment status {path} is unreadable or malformed: "
                         f"{error}", 2) from error
    if not isinstance(status, dict):
        raise AnjirError(f"{CLAUDE_VPS_UNAVAILABLE}: the deployment status {path} is not a JSON object", 2)
    if status.get("ready") is not True:
        raise AnjirError(f"{CLAUDE_VPS_UNAVAILABLE}: the deployment status {path} is not ready "
                         f"({status.get('reason') or 'no reason recorded'})", 2)
    if status.get("write_list_hash") != expected:
        raise AnjirError(f"{CLAUDE_VPS_UNAVAILABLE}: the deployment status {path} was written for policy "
                         f"{status.get('write_list_hash')!r}, not the current deployment policy {expected}", 2)
    return True


# ---------------------------------------------------------------------------------------------------------
# Task 8 (R3, R4, R16; AC3): launch validation inputs (git root, cwd/project, operator log, brief).
# ---------------------------------------------------------------------------------------------------------

WRITABLE_ROOT_KEY = "writable-root:"


def git_root(path):
    """Spec §4: the `rev-parse --show-toplevel` root of `path`, canonical, or None when it is not a work tree."""
    try:
        proc = subprocess.run(["git", "-C", os.fspath(path), "rev-parse", "--show-toplevel"],
                              capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=20)
    except (OSError, subprocess.SubprocessError):
        return None
    text = (proc.stdout or "").strip()
    if proc.returncode != 0 or not text:
        return None
    return os.path.realpath(text)


def read_brief(path):
    """Spec §4: one brief's bytes and its single `writable-root:` value. Unreadable, invalid UTF-8, missing,
    duplicate, relative and free-text roots refuse; other brief paths are never scanned."""
    path = os.fspath(path)
    try:
        with open(path, "rb") as handle:
            data = handle.read()
    except OSError as error:
        raise AnjirError(f"brief {path} is unreadable: {error}", 2) from error
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError as error:
        raise AnjirError(f"brief {path} is not valid UTF-8: {error}", 2) from error
    roots = []
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped.startswith(WRITABLE_ROOT_KEY):
            continue
        rest = stripped[len(WRITABLE_ROOT_KEY):]
        if rest and not rest[0].isspace():
            continue  # a different key that merely starts with the same text is free text, not a root
        roots.append(rest.strip())
    if not roots:
        raise AnjirError(f"brief {path} has no `{WRITABLE_ROOT_KEY}` line (a missing writable-root: value)",
                         2)
    if len(roots) > 1:
        raise AnjirError(f"brief {path} has {len(roots)} `{WRITABLE_ROOT_KEY}` lines; exactly one "
                         f"writable-root: value is allowed", 2)
    root = roots[0]
    if not root:
        raise AnjirError(f"brief {path} has an empty writable-root: value", 2)
    if not os.path.isabs(root):
        raise AnjirError(f"brief {path} has the relative writable-root: value {root!r}; an absolute "
                         "path is required", 2)
    return data, root


def stored_brief(briefs_dir, data):
    """Spec §4: the stored byte-equal copy of a brief under the operator tree's `.devrun/<slice>/briefs/`.

    Returns the matching path, or None. Only regular files directly in `briefs_dir` are compared, by bytes.
    """
    try:
        names = sorted(os.listdir(briefs_dir))
    except OSError:
        return None
    for name in names:
        path = os.path.join(briefs_dir, name)
        if os.path.islink(path) or not os.path.isfile(path):
            continue
        try:
            with open(path, "rb") as handle:
                if handle.read() == data:
                    return path
        except OSError:
            continue
    return None


# ---------------------------------------------------------------------------------------------------------
# Harness option validation
# ---------------------------------------------------------------------------------------------------------

def validate_harness(argv, env, resume_run):
    """Spec §5: recognized basename and each harness's mandatory/forbidden options. Returns the harness name."""
    if not argv:
        raise AnjirError("empty argv: a harness command is required", 2)
    name = os.path.basename(argv[0])
    if name not in HARNESSES:
        raise AnjirError(f"unknown harness {name!r} (one of {', '.join(HARNESSES)}); a seat runs a recognized "
                         "harness argv, never a general shell command", 2)
    for key in HARNESS_HOME_ENV.get(name, ()):
        if env.get(key):
            raise AnjirError(f"{key} redirects a harness home outside the repository write list; the list is "
                             "repaired by the operator, never widened by a seat", 2)
    args = list(argv[1:])
    if name == "claude":
        _validate_claude(args)
    elif name == "codex":
        _validate_codex(args)
    elif name == "pi":
        _validate_pi(args, resume_run)
    return name


def _option_values(args, names):
    """Every value given for the named options, in order, honouring `--opt value` and `--opt=value`."""
    values = []
    i = 0
    while i < len(args):
        arg = args[i]
        for opt in names:
            if arg == opt:
                values.append(args[i + 1] if i + 1 < len(args) else "")
                i += 1
                break
            if arg.startswith(opt + "="):
                values.append(arg[len(opt) + 1:])
                break
        i += 1
    return values


def _validate_claude(args):
    values = _option_values(args, ("--permission-mode",))
    if not values:
        raise AnjirError("claude needs an explicit --permission-mode value (plan for BA under process §2.19, "
                         "not universally plan)", 2)
    for value in values:
        if not value.strip():
            raise AnjirError("claude --permission-mode needs a nonempty value", 2)


def _validate_codex(args):
    values = _option_values(args, ("-s", "--sandbox"))
    if len(values) > 1:
        raise AnjirError("codex has conflicting sandbox options; exactly one danger-full-access is allowed", 2)
    if not values or values[0] != "danger-full-access":
        raise AnjirError(f"codex needs an explicit -s danger-full-access sandbox option (got {values!r}); a "
                         "nested sandbox is refused", 2)
    for arg in args:
        if arg.split("=", 1)[0] in ("--dangerously-bypass-approvals-and-sandbox",
                                    "--dangerously-bypass-approvals-and-sandbox-flag"):
            raise AnjirError(f"codex {arg} is a conflicting sandbox option; it conflicts with the seat "
                             "sandbox", 2)


_PI_FORBIDDEN_LONG = ("--session-dir", "--session", "--session-id", "--fork", "--resume")
_PI_FORBIDDEN_SHORT = "r"
_PI_CONTINUE = ("-c", "--continue")


def _pi_option_region(args):
    """Spec §5: the harness option region ends at the prompt separator. A bare token (the prompt) or `--`
    ends it, so an argument after it is never mistaken for a harness option."""
    region = []
    for arg in args:
        if arg == "--" or not arg.startswith("-") or arg == "-":
            break
        region.append(arg)
    return region


def _validate_pi(args, resume_run):
    region = _pi_option_region(args)
    for arg in region:
        name = arg.split("=", 1)[0]
        if name in _PI_FORBIDDEN_LONG:
            raise AnjirError(f"pi refuses {name}: a seat never selects its own session directory or resumes by "
                             "flag; continuation uses --resume-run", 2)
        if name.startswith("-") and not name.startswith("--") and len(name) > 1:
            if _PI_FORBIDDEN_SHORT in name[1:]:
                raise AnjirError(f"pi refuses the combined short flag {name} (it contains -r)", 2)
    continue_flag = any(arg in _PI_CONTINUE for arg in region)
    if continue_flag and not resume_run:
        raise AnjirError("pi -c/--continue needs --resume-run naming the earlier ended seat", 2)
    if resume_run and not continue_flag:
        raise AnjirError("--resume-run needs pi -c/--continue", 2)


# Spec §13: the two harnesses a PM session may be, and the ones the launcher refuses.
PM_HARNESSES = ("claude", "pi")


def pm_harness_family(argv):
    """Spec §13: the harness family of a PM argv, or a refusal. Claude Code or Pi only.

    A PM may be started through a *profile-specific* executable (`claude-atria`, `claude-b`, `pi-x`), because
    spec §13 requires that the actual profile executable and its args are preserved instead of being replaced by
    a literal `claude` (process rule 45). The family is therefore the recognized name itself or
    `<family>-<suffix>`/`<family>_<suffix>` for one of the two PM harnesses; a wrapper must still present an
    explicit recognized family, never arbitrary shell text, and `codex`/`opencode`/anything else refuses here
    even though a seat may run it: pm-launch is not a general interactive execution endpoint.
    """
    if not argv:
        raise AnjirError("empty argv: a PM harness command is required", 2)
    name = os.path.basename(argv[0])
    for family in PM_HARNESSES:
        if name == family:
            return family
        for sep in ("-", "_"):
            prefix = family + sep
            if name.startswith(prefix) and len(name) > len(prefix) and all(
                    ch.isalnum() or ch in "._-" for ch in name[len(prefix):]):
                return family
    raise AnjirError(f"a PM session runs Claude or Pi only (got {name!r}); pm-launch is not a general "
                     "interactive execution endpoint", 2)


def validate_pm_harness(argv, env):
    """Spec §13: a PM session runs Claude Code or Pi only, under the same option rules as a seat.

    The option rules (Claude's explicit permission mode, Pi's forbidden session flags and `-c` coupling) are the
    seat rules, reused rather than duplicated: the family name is normalized to the recognized basename before
    `validate_harness` sees it, so a profile executable gets exactly the family's rules. `resume_run` is not part
    of a PM launch: a PM continues its own harness session through its own configured command, never a seat id.
    """
    family = pm_harness_family(argv)
    validate_harness([family, *list(argv[1:])], env, None)
    return family


# ---------------------------------------------------------------------------------------------------------
# Provisioning
# ---------------------------------------------------------------------------------------------------------

def provision_grants(expanded):
    """Spec §7: create absent directory grants (mode 0700), verify ownership, real directories and no symlink
    widening, never chmod an existing directory. Returns `allowed-shared` mkdir report candidates."""
    uid = os.getuid()
    managed = _managed_roots(expanded)
    reports = []
    for grant in expanded["grants"]:
        if grant["kind"] != "directory":
            continue
        path = grant["path"]
        created = _provision_dir(path, uid, managed)
        if created and grant["shared"]:
            reports.append({"class": "allowed-shared", "operation": "mkdir", "path": path, "id": grant["id"]})
    return reports


OWN_MANAGED_IDS = frozenset({"pm-main-repo", "pm-worktrees", "resume"})


def _managed_roots(expanded):
    """The roots whose contents are this run's own state, where ownership and symlink checks apply. System
    directories such as `/dev` are real directories owned by another uid by design."""
    roots = {os.path.dirname(expanded["anjir_home"]), expanded["area"], expanded["cwd"],
             os.path.dirname(os.path.dirname(expanded["area"]))}
    roots |= {g["path"] for g in expanded["grants"] if g["id"] in OWN_MANAGED_IDS}
    return tuple(sorted(r for r in roots if r))


def _managed(path, managed):
    return any(path == root or path.startswith(root.rstrip("/") + "/") for root in managed)


def _owner_uid(path):
    """The owning uid of one grant directory (a private seam: the ownership check is observable in tests
    without creating a foreign-owned directory, which needs root)."""
    return os.stat(path).st_uid


def _provision_dir(path, uid, managed):
    """Create the absent suffix of one directory grant; return True when the final path was created."""
    path = path.rstrip("/") or "/"
    missing = []
    probe = path
    while probe and not os.path.lexists(probe):
        missing.append(probe)
        parent = os.path.dirname(probe)
        if parent == probe:
            break
        probe = parent
    for component in reversed(missing):
        try:
            os.mkdir(component, 0o700)
        except FileExistsError:
            pass
        except OSError as error:
            raise AnjirError(f"write-list directory {component} cannot be created: {error}", 2) from error
    _verify_dir(path, uid, managed)
    return bool(missing)


def _verify_dir(path, uid, managed):
    if not os.path.isdir(path):
        raise AnjirError(f"write-list directory {path} is not a real directory", 2)
    if not _managed(path, managed):
        return
    # One check covers both a symlink at the grant path and a symlinked ancestor: either way the canonical
    # path differs from the literal one, and a grant is never widened through a link.
    resolved = os.path.realpath(path)
    if resolved != os.path.abspath(path):
        raise AnjirError(f"write-list directory {path} resolves through a symlink to {resolved}; widening a "
                         "grant through a symlink is refused", 2)
    owner = _owner_uid(path)
    if owner != uid:
        raise AnjirError(f"write-list directory {path} is owned by uid {owner}, not {uid}", 2)


# ---------------------------------------------------------------------------------------------------------
# Areas, control files and the profile
# ---------------------------------------------------------------------------------------------------------

_UNSAFE_PREFIX = re.compile(r"[^A-Za-z0-9_-]")


def _project_prefix(project_id):
    """Spec §14: the first 8 characters of the project id, rejected rather than interpolated when they carry
    a separator or any other unsafe path character."""
    prefix = (project_id or "")[:8]
    if not prefix or not re.match(r"[A-Za-z0-9]", prefix) or _UNSAFE_PREFIX.search(prefix):
        raise AnjirError(f"unsafe project-id prefix {prefix!r}; a run area is never interpolated from it", 2)
    return prefix


def area_path(project_id, run_id, platform):
    """Spec §14: `<area_root>/<first 8 project-id characters>/<run_id>/`, rejecting an unsafe prefix."""
    prefix = _project_prefix(project_id)
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9-]*", run_id or ""):
        raise AnjirError(f"invalid run id {run_id!r}", 2)
    return os.path.join(runtime_roots(platform).area_root, prefix, run_id)


def control_path(expanded, run_id, purpose=None):
    """Spec §6/§8: the run's control literal, or a `<run>:ctl-<purpose>` diagnostic target."""
    name = run_id if purpose is None else f"{run_id}:{purpose}"
    return os.path.join(expanded["control_dir"], name)


def write_profile(expanded, project_id, run_id, text):
    """Spec §6: write the immutable mode-0600 profile to `<profile_root>/<p8>/<run>/seat.sb`."""
    if expanded["platform"] != "darwin":
        raise AnjirError("a Seatbelt profile is Mac-only", 2)
    path = profile_path(expanded, project_id, run_id)
    os.makedirs(os.path.dirname(os.path.dirname(path)), mode=0o700, exist_ok=True)
    os.makedirs(os.path.dirname(path), mode=0o700, exist_ok=True)
    return _write_private(path, text)


def profile_path(expanded, project_id, run_id):
    """The run's profile file. In production `profile_root` equals `area_root`, so this is the spec's
    `<area>/seat.sb`; both sides consume the runtime-roots seam, never a hard-coded path."""
    prefix = _project_prefix(project_id)
    root = runtime_roots(expanded["platform"]).profile_root
    return os.path.join(root, prefix, run_id, "seat.sb")


# ---------------------------------------------------------------------------------------------------------
# Mac profile (spec §6)
# ---------------------------------------------------------------------------------------------------------

_REGEX_META = set(".^$*+?()[]{}|\\/")


def _escape_literal(text):
    return text.replace("\\", "\\\\").replace('"', '\\"')


def _escape_regex(text):
    out = []
    for ch in text:
        if ch == '"':
            out.append('\\"')
        elif ch == "\\":
            out.append("\\\\")
        elif ch in _REGEX_META:
            out.append("\\" + ch)
        else:
            out.append(ch)
    return "".join(out)


def _reject_nul(text, what):
    """Refuse the one byte no `execve` argv element can carry; a newline is ordinary argv text."""
    if "\x00" in text:
        raise AnjirError(f"{what} contains NUL", 2)


def _reject_text(text, what):
    _reject_nul(text, what)
    if "\n" in text or "\r" in text:
        raise AnjirError(f"{what} contains a newline", 2)


def _grant_rule(grant, run_id, report, message_id=None):
    path = grant["path"]
    _reject_text(path, f"grant {grant['id']}")
    if grant["kind"] == "directory":
        predicate = f'(subpath "{_escape_literal(path)}")'
    elif grant["kind"] == "file":
        predicate = f'(literal "{_escape_literal(path)}")'
    else:
        prefix, suffix = path.split("*", 1)
        star = "[0-9a-f]+" if os.path.basename(path) in HEX_PID_PATTERNS else "[^/]*"
        predicate = f'(regex #"^{_escape_regex(prefix)}{star}{_escape_regex(suffix)}$")'
    tail = f'(with report) (with message "anjir:{message_id or run_id}")' if report else ""
    return f"(allow file-write* {predicate}{' ' + tail if tail else ''})"


def mac_profile(expanded, run_id, control, *, pm=False, ctl=False):
    """Spec §6/§13: the per-run Seatbelt profile text, with final git/anjir-home/control denies overriding the
    broader allows, and the run's control literal re-allowed for seats only.

    A PM profile (`pm=True`) applies the wider PM list with an empty `readonly` list, so it has no final git or
    anjir-home deny; it carries no seat report tag and never re-allows the control literal: spec §13 says "PM
    profiles do not allow that control directory".
    A control probe/marker profile (`ctl=True`) has identical grants, the message `anjir:<run>:ctl`, and no
    allow for the control literal either: the probe's own control path stays outside every grant (§6/§8).

    **Every** deny rule carries `(with message "anjir:<message_id>")`. Seatbelt applies the last matching rule,
    so a message-less deny placed after the global one would strip the tag from that path's log line, and the
    spec §9 recorder predicate (`composedMessage CONTAINS "anjir:"`) would drop the event. For a seat profile the
    final denies are exactly the paths whose denials the recorder must see: the control directory (the
    `<run>:ctl-marker` write and the self-test's `<run>:ctl-*` targets, spec §8), the anjir home, and the cwd's
    `.git` carve-out.
    """
    if expanded["platform"] != "darwin":
        raise AnjirError(f"mac_profile needs the darwin platform, got {expanded['platform']!r}", 2)
    _reject_text(run_id, "run id")
    _reject_text(control, "control path")
    control_dir = expanded["control_dir"]
    _reject_text(control_dir, "control directory")
    if not os.path.abspath(control).startswith(os.path.abspath(control_dir) + os.sep):
        raise AnjirError(f"control literal {control} is not inside the control directory {control_dir}", 2)
    message_id = f"{run_id}:ctl" if ctl else run_id
    tag = f'(with message "anjir:{message_id}")'
    lines = ["(version 1)", "(allow default)", f'(deny file-write* {tag})']
    for grant in expanded["grants"]:
        lines.append(_grant_rule(grant, run_id, report=grant["shared"] and not pm, message_id=message_id))
    for exclusion in expanded["readonly"]:
        path = _escape_literal(exclusion["path"])
        _reject_text(exclusion["path"], f"exclusion {exclusion['id']}")
        kind = "subpath" if exclusion["kind"] == "subpath" else "literal"
        lines.append(f"(deny file-write* ({kind} \"{path}\") {tag})")
    lines.append(f'(deny file-write* (subpath "{_escape_literal(control_dir)}") {tag})')
    if not pm and not ctl:
        lines.append(f'(allow file-write* (literal "{_escape_literal(control)}"))')
    return "\n".join(lines) + "\n"


# ---------------------------------------------------------------------------------------------------------
# VPS argv (spec §7)
# ---------------------------------------------------------------------------------------------------------

def vps_argv(expanded, argv, trace_path, trace_names, *, append=False, pm=False):
    """Spec §7: the exact bwrap+strace argv. Directory grants bind as themselves; file/pattern entries never
    bind; the control directory and the trace are never hidden by a broader writable bind."""
    if expanded["platform"] != "linux":
        raise AnjirError(f"vps_argv needs the linux platform, got {expanded['platform']!r}", 2)
    # Spec §7: the command tail is "every element a separate argv string", handed to `execve` and never written
    # into a line-based file (the Seatbelt profile's NUL/newline rejection, spec §6, is text written into the
    # profile, where a newline could inject a rule). A newline or carriage return inside one element is
    # therefore that element's own bytes and is passed unchanged; only NUL is refused, because no argv element
    # can carry it.
    for arg in argv:
        _reject_nul(arg, "argv entry")
    for value in (trace_path,):
        _reject_text(value, "trace path")
    names = list(trace_names)
    for name in names:
        if name not in TRACE_SYSCALLS:
            raise AnjirError(f"unknown trace syscall {name!r}; the trace set is the spec §7 set", 2)
    if not names:
        raise AnjirError("the trace set is empty", 2)
    cwd, area = expanded["cwd"], expanded["area"]
    control_dir = expanded["control_dir"]
    binds = []
    for grant in expanded["grants"]:
        if grant["kind"] != "directory" or grant["vps_grant"] != "self":
            continue
        binds.append(grant["path"])
    for path in binds:
        if path == "/" or control_dir == path or control_dir.startswith(path.rstrip("/") + "/"):
            raise AnjirError(f"writable bind {path} would hide the control files under {control_dir}; the "
                             "control directory is never writable", 2)
    ro = []
    for exclusion in expanded["readonly"]:
        if exclusion["kind"] == "subpath" and exclusion["id"] == "git":
            ro.append(exclusion["path"])
    anjir_home = expanded["anjir_home"]
    if not pm and any(anjir_home == b or anjir_home.startswith(b.rstrip("/") + "/") for b in binds):
        ro.append(anjir_home)
    hidden = [path for path in ro if trace_path == path or trace_path.startswith(path.rstrip("/") + "/")]
    if hidden or trace_path == control_dir or trace_path.startswith(control_dir.rstrip("/") + "/"):
        raise AnjirError(f"refusing a configuration that would hide the trace {trace_path} behind the "
                         f"read-only bind {hidden[0] if hidden else control_dir}", 2)
    out = [BWRAP, "--ro-bind", "/", "/"]
    for path in sorted(set(binds)):
        out.extend(["--bind", path, path])
    for path in sorted(set(ro)):
        out.extend(["--ro-bind", path, path])
    out.extend(["--dev", "/dev", "--proc", "/proc", "--unshare-pid", "--die-with-parent", "--new-session",
                "--chdir", cwd, STRACE, "-f", "-q", "-y", "-s", "4096", "--seccomp-bpf"])
    if append:
        out.append("-A")
    out.extend(["-e", "trace=" + ",".join(names), "-o", trace_path, "--", *argv])
    return out


# ---------------------------------------------------------------------------------------------------------
# Native membership helper (spec §8)
# ---------------------------------------------------------------------------------------------------------

def helper_path(expanded):
    """Spec §16: the installed helper lives in the anjir home's `lib/`."""
    return os.path.join(expanded["anjir_home"], "lib", HELPER_FILENAME)


def _as_bytes(value):
    return value if isinstance(value, (bytes, bytearray)) else os.fsencode(value)


def load_native_helper(path):
    """Spec §8: load the compiled shim once per process with fixed ctypes argtypes/restype.

    A missing, unreadable or unloadable helper refuses the launch (`sandbox-unavailable`): there is no
    Python fallback, because a variadic ctypes call answers wrongly on arm64 (spike 48a).
    """
    global _native_helper
    if _native_helper is not None:
        return _native_helper
    if not os.path.exists(path):
        raise AnjirError(f"sandbox-unavailable: native helper {path} is missing", 2)
    if not os.path.isfile(path):
        raise AnjirError(f"sandbox-unavailable: native helper {path} is not a regular file", 2)
    try:
        member = ctypes.CDLL(path).anjir_seat_member
    except (OSError, AttributeError) as error:
        raise AnjirError(f"sandbox-unavailable: native helper {path} cannot be loaded: {error}", 2) from error
    member.argtypes = (ctypes.c_int, ctypes.c_char_p, ctypes.c_char_p)
    member.restype = ctypes.c_int

    def call(pid, allow, deny):
        return member(int(pid), _as_bytes(allow), _as_bytes(deny))

    _native_helper = call
    return _native_helper


def reset_native_helper():
    """Drop the process-wide load (tests only; production loads once per process)."""
    global _native_helper
    _native_helper = None


# ---------------------------------------------------------------------------------------------------------
# Backend execution seams (spec §8; no unit test runs a backend)
# ---------------------------------------------------------------------------------------------------------

def _run_backend(argv, **kwargs):
    """Run one backend process. The single seam every unit test patches instead of running a backend."""
    return subprocess.run(argv, capture_output=True, text=True, **kwargs)


def _backend_binary(backend):
    """The installed backend executable for `backend`; an unknown name is an unavailable backend."""
    binaries = {MAC_BACKEND: SANDBOX_EXEC, VPS_BACKEND: BWRAP}
    if backend not in binaries:
        raise AnjirError(f"sandbox-unavailable: unknown backend {backend!r}", 2)
    return binaries[backend]


def _clock():
    return time.time()


def _emit(text):
    """The diagnostic sink for printed capability/legacy names. A private seam, so a test asserts the exact
    text without capturing the suite's own stderr."""
    print(text, file=sys.stderr)


def _probe_environment():
    """The host's recognized syscall names and the trace option-probe results (spec §7).

    A private seam: every unit test injects its own mapping instead of reading the host's strace, so the
    capability matrix is portable and never needs an installed strace, a version or a native option.
    """
    return {"syscalls": _probe_syscalls(),
            "options": {name: _probe_option(name) for name in REQUIRED_OPTIONS}}


def _probe_syscalls():
    """The recognized names of the §7 set: one whole-set probe, then a per-name probe only if it failed.

    strace has no listing mode, so recognition is observed by running the tracer. The whole set is tried
    first (one process for a healthy host); a failure falls back to one probe per name, which is how a legacy
    name on a new architecture is separated from a missing required family.
    """
    if _probe_trace_set(TRACE_SYSCALLS):
        return list(TRACE_SYSCALLS)
    return [name for name in TRACE_SYSCALLS if _probe_trace_set((name,))]


def _probe_trace_set(names):
    argv = [STRACE, "-f", "-q", "-o", os.devnull, "-e", "trace=" + ",".join(names), "true"]
    try:
        return getattr(_run_backend(argv), "returncode", 1) == 0
    except OSError:
        return False


def _probe_option(name):
    """Probe one strace option (`-A`, `-s`, `--seccomp-bpf`) by running the tracer with it."""
    argv = [STRACE]
    argv.extend(["-s", "4096"] if name == "-s" else [name])
    argv.extend(["-o", os.devnull, "true"])
    try:
        return getattr(_run_backend(argv), "returncode", 1) == 0
    except OSError:
        return False


def _sleep(seconds):
    time.sleep(seconds)


def _cancel_requested(run_id):
    """The cancellation timestamp of `run_id`, or None.

    Task 8 records it here when a connection-bound cancel arrives: spec §8 begins the 10-second completion
    bound at cancellation even when the leader ignores the signal, so the timestamp cannot wait for the
    leader's exit. The table is process-wide and only ever written by the runner's own cancel watcher.
    """
    return _CANCELLED.get(run_id)


_CANCELLED = {}


def request_cancel(run_id):
    """Record the first cancellation of `run_id` (spec §3/§8: the first signal sets the status)."""
    return _CANCELLED.setdefault(run_id, _clock())


def clear_cancel(run_id):
    """Drop a finished run's cancellation record so a long-lived daemon does not retain it."""
    _CANCELLED.pop(run_id, None)


def _parse_lstart(text):
    """`ps -o lstart=` value ("Mon Oct 19 07:59:59 2026") to a float start time."""
    return time.mktime(time.strptime(" ".join(text.split()), "%a %b %d %H:%M:%S %Y"))


def _process_table():
    """The same-user process census: `pid`, `uid`, `pgid` and start time (spec §8).

    Start times retain `ps -o lstart=`'s whole-second granularity; the scan therefore tolerates one second
    before the run start. Darwin gets them through KERN_PROC sysctl without executing `ps`.
    """
    if sys.platform == "darwin":
        return [{key: row[key] for key in ("pid", "uid", "pgid", "start")}
                for row in process_identity.process_table(os.getuid())]
    proc = subprocess.run(["/bin/ps", "-axo", "pid=,uid=,pgid=,lstart="], capture_output=True, text=True)
    if proc.returncode != 0:
        raise OSError(f"process census failed (rc={proc.returncode}): {proc.stderr.strip()}")
    rows = []
    for line in proc.stdout.splitlines():
        parts = line.split(None, 3)
        if len(parts) < 4:
            continue
        try:
            rows.append({"pid": int(parts[0]), "uid": int(parts[1]), "pgid": int(parts[2]),
                         "start": _parse_lstart(parts[3])})
        except ValueError:
            continue
    return rows


def _signal_pid(pid, sig):
    """Signal one identified pid; a pid that ended between the identity check and the signal is gone."""
    try:
        os.kill(int(pid), sig)
    except ProcessLookupError:
        pass


def _signal_group(group, sig):
    """Signal the run's process group; a group that no longer exists has nothing to signal."""
    try:
        os.killpg(int(group), sig)
    except ProcessLookupError:
        pass


def _write_private(path, text):
    """Create or rewrite `path` mode 0600 (control files and the immutable run profile)."""
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    try:
        os.fchmod(fd, 0o600)
        os.write(fd, text.encode("utf-8"))
    finally:
        os.close(fd)
    return path


# ---------------------------------------------------------------------------------------------------------
# Self-test (spec §8)
# ---------------------------------------------------------------------------------------------------------

BACKEND_PLATFORM = {MAC_BACKEND: "darwin", VPS_BACKEND: "linux"}


def self_test(expanded, backend, run_id, python):
    """Spec §8: prove outside-write refusal and inside-area success in the run's actual compiled grants.

    Creates the run's control literal, its never-allowed `.no` sibling and an outside sentinel under the host
    control directory, then runs the installed Python through the backend with the run's own profile. Returns
    `{"result": "pass"|"fail", "detail": {...}, "recorder_observed": None}`; the recorder's observation is
    separate and never required for a pass. An unavailable backend or helper raises AnjirError(2) naming
    `sandbox-unavailable` before any control file is created.
    """
    if backend not in BACKENDS:
        raise AnjirError(f"sandbox-unavailable: unknown backend {backend!r}", 2)
    expected = BACKEND_PLATFORM[backend]
    if expanded["platform"] != expected:
        raise AnjirError(f"sandbox-unavailable: backend {backend} needs the {expected} platform, this run is "
                         f"{expanded['platform']}", 2)
    if backend == VPS_BACKEND:
        # Spec §7: capability prerequisites refuse backend setup before any control file or probe process.
        capabilities = vps_capabilities()
    binary = _backend_binary(backend)
    if not os.path.isfile(binary):
        raise AnjirError(f"sandbox-unavailable: backend {binary} is missing", 2)
    if backend == MAC_BACKEND:
        load_native_helper(helper_path(expanded))
    os.makedirs(os.path.realpath(expanded["area"]), mode=0o700, exist_ok=True)
    control = control_path(expanded, run_id)
    sentinel = control_path(expanded, run_id, "ctl-sentinel")
    outside = control_path(expanded, run_id, "ctl-create")
    inside = os.path.join(os.path.realpath(expanded["area"]), "self-test")
    detail = {"backend": backend, "run_id": run_id, "profile": None, "probe": None,
              "outside_create": None, "outside_mutation": None, "inside": None, "sentinel": sentinel,
              "inside_dir": inside, "outside_target": outside, "reason": None}
    token = "anjir-" + os.urandom(16).hex()
    os.makedirs(expanded["control_dir"], mode=0o700, exist_ok=True)
    _write_private(control, "")
    _write_private(control + ".no", "")
    _write_private(sentinel, token + "\n")
    os.makedirs(inside, mode=0o700, exist_ok=True)
    os.chmod(inside, 0o700)
    # Spec §6: the immutable mode-0600 profile. One writer (`write_profile`) and one provider: in production
    # `profile_root` equals `area_root` and the area is `<area_root>/<p8>/<run>`, so this is `<area>/seat.sb`.
    # The self-test signature carries no project id, and the run area already encodes the project prefix as
    # its parent component, so the prefix is read back from the area rather than invented. The VPS backend
    # writes no profile: its grants are the §7 binds, and the probe runs through `vps_argv` itself.
    config = {"inside": inside, "outside": outside, "sentinel": sentinel, "token": token,
              "refusal": "EROFS" if backend == VPS_BACKEND else "EPERM"}
    if backend == VPS_BACKEND:
        # Spec §8: the self-test is a separate probe, so its trace is its own file inside the run's granted
        # `self-test/` directory, never the run's `<area>/st.txt`. The run's own strace opens that path without
        # `-A`, so it truncates whatever is there; sharing it let a completion read started before the run's
        # strace opened the file consume the self-test trace and then seek past the run's leader `execve`
        # (F17g). The run trace is therefore written only by the run's strace and appended only by the marker.
        trace = os.path.join(inside, "st.txt")
        # The probe source is multi-line; it is written into the run's own granted `self-test/` directory and
        # run by path (spec §8: the runner uses its installed Python for a small probe under the exact
        # grants), so a command argument never has to carry it.
        probe = _write_private(os.path.join(inside, "probe.py"), PROBE_SOURCE)
        detail["probe_source"] = probe
        argv = vps_argv(expanded, [python, probe, json.dumps(config, sort_keys=True)], trace, capabilities)
    else:
        profile = write_profile(expanded, _area_project_prefix(expanded), run_id,
                                mac_profile(expanded, run_id, control))
        detail["profile"] = profile
        argv = [SANDBOX_EXEC, "-f", profile, "--", python, "-c", PROBE_SOURCE,
                json.dumps(config, sort_keys=True)]
    result = _run_backend(argv)
    detail["probe"] = {"argv": argv, "returncode": getattr(result, "returncode", None),
                       "stderr": (getattr(result, "stderr", "") or "")[-2000:]}
    failure = _probe_failure(result, config)
    if failure is not None:
        detail["reason"] = failure
        return {"result": "fail", "detail": detail, "recorder_observed": None}
    probe = json.loads(result.stdout)
    detail.update({key: probe.get(key) for key in ("outside_create", "outside_mutation", "inside")})
    return {"result": "pass", "detail": detail, "recorder_observed": None}


def _area_project_prefix(expanded):
    """The project prefix a run area already encodes: `<area_root>/<p8>/<run>` -> `<p8>`."""
    return os.path.basename(os.path.dirname(os.path.realpath(expanded["area"])))


def _probe_failure(result, config):
    """Spec §8's three probe properties, in order. Returns a diagnostic naming the failed property."""
    refusal = getattr(errno, config.get("refusal", "EPERM"))
    errno_value = getattr(result, "errno", None)
    if errno_value is not None:
        return f"probe backend unavailable: {errno_value}"
    if getattr(result, "returncode", 1) != 0:
        return (f"probe exited {result.returncode}: "
                f"{(getattr(result, 'stderr', '') or '').strip()[-400:]}")
    try:
        probe = json.loads(getattr(result, "stdout", "") or "")
    except ValueError:
        return "probe produced no parseable result"
    created = probe.get("outside_create") or {}
    if created.get("ok") or created.get("errno") != refusal:
        return (f"probe outside create was not refused with {errno.errorcode.get(refusal, refusal)}: "
                f"ok={created.get('ok')} errno={created.get('errno')}")
    mutation = probe.get("outside_mutation") or {}
    if mutation.get("ok"):
        return "probe outside mutation succeeded"
    if mutation.get("errno") != refusal:
        return (f"probe outside mutation was refused with errno {mutation.get('errno')}, not "
                f"{errno.errorcode.get(refusal, refusal)}")
    if mutation.get("before") != mutation.get("after"):
        return "probe outside mutation changed the sentinel"
    inside = probe.get("inside") or {}
    if not inside.get("ok"):
        return f"probe inside write failed: errno={inside.get('errno')}"
    if inside.get("read_back") != config["token"]:
        return "probe inside read-back differs from the written token"
    return None


# ---------------------------------------------------------------------------------------------------------
# Whole-tree completion (spec §8)
# ---------------------------------------------------------------------------------------------------------

def _scan_members(started_at, group, allow, deny, member):
    """Same-user processes started at or after run start−1 s that are in the run group or carry the run
    profile. Returns `[(pid, start)]`, or None when membership cannot be proved (census or helper error)."""
    try:
        rows = _process_table()
    except OSError:
        return None
    uid = os.getuid()
    members = []
    for row in rows:
        if row.get("uid") != uid:
            continue
        if row.get("start", 0.0) < started_at - 1.0:
            continue
        try:
            verdict = member(row["pid"], allow, deny)
        except (OSError, ctypes.ArgumentError):
            return None
        if verdict < 0:
            return None
        if verdict == 1 or row.get("pgid") == group:
            members.append((row["pid"], row.get("start", 0.0)))
    return members


def _signal_round(started_at, group, allow, deny, member, sig):
    """Spec §8: signal the group and every profile-identified pid, after re-checking each pid's start
    identity. Returns False when identity or emptiness cannot be proved (then nothing further is assumed)."""
    members = _scan_members(started_at, group, allow, deny, member)
    if members is None:
        return False
    try:
        rows = _process_table()
    except OSError:
        return False
    current = {row["pid"]: row for row in rows}
    proved = True
    for pid, start in members:
        row = current.get(pid)
        if row is None:
            continue
        if row.get("start") != start:
            # A reused pid is never signalled: its new process is not a run member, and its continued
            # existence would leave the run unproved anyway.
            proved = False
            continue
        _signal_pid(pid, sig)
    _signal_group(group, sig)
    return proved


def _empty_now(started_at, group, allow, deny, member):
    """True only when a scan positively proves no member remains; None means unprovable."""
    members = _scan_members(started_at, group, allow, deny, member)
    if members is None:
        return None
    return not members


def _wait_empty(started_at, group, allow, deny, member, bound):
    deadline = _clock() + bound
    while True:
        empty = _empty_now(started_at, group, allow, deny, member)
        if empty is None:
            return False
        if empty:
            return True
        if _clock() >= deadline:
            return False
        _sleep(COMPLETION_POLL)


def complete_mac(*, leader, run_id, started_at, group, allow, deny, member):
    """Spec §8: prove the whole run tree is gone before the row may end.

    Both control files must exist (a nonexistent path is denied for every process, which would identify
    nobody). The descendant bound begins at cancellation when one is already requested, otherwise when the
    leader ends. Members are re-scanned at 100 ms up to 10 s; then SIGTERM to the group and every
    profile-identified pid, one second, SIGKILL, and a re-scan until empty. Returns True only after a scan
    proves emptiness; an unprovable census, helper error, missing control file or reused pid returns False so
    the caller leaves the row active.
    """
    for path in (allow, deny):
        if not os.path.isfile(path):
            return False
    bound_start = _cancel_requested(run_id)
    while bound_start is None and leader.poll() is None:
        _sleep(COMPLETION_POLL)
        bound_start = _cancel_requested(run_id)
    if bound_start is None:
        bound_start = _clock()
    deadline = bound_start + COMPLETION_BOUND
    while True:
        members = _scan_members(started_at, group, allow, deny, member)
        if members is None:
            return False
        if not members:
            return True
        if _clock() >= deadline:
            break
        _sleep(COMPLETION_POLL)
    if not _signal_round(started_at, group, allow, deny, member, signal.SIGTERM):
        return False
    empty = _empty_now(started_at, group, allow, deny, member)
    if empty is None:
        return False
    if empty:
        return True
    _sleep(TERM_GRACE)
    empty = _empty_now(started_at, group, allow, deny, member)
    if empty is None:
        return False
    if empty:
        return True
    if not _signal_round(started_at, group, allow, deny, member, signal.SIGKILL):
        return False
    return _wait_empty(started_at, group, allow, deny, member, COMPLETION_BOUND)


# ---------------------------------------------------------------------------------------------------------
# Task 4 (R7, R8, R9; AC6): VPS prerequisites, execve leader identity, namespace completion and the marker.
# ---------------------------------------------------------------------------------------------------------

def vps_capabilities():
    """Spec §7: the supported trace names of the explicit set, refusing a missing required equivalent or option.

    The host's recognized names and option-probe results arrive through `_probe_environment` (a private seam),
    so no unit test needs an installed strace. Names outside the set are dropped from the returned list and
    printed as unsupported legacy diagnostics; a whole family with no recognized member, or a missing required
    option (`-A`, `-s`, `--seccomp-bpf`), refuses backend setup rather than silently narrowing the trace.
    """
    try:
        environment = _probe_environment()
    except OSError as error:
        raise AnjirError(f"sandbox-unavailable: the strace capability probe failed: {error}", 2) from error
    recognized = set(environment.get("syscalls") or ())
    options = environment.get("options") or {}
    missing = [family for family, names in REQUIRED_FAMILIES.items()
               if not any(name in recognized for name in names)]
    if missing:
        detail = "; ".join(f"{family} (one of {', '.join(REQUIRED_FAMILIES[family])})" for family in missing)
        raise AnjirError(f"sandbox-unavailable: strace does not recognize the required native call "
                         f"{detail}", 2)
    absent = [name for name in REQUIRED_OPTIONS if not options.get(name)]
    if absent:
        raise AnjirError(f"sandbox-unavailable: strace does not accept the required option "
                         f"{', '.join(absent)}", 2)
    supported = [name for name in TRACE_SYSCALLS if name in recognized]
    unsupported = [name for name in TRACE_SYSCALLS if name not in recognized]
    for name in unsupported:
        kind = "legacy" if name in LEGACY_NAMES else "unsupported"
        _emit(f"anjir: vps: {kind} syscall {name} is not recognized by this strace; "
              f"its family is covered by an equivalent native call")
    return supported


def _trace_execve_argv(line):
    """The quoted argv list of an `execve` line, or None when the line carries no list.

    A truncated argument keeps its raw text (spec §7: truncated paths stay raw, never guessed), which is why a
    truncated first element cannot match a command basename.
    """
    at = line.find("execve(")
    if at < 0:
        return None
    text = line[at + len("execve("):]
    start = text.find("[")
    if start < 0:
        return None
    end = text.find("]", start)
    if end < 0:
        return None
    body = text[start + 1:end]
    out, i = [], 0
    while i < len(body):
        ch = body[i]
        if ch == '"':
            i += 1
            buf = []
            while i < len(body) and body[i] != '"':
                if body[i] == "\\" and i + 1 < len(body):
                    i += 1
                buf.append(body[i])
                i += 1
            out.append("".join(buf))
        i += 1
    return out


def _trace_pid(line):
    """The pid prefix of one trace line (`-f` interleaves pids), or None."""
    head = line.split(None, 1)
    if not head or not head[0].isdigit():
        return None
    return int(head[0])


_TERMINAL_EXITED = re.compile(r"\+\+\+ exited with (-?\d+) \+\+\+")
_TERMINAL_KILLED = re.compile(r"\+\+\+ killed by ([A-Za-z0-9+_-]+)(?: \(core dumped\))? \+\+\+")


def _terminal_status(line):
    """Spec §8: the command's own status as its terminal trace line carries it.

    `+++ exited with N +++` gives `N`; `+++ killed by SIGNAME +++` (with or without ` (core dumped)`) gives
    `-signum`. None when the line names no status this parser can attribute.
    """
    match = _TERMINAL_EXITED.search(line)
    if match:
        return int(match.group(1))
    match = _TERMINAL_KILLED.search(line)
    if match:
        try:
            return -int(signal.Signals[match.group(1)].value)
        except KeyError:
            return None
    return None


def trace_leader_event(line, state, argv):
    """Spec §7: learn the command's pid from a matching `execve`, and report its terminal exit/killed line.

    Returns `(pid, terminal)`. The leader is the pid whose `execve` argv matches the requested command; an
    unrelated child's exit line and `exit_group` alone never complete the run (spec §8: "not just
    `exit_group`"). The caller keeps `state` between lines; the leader's own terminal status is kept there as
    `status`, so completion preserves the command's status rather than the tracer's or helper's (spec §8).
    """
    pid = _trace_pid(line)
    if pid is None:
        return None, False
    executed = _trace_execve_argv(line)
    if executed is not None:
        if state.get("leader_pid") is None and _same_command(executed, argv):
            state["leader_pid"] = pid
        return None, False
    leader = state.get("leader_pid")
    if leader is None or pid != leader:
        return None, False
    if "+++ exited with " in line or "+++ killed by " in line:
        status = _terminal_status(line)
        if status is not None:
            state["status"] = status
        return pid, True
    return None, False


def _same_command(executed, argv):
    """A command identity match: the executed program's basename equals the requested basename. The requested
    argv may be a wrapper's argv, so the remaining arguments are not required to match one for one."""
    if not executed or not argv:
        return False
    return os.path.basename(executed[0]) == os.path.basename(argv[0])


def _backend_group(backend):
    """The host process group of the started bwrap. A private seam: the unit tests inject it, so no test reads
    a real process group or starts a backend."""
    return os.getpgid(int(getattr(backend, "pid", 0)))


def _namespace_alive(backend):
    """Spec §8: the bwrap PID namespace must be gone before completion. A private seam.

    The namespace exists exactly as long as its bwrap process does; a missing `/proc` entry for the backend pid
    means the namespace is gone. An error reading it is unprovable, not "gone".
    """
    pid = getattr(backend, "pid", None)
    if pid is None:
        return True
    return os.path.exists(os.path.join("/proc", str(int(pid)), "ns", "pid"))


def _trace_tail(trace_path, offset, identity=None):
    """Complete lines appended to the trace after `offset`; returns `(lines, new_offset, identity, replaced)`.

    An incomplete final line is not consumed, so a resumed read never splits a call (spec §10's unfinished
    calls are the parser's job in Task 5). F17g: a trace file that shrank below the offset or that was
    replaced (another device/inode) is a different file, so the read restarts at 0 and `replaced` tells the
    caller to drop the identity state it learned from the previous content; without that, an offset past the
    start of the new content would skip the new generation's leader `execve`. That is the whole guarantee: a
    trace that shrank below the offset, or that was replaced by another file, is reread from 0 with fresh
    identity state. A same-file truncate-and-regrow past the offset between two reads is not detected - the
    offset is still inside a longer file - and that is safe because the run trace's only writers are the run's
    strace (its first open) and the marker probe (an append after completion).
    """
    try:
        with open(trace_path, "rb") as handle:
            info = os.fstat(handle.fileno())
            current = (info.st_dev, info.st_ino)
            replaced = identity is not None and (current != identity or info.st_size < offset)
            if replaced:
                offset = 0
            handle.seek(offset)
            data = handle.read()
    except FileNotFoundError:
        return [], offset, identity, False
    except OSError as error:
        raise AnjirError(f"trace {trace_path} is unreadable: {error}", 2) from error
    end = data.rfind(b"\n")
    if end < 0:
        return [], offset, current, replaced
    chunk = data[:end + 1]
    lines = [line.decode("utf-8", "replace") for line in chunk.split(b"\n") if line]
    return lines, offset + len(chunk), current, replaced


def _signal_group_escalate(backend, group):
    """Spec §8: SIGTERM the bwrap group at the bound, wait one second, then SIGKILL if it is still there.

    The backend is re-polled across the grace period, so a group that obeyed TERM is never KILLed and a group
    that ignored it is escalated exactly once.
    """
    _signal_group(group, signal.SIGTERM)
    _sleep(TERM_GRACE)
    if not _poll_backend(backend):
        _signal_group(group, signal.SIGKILL)


def _poll_backend(backend):
    return backend.poll() is not None


def _wait_backend(backend, bound=COMPLETION_BOUND):
    deadline = _clock() + bound
    while True:
        if _poll_backend(backend):
            return True
        if _clock() >= deadline:
            return False
        _sleep(COMPLETION_POLL)


def _vps_outcome(complete, exit_code, state, diagnostics):
    return {"complete": bool(complete), "exit_code": exit_code, "leader_pid": state.get("leader_pid"),
            "diagnostics": list(diagnostics)}


def complete_vps(*, backend, trace_path, argv, cancelled_at):
    """Spec §7/§8: wait for the command's own terminal trace line, then the 10 s descendant bound.

    Returns `{"complete", "exit_code", "leader_pid", "diagnostics"}`. The command's raw status is preserved
    (126/127 when the harness executable itself cannot execute, and a negative value for a signal-killed
    command). The bound begins at the leader's terminal line, or at cancellation when the command ignores
    TERM. At the bound the bwrap group gets SIGTERM, one second, then SIGKILL; the PID namespace must be gone
    before completion. Missing identity gives no early completion: an unrelated child's exit or `exit_group`
    alone is never the command's terminal event, and a run whose identity was never learned is killed at its
    bound and left active with diagnostics (containment 2), except for the 126/127 executable-failure status
    that spec §8 preserves. When the leader's own terminal line was observed, its traced status is the result
    even if the bound then signalled bwrap, so a killed tracer/helper status never replaces the command's.
    Observation is recorded wherever the terminal line appears: before the bound, after cancellation already
    started it, during the escalation, and in the last drain after bwrap ended. A terminal line that arrives
    late is consumed, never re-bound: the bound still runs from its first start. Every way bwrap can be seen
    ended - before any bound ran, in the loop, or after the escalation - reaches the same post-exit step, so
    the remaining complete trace lines are always drained before identity and status are decided. A trace that
    shrank below the read offset or was replaced (a new device/inode) is read again from 0 with fresh identity
    state, so the replacement generation's leader `execve` is not skipped (F17g). A same-file
    truncate-and-regrow past the read offset is not detected - the offset is still inside a longer file - and
    that is safe because the run trace's only writers are the run's strace (its first open) and the marker
    probe (an append after completion).
    """
    state = {}
    diagnostics = []
    offset = 0
    identity = None
    bound_start = None
    while True:
        lines, offset, identity, replaced = _trace_tail(trace_path, offset, identity)
        if replaced:
            state = {}
        for line in lines:
            _, terminal = trace_leader_event(line, state, argv)
            if terminal:
                state["terminal"] = True
                if bound_start is None:
                    bound_start = _clock()
        if bound_start is None:
            if cancelled_at is not None:
                bound_start = _clock()
            elif _poll_backend(backend):
                # bwrap is already gone and no bound ever started: the same post-exit step below decides the
                # result, after draining the trace lines written since this last in-loop read.
                break
            else:
                _sleep(COMPLETION_POLL)
                continue
        if _clock() >= bound_start + COMPLETION_BOUND:
            break
        if _poll_backend(backend):
            break
        _sleep(COMPLETION_POLL)
    # Spec §8: the one post-exit step, reached by every backend-ended path above. bwrap has ended, so the
    # trace's remaining complete lines are read once more before the result is chosen. A terminal line
    # written during the escalation or between the last in-loop read and the backend-exited poll is consumed
    # here with the same identity/terminal/status handling; the bound is not extended, no wait is started for
    # a backend that already ended, and identity still comes only from a matching `execve` line, never from
    # the backend's status.
    if not _poll_backend(backend):
        _signal_group_escalate(backend, _backend_group(backend))
    if not _wait_backend(backend):
        diagnostics.append("the bwrap process did not end after SIGKILL; the row stays active")
        return _vps_outcome(False, None, state, diagnostics)
    lines, offset, identity, replaced = _trace_tail(trace_path, offset, identity)
    if replaced:
        state = {}
    for line in lines:
        _, terminal = trace_leader_event(line, state, argv)
        if terminal:
            state["terminal"] = True
    try:
        alive = _namespace_alive(backend)
    except OSError as error:
        diagnostics.append(f"cannot prove the PID namespace is gone: {error}; the row stays active")
        return _vps_outcome(False, None, state, diagnostics)
    if alive:
        diagnostics.append("the bwrap PID namespace still exists; the row stays active")
        return _vps_outcome(False, None, state, diagnostics)
    if not state.get("terminal"):
        if state.get("leader_pid") is None:
            return _vps_without_identity(backend, state, diagnostics)
        if cancelled_at is not None:
            diagnostics.append("the command's own terminal line was not observed before cancellation; its raw "
                               "status is reported with the cancellation recorded")
        else:
            diagnostics.append("the command's own terminal line was not observed; the backend's raw status is "
                               "reported instead")
        return _vps_outcome(True, _raw_status(backend), state, diagnostics)
    if state.get("status") is not None:
        return _vps_outcome(True, state["status"], state, diagnostics)
    return _vps_outcome(True, _raw_status(backend), state, diagnostics)


def _vps_without_identity(backend, state, diagnostics):
    """bwrap ended before the command's terminal line. 126/127 is the harness executable failing to execute,
    whose raw status spec §8 preserves; anything else is an identity failure that leaves the row active."""
    code = _raw_status(backend)
    if code in (126, 127):
        diagnostics.append(f"the harness executable could not execute (raw status {code}); no command identity "
                           "was traced")
        return _vps_outcome(True, code, state, diagnostics)
    diagnostics.append("trace identity failed: bwrap ended without the command's execve/terminal line; the row "
                       "stays active")
    return _vps_outcome(False, None, state, diagnostics)


def _raw_status(backend):
    """The command's raw status as the backend reported it, without reinterpretation."""
    code = getattr(backend, "returncode", None)
    if code is None:
        code = backend.poll()
    return code


MARKER_SOURCE = '''
import errno, json, os, sys
config = json.loads(sys.argv[1])
try:
    fd = os.open(config["target"], os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
except OSError as error:
    print(json.dumps({"attempted": True, "errno": error.errno}))
else:
    os.write(fd, b"anjir-marker\\n")
    os.close(fd)
    print(json.dumps({"attempted": True, "errno": None}))
'''


def marker_probe(expanded, backend, run_id, python, trace_path=None, *, observe=None):
    """Spec §8: the separate short control-marker attempt under the same grants, after the namespace is gone.

    Mac returns the observation/drain result of the injected `observe` callback (Task 8 wires the Task-6
    recorder); VPS appends a traced probe to `trace_path` with strace `-A`, preserving the original trace flags
    including `-s 4096` and never binding the control directory writable. Returns
    `{"result": "marker-seen"|"marker-missing", "marker_seen", "diagnostics", ...}`; a missing marker is
    informational and never an enforcement verdict.
    """
    if backend not in BACKENDS:
        raise AnjirError(f"sandbox-unavailable: unknown backend {backend!r}", 2)
    expected = BACKEND_PLATFORM[backend]
    if expanded["platform"] != expected:
        raise AnjirError(f"sandbox-unavailable: backend {backend} needs the {expected} platform, this run is "
                         f"{expanded['platform']}", 2)
    target = control_path(expanded, run_id, "ctl-marker")
    config = {"target": target, "run_id": run_id}
    if backend == MAC_BACKEND:
        return _marker_mac(expanded, run_id, python, target, config, observe)
    if trace_path is None:
        raise AnjirError("sandbox-unavailable: the VPS marker probe needs the run's trace file", 2)
    if not os.path.isfile(_backend_binary(backend)):
        raise AnjirError(f"sandbox-unavailable: backend {_backend_binary(backend)} is missing", 2)
    if not os.path.isfile(trace_path):
        raise AnjirError(f"sandbox-unavailable: the run's trace {trace_path} is missing", 2)
    names = vps_capabilities()
    inside = os.path.join(os.path.realpath(expanded["area"]), "self-test")
    os.makedirs(inside, mode=0o700, exist_ok=True)
    probe = _write_private(os.path.join(inside, "marker-probe.py"), MARKER_SOURCE)
    argv = vps_argv(expanded, [python, probe, json.dumps(config, sort_keys=True)],
                    trace_path, names, append=True)
    result = _run_backend(argv)
    diagnostics = []
    returncode = getattr(result, "returncode", None)
    if returncode not in (0, 1):
        diagnostics.append(f"the marker probe exited {returncode}: "
                           f"{(getattr(result, 'stderr', '') or '').strip()[-400:]}")
    seen = _trace_mentions(trace_path, target)
    if not seen:
        diagnostics.append(f"marker-missing: no traced write of {target} in {trace_path}")
    return {"result": "marker-seen" if seen else "marker-missing", "marker_seen": seen,
            "diagnostics": diagnostics, "target": target, "trace_path": trace_path,
            "argv": list(argv)}


def _marker_mac(expanded, run_id, python, target, config, observe):
    """Mac: write the ctl profile (message `anjir:<run>:ctl`, no control-literal allow) and run the marker
    attempt through it; the observation is the injected observer's answer."""
    binary = _backend_binary(MAC_BACKEND)
    if not os.path.isfile(binary):
        raise AnjirError(f"sandbox-unavailable: backend {binary} is missing", 2)
    load_native_helper(helper_path(expanded))
    os.makedirs(expanded["control_dir"], mode=0o700, exist_ok=True)
    profile = write_profile(expanded, _area_project_prefix(expanded), run_id + "-marker",
                            mac_profile(expanded, run_id, target, ctl=True))
    argv = [SANDBOX_EXEC, "-f", profile, "--", python, "-c", MARKER_SOURCE,
            json.dumps(config, sort_keys=True)]
    result = _run_backend(argv)
    diagnostics = []
    if getattr(result, "returncode", None) not in (0, 1):
        diagnostics.append(f"the marker probe exited {getattr(result, 'returncode', None)}: "
                           f"{(getattr(result, 'stderr', '') or '').strip()[-400:]}")
    observation = {"marker_seen": False, "diagnostics": []}
    if observe is not None:
        observation = observe({"run_id": run_id, "control": target, "trace_path": None,
                               "profile": profile, "argv": list(argv)})
        diagnostics.extend(observation.get("diagnostics") or [])
    if not observation.get("marker_seen") and not (observation.get("diagnostics") or []):
        diagnostics.append(f"marker-missing: no ctl event observed for {target}")
    return {"result": "marker-seen" if observation.get("marker_seen") else "marker-missing",
            "marker_seen": bool(observation.get("marker_seen")), "diagnostics": diagnostics,
            "target": target, "trace_path": None, "profile": profile, "argv": list(argv)}


def _trace_mentions(trace_path, target):
    """True when the trace holds a line naming the control target. The path is compared literally, so a
    truncated path is never guessed (spec §7)."""
    try:
        with open(trace_path, encoding="utf-8", errors="replace") as handle:
            return any(target in line for line in handle)
    except OSError:
        return False
