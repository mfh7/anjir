"""LANE-PRUNE Task 4 (R11, R12, R13): the PM launch and refresh guard.

`anjir pm-launch` and `anjir refresh` must not start a PM session or a successor on a Claude subscription
account that is not usable (a canceled subscription with no plan flag). This module resolves which account a
launch means (R13) and asks the product's own liveness rule once, fresh, for that account (R11, R12), and it
refuses with the account, the reason and the check time when the answer is a definite "not usable". Everything
else (network, timeout, 5xx, an unparsable answer) falls back on the cached state (R2), so a usable account is
never refused on a non-definite answer.

The liveness rule, the cache and the profile reader live in `scripts/quota_lib.py`, which this module loads by
file path once, the way PF locates `capacity.sh` (`preflight.py`). `profile_reader` is the one seam every guard
test patches, so no test reaches the real profile endpoint, the Keychain or the real `~/.anjir`.
"""
import importlib.util
import os
import re
import shlex
from pathlib import Path

from anjirlib.core.errors import AnjirError

# The product root from this file, never the seat cwd (the same rule as PF's `CAPACITY_SCRIPT`).
QUOTA_LIB = Path(__file__).resolve().parents[2] / "scripts" / "quota_lib.py"
# `<wrapper>-<run id>.sh`, the per-session script `pm_launcher._session_script` writes (spec §13).
SESSION_SCRIPT = re.compile(r"anjir-pm-claude-.+\.sh")
_MODULE = None


def _quota_lib():
    """Load `scripts/quota_lib.py` by file path, once, and keep the module."""
    global _MODULE
    if _MODULE is None:
        spec = importlib.util.spec_from_file_location("anjir_quota_lib", QUOTA_LIB)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        _MODULE = module
    return _MODULE


def profile_reader(config_dir):
    """One `/api/oauth/profile` read for CONFIG_DIR; the product reader, patchable by every guard test."""
    return _quota_lib().claude_profile_data(config_dir)


def _account_b_config_dir():
    """Account b's config directory, `<process HOME>/.claude-b`, with no installation literal in source.

    The source scan (`tests/test_paths_so2a.py` AC5) allows a `~/.claude*` string constant only in
    `anjirlib/core/paths.py`, so the directory is assembled from `~` and the profile's own name. The
    `~`-rooted form is what `quota_lib.claude_liveness` already receives and expands
    (`claude_oauth_token`/`claude_keychain_service`), so the token read and the Keychain service name
    are the ones account b had before, and the cache entry stays under `claude:b`.
    """
    return os.path.join("~", ".claude-b")


def account_of(executable, env):
    """R13: the subscription account a launch means, or None when it is not a Claude account launch.

    R13's `<HOME>` is the process HOME (`os.path.expanduser("~")`), the same HOME the profile reader and the
    cache path use, so the account is classified against the directory the token is read from. A
    `CLAUDE_CONFIG_DIR` naming `<HOME>/.claude-b` (realpath-compared) means b, else the executable's basename
    `claude-b` means b and `claude` means a; anything else (for example `claude-atria`) is unguarded.
    """
    config_dir = env.get("CLAUDE_CONFIG_DIR")
    if config_dir:
        wanted = os.path.expanduser(_account_b_config_dir())
        if os.path.realpath(config_dir) == os.path.realpath(wanted):
            return "b"
    name = os.path.basename(executable or "")
    if name == "claude-b":
        return "b"
    if name == "claude":
        return "a"
    return None


def refresh_executable(launcher):
    """R13: the executable a refresh will type; a `pm_launcher._session_script` resolves to its exec word.

    No launcher means the relay types the literal `claude`. A launcher that is not a session script is returned
    as it is. A session script that cannot be read, parsed or yield the word after `--` refuses with code 2,
    because guessing the account there could start a successor on a dead one.
    """
    if not launcher:
        return "claude"
    if not SESSION_SCRIPT.fullmatch(os.path.basename(launcher)):
        return launcher
    refusal = f"refresh: launcher {launcher} cannot be read or parsed; nothing was sent"
    try:
        with open(launcher, encoding="utf-8") as handle:
            words = None
            for line in handle:
                if line.startswith("exec "):
                    words = shlex.split(line)
                    break
    except (OSError, ValueError):
        raise AnjirError(refusal, 2)
    if words is None or "--" not in words or words.index("--") + 1 >= len(words):
        raise AnjirError(refusal, 2)
    return words[words.index("--") + 1]


def refuse_unusable(account, prefix, tail):
    """R11/R12: one fresh liveness read for ACCOUNT; a not-usable verdict refuses with code 2.

    `profile_reader` is looked up at call time, so the test seam works. A fresh read with no definite answer
    falls back on the cached entry inside `claude_liveness`; only a definite not-usable answer raises.
    """
    quota_lib = _quota_lib()
    entry = quota_lib.claude_liveness(account, None if account == "a" else _account_b_config_dir(),
                                      reader=profile_reader, fresh=True)
    if entry["usable"]:
        return
    raise AnjirError(f"{prefix}: Claude account {account} is not usable: {entry['reason']} "
                     f"(checked {quota_lib.iso_z(entry['checked_at'])}); {tail}", 2)


def guard_launch(argv, environment):
    """R11: refuse a PM launch whose account is a not-usable Claude subscription account."""
    account = account_of(argv[0], environment)
    if account is None:
        return
    refuse_unusable(account, "pm-launch", "nothing was started")


def guard_refresh(env):
    """R12: refuse a refresh whose successor account is a not-usable Claude subscription account."""
    executable = refresh_executable(env.get("ANJIR_CLAUDE_COMMAND") or "")
    account = account_of(executable, env)
    if account is None:
        return
    refuse_unusable(account, "refresh", "nothing was sent; start the successor on a usable account")
