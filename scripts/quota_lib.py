#!/usr/bin/env python3
"""Stateless fetch/parse helpers for the quota lanes (stdlib only).

Two shapes live here: the *machine* shape (`5h`, raw ints) that `scripts/capacity.sh --machine`
prints, and the raw values the TUI (`scripts/quota`) formats itself. This module never holds a
timer, never prints a token, and never opens a paid path.
"""
import datetime as dt
import email.utils
import fcntl
import glob
import hashlib
import json
import math
import os
import re
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

KENARI_KEY = "~/.config/opencode/kenari-oc.key"
GLM_KEY = "~/Backups/omniroute/keys/zai-codex.key"
CLAUDE_USAGE_URL = "https://api.anthropic.com/api/oauth/usage"  # from the CLI binary; undocumented
CLAUDE_PROFILE_URL = "https://api.anthropic.com/api/oauth/profile"  # from the CLI binary; undocumented
# TUI labels stay here because `scripts/quota` renders them; the machine shape never uses them.
CLAUDE_WINDOWS = {"five_hour": "5hr", "seven_day": "1wk", "seven_day_opus": "1wk opus",
                  "seven_day_sonnet": "1wk sonnet"}
CLAUDE_MACHINE_WINDOWS = {"five_hour": "5h", "seven_day": "1wk"}
CODEX_AUTH = "~/.codex/auth.json"
# The cheapest GPT-6: measured 34 tok per probe on gpt-6-sol vs 13 tok on gpt-6-luna. Fixed on
# purpose: it must NOT follow config.toml, or a heavier model would silently raise the bill.
CODEX_PROBE_MODEL = "gpt-6-luna"
CODEX_API = "https://chatgpt.com/backend-api/codex/responses"
CODEX_USAGE = "https://chatgpt.com/backend-api/wham/usage"  # pure GET, 0 tokens
CODEX_OAUTH = "https://auth.openai.com/oauth/token"
CODEX_CLIENT_ID = "app_EMoamEEZ73f0CkXaXp7hrann"
CODEX_MACHINE_WINDOWS = {"primary_window": "5h", "secondary_window": "1wk"}
KENARI_WINDOWS = {"week": 10080, "month": 43200}
KENARI_MACHINE_WINDOWS = {"month": "1mo", "week": "1wk"}
GLM_UNITS = {3: 60, 6: 10080}
ZAI_UNITS = {3: "5h", 6: "1wk"}


def read_key(path):
    with open(os.path.expanduser(path)) as f:
        return f.read().strip()


def get_json(url, header, value, timeout=15):
    req = urllib.request.Request(url, headers={header: value})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return json.load(r)


def epoch(x):
    return dt.datetime.fromtimestamp(x) if x else None


def iso(s):
    return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).astimezone().replace(tzinfo=None)


def win(minutes):
    minutes = int(minutes or 0)
    for size, unit in ((43200, "mo"), (10080, "wk"), (1440, "d"), (60, "hr")):
        if minutes and minutes % size == 0:
            return f"{minutes // size}{unit}"
    return f"{minutes}min" if minutes else "?"


def finite(x):
    x = float(x)
    if not math.isfinite(x):
        raise ValueError(f"non-finite value {x}")
    return x


def win_machine(minutes):
    """Machine window vocabulary: 300 -> `5h`, 10080 -> `1wk`, 43200 -> `1mo`; else None."""
    try:
        minutes = int(minutes)
    except (TypeError, ValueError):
        return None
    return {300: "5h", 10080: "1wk", 43200: "1mo"}.get(minutes)


def iso_z(epoch_s):
    """Epoch seconds -> `YYYY-MM-DDTHH:MM:SSZ` (UTC); a missing or unrepresentable value is `-`.

    The formatter never raises: an epoch outside the platform's `time_t`/datetime range (a hostile
    or corrupt `nextResetTime`) would otherwise escape the lane's failure boundary as a traceback.
    Parse-time validation (`checked_epoch`) rejects such a value as a lane failure first.
    """
    if epoch_s is None:
        return "-"
    try:
        return dt.datetime.fromtimestamp(epoch_s, dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    except (TypeError, ValueError, OverflowError, OSError):
        return "-"


def checked_epoch(value):
    """A timestamp every formatter can render, or a lane parse failure.

    Code review round 1 finding 5: a numeric reset outside the representable range reached the
    renderer and escaped as `OverflowError`/`OSError`/`ValueError`, killing the whole run instead
    of failing its lane.
    """
    if value is None:
        return None
    try:
        epoch = int(value)
        dt.datetime.fromtimestamp(epoch, dt.timezone.utc)
    except (TypeError, ValueError, OverflowError, OSError):
        raise QuotaError("timestamp is not representable")
    return epoch


def claude_env(config_dir):
    """None for the primary account; CLAUDE_CONFIG_DIR for a second profile like claude-b."""
    if not config_dir:
        return None
    return {**os.environ, "CLAUDE_CONFIG_DIR": os.path.expanduser(config_dir)}


def claude_plan_file(config_dir=None):
    # CLAUDE_CONFIG_DIR moves the whole profile, config included: $DIR/.claude.json vs ~/.claude.json
    return (os.path.expanduser(config_dir) + "/.claude.json") if config_dir \
        else os.path.expanduser("~/.claude.json")


def claude_keychain_service(config_dir=None):
    """macOS keeps Claude Code tokens in Keychain; a non-default profile suffixes sha256(dir)[:8]."""
    if not config_dir:
        return "Claude Code-credentials"
    h = hashlib.sha256(os.path.abspath(os.path.expanduser(config_dir)).encode()).hexdigest()[:8]
    return f"Claude Code-credentials-{h}"


def _claude_config_dir(config_dir=None):
    return os.path.expanduser(config_dir) if config_dir else os.path.expanduser("~/.claude")


def claude_oauth_token(config_dir=None, timeout=5):
    """Read the OAuth access token for this profile. Never printed, never written.

    Keychain first (macOS), then `<config_dir>/.credentials.json` so a Linux box without
    `security` still has a free path. The fallback applies to both accounts."""
    try:
        p = subprocess.run(["security", "find-generic-password", "-s",
                            claude_keychain_service(config_dir), "-w"],
                           capture_output=True, text=True, timeout=timeout)
    except (OSError, subprocess.TimeoutExpired):
        p = None
    if p is not None and not p.returncode and p.stdout.strip():
        try:
            token = (json.loads(p.stdout).get("claudeAiOauth") or {}).get("accessToken")
        except ValueError:
            token = None
        if token:
            return token
    try:
        with open(os.path.join(_claude_config_dir(config_dir), ".credentials.json")) as f:
            return (json.load(f).get("claudeAiOauth") or {}).get("accessToken")
    except (OSError, ValueError):
        return None


def claude_account_a(home=None):
    """Account `a` is configured when the default config dir (`~/.claude`) exists."""
    return os.path.isdir(os.path.join(os.path.expanduser(home or "~"), ".claude"))


def claude_account_b(home=None):
    """Account `b` is configured when `~/.claude-b` exists."""
    return os.path.isdir(os.path.join(os.path.expanduser(home or "~"), ".claude-b"))


def parse_claude_usage(data):
    """GET /api/oauth/usage -> [(label, pct, resets_at)]: utilization is already a percent."""
    rows = [(label, finite(data[key]["utilization"]),
             iso(data[key]["resets_at"]) if data[key].get("resets_at") else None)
            for key, label in CLAUDE_WINDOWS.items()
            if isinstance(data.get(key), dict) and data[key].get("utilization") is not None]
    if not rows:
        raise RuntimeError("no claude usage windows")
    return rows


class RateLimited(Exception):
    """HTTP 429: the endpoint said 'wait', which is never a reason to spend on the paid path."""

    def __init__(self, message, retry_after=180.0):
        super().__init__(message)
        try:
            retry_after = float(retry_after)
        except (TypeError, ValueError):
            retry_after = 180.0
        self.retry_after = retry_after if math.isfinite(retry_after) and retry_after > 0 else 180.0


# --- output-safe reason vocabulary (code review round 1 finding 6) -----------------------------
# Machine mode prints `reason=<token>`; the token comes from this fixed vocabulary only, never from
# `str(exception)`. Exception text can carry a header value -- a mistakenly pasted multi-line key
# makes stdlib header validation quote the whole credential -- so it never reaches the output.
REASONS = ("timeout", "network", "parse", "no-key", "config", "error")


class QuotaError(RuntimeError):
    """A lane failure that already knows its output-safe reason token."""

    def __init__(self, message, reason="parse"):
        super().__init__(message)
        self.reason = reason if reason in REASONS else "error"


def http_reason(code):
    """`HTTP <code>` is the only parameterised member of the vocabulary: a numeric code."""
    return f"HTTP {int(code)}"


def reason_of(exc):
    """Map an exception to one vocabulary token. Never returns arbitrary exception text."""
    reason = getattr(exc, "reason", None)
    if reason in REASONS:
        return reason
    if isinstance(reason, str) and re.fullmatch(r"HTTP \d{3}", reason):
        return reason
    if isinstance(exc, RateLimited):
        return http_reason(429)
    if isinstance(exc, urllib.error.HTTPError):
        return http_reason(exc.code)
    message = str(exc)
    if re.fullmatch(r"HTTP \d{3}", message):
        return message
    name = type(exc).__name__.lower()
    if isinstance(exc, (TimeoutError, subprocess.TimeoutExpired)) or "timeout" in name:
        return "timeout"
    if isinstance(exc, urllib.error.URLError):
        return "network"
    if isinstance(exc, (FileNotFoundError, PermissionError, IsADirectoryError, NotADirectoryError)):
        return "config"
    if isinstance(exc, OSError):
        return "network"
    if isinstance(exc, (ValueError, KeyError, TypeError, IndexError, AttributeError)):
        return "parse"
    return "error"


def reason_token(reason):
    """Exactly one token on exactly one physical line: quote when needed, escape what would break it."""
    reason = reason or "error"
    if all(ch.isalnum() or ch in "._:/+-" for ch in reason):
        return reason
    escaped = (reason.replace("\\", "\\\\").replace('"', '\\"').replace("\n", "\\n")
               .replace("\r", "\\r").replace("\t", "\\t"))
    return f'"{escaped}"'


def retry_after(headers, default=180.0, now=None):
    """Seconds to wait, from a Retry-After header (seconds or HTTP-date); sane default on junk.

    `now` is the injectable clock used to resolve an HTTP-date; a past or unparseable value
    falls back to `default`.
    """
    v = headers.get("Retry-After") or headers.get("retry-after")
    if v is None:
        return default
    try:
        seconds = float(v)
    except (TypeError, ValueError):
        try:
            when = email.utils.parsedate_to_datetime(str(v))
        except (TypeError, ValueError):
            return default
        if when is None:
            return default
        if when.tzinfo is None:
            when = when.replace(tzinfo=dt.timezone.utc)
        now = (dt.datetime.now(dt.timezone.utc).timestamp() if now is None
               else (now() if callable(now) else now))
        seconds = when.timestamp() - now
    return seconds if math.isfinite(seconds) and seconds > 0 else default


def claude_profile_age_label(account):
    """A file-fallback provenance label: `(profil 23 Okt)` or `(file, umur tak diketahui)`.

    The live `/api/oauth/profile` path needs no marker (it is fresh by definition); the
    `~/.claude.json` fallback must ALWAYS be marked so it can never masquerade as a live
    plan, even when `oauthAccount.profileFetchedAt` is missing or unparsable.
    """
    ts = account.get("profileFetchedAt")
    if not isinstance(ts, (int, float)) or not ts:
        return "(file, umur tak diketahui)"
    try:
        when = dt.datetime.fromtimestamp(ts / 1000.0)
    except (OSError, OverflowError, ValueError):
        return "(file, umur tak diketahui)"
    return f"(profil {when.day} {ID_MONTHS.get(when.month, when.month)})"


ID_MONTHS = {1: "Jan", 2: "Feb", 3: "Mar", 4: "Apr", 5: "Mei", 6: "Jun",
             7: "Jul", 8: "Agu", 9: "Sep", 10: "Okt", 11: "Nov", 12: "Des"}


def claude_plan_from_profile(profile):
    """The live plan label from a `/api/oauth/profile` payload.

    The rate-limit tier names the plan (it is what the usage windows are metered against);
    a generic tier (`ai`) is not a plan name, so the `has_claude_*` flags and the organization
    type take over — the same rule as the file mapping in `scripts/quota`.
    """
    org = profile.get("organization") if isinstance(profile.get("organization"), dict) else {}
    account = profile.get("account") if isinstance(profile.get("account"), dict) else {}
    org_type = str(org.get("organization_type") or "")
    tier = str(org.get("rate_limit_tier") or "").removeprefix("default_").removeprefix("claude_")
    if tier and tier != "ai":  # a generic tier is not a plan name
        plan = titled(tier)
    elif account.get("has_claude_max"):
        plan = "Max"
    elif account.get("has_claude_pro"):
        plan = "Pro"
    else:
        plan = titled(org_type.removeprefix("claude_"))
    return seat_plan_label(org_type, org.get("seat_tier"), plan)


def seat_plan_label(org_type, seat_tier, plan):
    """A Team/Enterprise seat names its seat first: `Team Premium (Max 5x)`.

    The seat is the last word of the seat tier (`team_bendep_nonprofit_premium` -> Premium); without a
    seat tier, or outside a Team/Enterprise organization, the plan label stays as it is."""
    org = str(org_type or "").removeprefix("claude_")
    seat = str(seat_tier or "").rsplit("_", 1)[-1]
    if org not in ("team", "enterprise") or not seat:
        return plan
    head = f"{titled(org)} {titled(seat)}"
    return head if not plan or plan == titled(org) else f"{head} ({plan})"


def claude_profile_data(config_dir=None, opener=urllib.request.urlopen, timeout=15):
    """Raw GET /api/oauth/profile payload (the CLI's own endpoint); plan lives here live."""
    token = claude_oauth_token(config_dir)
    if not token:
        raise RuntimeError("no claude oauth token in keychain")
    req = urllib.request.Request(CLAUDE_PROFILE_URL, headers={"Authorization": f"Bearer {token}"})
    try:
        with opener(req, timeout=timeout) as r:
            data = json.load(r)
    except urllib.error.HTTPError as e:
        if e.code == 429:
            raise RateLimited(f"claude profile HTTP {e.code}", retry_after(e.headers or {}))
        raise RuntimeError(f"claude profile HTTP {e.code}")
    if not isinstance(data, dict):
        raise RuntimeError("claude profile returned no object")
    return data


# --- Claude liveness (R1) and its cache (R2) -----------------------------------------------------
LIVENESS_TTL = 21600


def liveness_path():
    """`<HOME>/.anjir/lane-liveness.json`; HOME is read at call time (the tests swap it)."""
    return os.path.join(os.path.expanduser("~"), ".anjir", "lane-liveness.json")


def classify_claude_profile(payload):
    """R1: one `/api/oauth/profile` answer -> `{"usable", "reason"}`, or None for no answer."""
    if not isinstance(payload, dict):
        return None
    org = payload.get("organization")
    account = payload.get("account")
    if not isinstance(org, dict) or not isinstance(account, dict):
        return None
    status = org.get("subscription_status")
    has_max = account.get("has_claude_max")
    has_pro = account.get("has_claude_pro")
    if not isinstance(status, str) or not isinstance(has_max, bool) or not isinstance(has_pro, bool):
        return None
    if status != "active" and not has_max and not has_pro:
        billing = org.get("billing_type")
        reason = f"subscription_status={status}"
        if isinstance(billing, str):
            reason += f" billing_type={billing}"
        return {"usable": False, "reason": reason}
    return {"usable": True, "reason": ""}


def claude_verdict(reader, config_dir):
    """The R1 rule behind a reader's failure boundary: any Exception is no definite answer."""
    try:
        return classify_claude_profile(reader(config_dir))
    except Exception:
        return None


def read_liveness(path=None):
    """The cache's top-level object; a missing, unreadable, non-object or corrupt file is `{}`."""
    path = path or liveness_path()
    try:
        with open(path, encoding="utf-8") as f:
            data = json.load(f)
    except (OSError, ValueError, RecursionError):
        return {}
    return data if isinstance(data, dict) else {}


def write_liveness_entry(key, entry, path=None):
    """Atomically set one entry, keeping every other entry; an OSError skips the write.

    Concurrent writers serialize on a sibling `<path>.lock` with `fcntl.flock`, so the re-read and
    the `os.replace` cannot interleave and lose another writer's entry (R2).
    """
    path = path or liveness_path()
    directory = os.path.dirname(path) or "."
    tmp = None
    try:
        os.makedirs(directory, exist_ok=True)
        lock = open(path + ".lock", "a")
    except OSError:
        return
    with lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX)
            data = read_liveness(path)
            data[key] = entry
            fd, tmp = tempfile.mkstemp(dir=directory, prefix=".lane-liveness.")
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                json.dump(data, f)
            os.replace(tmp, path)
            tmp = None
        except OSError:
            if tmp is not None:
                try:
                    os.unlink(tmp)
                except OSError:
                    pass


def claude_liveness(account, config_dir, *, reader=None, clock=None, path=None, fresh=False):
    """The cached R2 answer for one Claude account; `fresh=True` always asks the reader first."""
    key = f"claude:{account}"
    reader = reader or claude_profile_data
    clock = clock or time.time
    path = path or liveness_path()
    cached = read_liveness(path).get(key)
    valid = (isinstance(cached, dict) and isinstance(cached.get("usable"), bool)
             and isinstance(cached.get("reason"), str)
             and not isinstance(cached.get("checked_at"), bool)
             and isinstance(cached.get("checked_at"), (int, float)))
    if valid and not fresh and clock() - cached["checked_at"] < LIVENESS_TTL:
        return cached
    verdict = claude_verdict(reader, config_dir)
    if verdict is not None:
        entry = {**verdict, "checked_at": int(clock())}
        write_liveness_entry(key, entry, path)
        return entry
    return cached if valid else {"usable": True, "reason": "", "checked_at": None}


def claude_usage_data(config_dir=None, opener=urllib.request.urlopen, timeout=15):
    """Raw GET /api/oauth/usage payload; the caller picks the shape it wants."""
    token = claude_oauth_token(config_dir)
    if not token:
        raise RuntimeError("no claude oauth token in keychain")
    req = urllib.request.Request(CLAUDE_USAGE_URL, headers={"Authorization": f"Bearer {token}"})
    try:
        with opener(req, timeout=timeout) as r:
            data = json.load(r)
    except urllib.error.HTTPError as e:
        if e.code == 429:
            raise RateLimited(f"claude usage HTTP {e.code}", retry_after(e.headers or {}))
        raise RuntimeError(f"claude usage HTTP {e.code}")
    if not isinstance(data, dict):
        raise RuntimeError("claude usage returned no object")
    return data


def claude_usage_api(config_dir=None, opener=urllib.request.urlopen, timeout=15):
    """Account quota straight from the API: 0 tokens per check, instead of a ~8300-token probe."""
    return parse_claude_usage(claude_usage_data(config_dir, opener=opener, timeout=timeout))


def claude_rows(config_dir=None, opener=urllib.request.urlopen, timeout=15):
    """Machine rows for one account: only `five_hour`/`seven_day`, raw percent and epoch."""
    account = "b" if config_dir and os.path.expanduser(config_dir).rstrip("/").endswith(".claude-b") else "a"
    data = claude_usage_data(config_dir, opener=opener, timeout=timeout)
    rows = []
    for key, window in CLAUDE_MACHINE_WINDOWS.items():
        if key not in data:
            continue
        w = data[key]
        if not isinstance(w, dict):
            raise QuotaError("claude usage window is not an object")
        resets = w.get("resets_at")
        rows.append({"window": window,
                     "pct": required_measurement(w.get("utilization"), "claude utilization"),
                     "resets_epoch": checked_epoch(iso(resets).timestamp()) if resets else None,
                     "account": account})
    if not rows:
        raise RuntimeError("no claude usage windows")
    return rows


def titled(s):
    return " ".join(w[:1].upper() + w[1:] for w in str(s or "").replace("_", " ").split())


def codex_rows(last):
    return titled(last.get("plan_type")), [(win(last[key].get("window_minutes") or minutes),
                           finite(last[key].get("used_percent", 0)), epoch(last[key].get("resets_at")), "")
                          for key, minutes in (("primary", 300), ("secondary", 10080)) if last.get(key)]


def parse_codex(lines):
    last = plan = None
    for line in lines:
        if '"rate_limits"' not in line:
            continue
        try:
            r = json.loads(line)["payload"]["rate_limits"]
        except Exception:
            continue
        if r and r.get("primary"):
            last, plan = r, r.get("plan_type") or plan
    if not last:
        raise RuntimeError("no rate_limits in rollout")
    if last.get("plan_type") is None and plan:
        last = {**last, "plan_type": plan}
    return codex_rows(last)


def mtime(f):
    try:
        return os.path.getmtime(f)
    except OSError:
        return 0


def codex_header_rows(headers):
    """x-codex-* response headers -> (plan, rows). Headers arrive before any body bytes."""
    get = headers.get  # case-insensitive for HTTPMessage, exact for a test dict
    norm = {}
    for k in ("x-codex-plan-type", "x-codex-primary-used-percent", "x-codex-primary-window-minutes",
              "x-codex-primary-reset-at", "x-codex-primary-reset-after-seconds",
              "x-codex-secondary-used-percent", "x-codex-secondary-window-minutes",
              "x-codex-secondary-reset-at", "x-codex-secondary-reset-after-seconds"):
        v = get(k)
        if v is not None:
            norm[k] = v

    def resets(at_key, after_key):
        try:
            return epoch(int(norm[at_key]))
        except (KeyError, ValueError, TypeError):
            pass
        try:
            return dt.datetime.now() + dt.timedelta(seconds=int(norm[after_key]))
        except (KeyError, ValueError, TypeError):
            return None

    rows = []
    for prefix, minutes in (("primary", 300), ("secondary", 10080)):
        if f"x-codex-{prefix}-used-percent" not in norm:
            continue
        try:
            pct = finite(norm[f"x-codex-{prefix}-used-percent"])
            win_min = int(float(norm.get(f"x-codex-{prefix}-window-minutes", minutes)))
        except (ValueError, TypeError):
            continue
        rows.append((win(win_min), pct, resets(f"x-codex-{prefix}-reset-at",
                                               f"x-codex-{prefix}-reset-after-seconds"), ""))
    if not rows:
        raise RuntimeError("no x-codex limit headers in codex API response")
    return titled(norm.get("x-codex-plan-type")), rows


def codex_tokens(auth_path=CODEX_AUTH):
    """(access_token, refresh_token, account_id) from the Codex CLI login. Tokens are never printed."""
    with open(os.path.expanduser(auth_path)) as f:
        t = (json.load(f).get("tokens") or {})
    if not t.get("access_token"):
        raise RuntimeError("no access_token in codex auth.json (run `codex login`?)")
    return t.get("access_token"), t.get("refresh_token"), t.get("account_id")


def codex_refresh_token(refresh, opener=urllib.request.urlopen, timeout=20):
    """Exchange a refresh_token for a fresh access_token. In-memory only; auth.json is never written."""
    body = json.dumps({"grant_type": "refresh_token", "client_id": CODEX_CLIENT_ID,
                       "refresh_token": refresh}).encode()
    req = urllib.request.Request(CODEX_OAUTH, data=body, headers={"Content-Type": "application/json"})
    try:
        with opener(req, timeout=timeout) as r:
            data = json.load(r)
    except urllib.error.HTTPError as e:
        raise RuntimeError(f"codex token refresh HTTP {e.code} (run `codex login`?)")
    if not data.get("access_token"):
        raise RuntimeError("codex token refresh returned no access_token")
    return data["access_token"], data.get("account_id")


class CodexUnauthorized(Exception):
    pass


def codex_api_rows(access, account, opener=urllib.request.urlopen, timeout=30):
    """One minimal Responses call -> (plan, rows). Limits come from response headers; the body is never read."""
    body = json.dumps({"model": CODEX_PROBE_MODEL, "input": [{"type": "message", "role": "user",
                       "content": [{"type": "input_text", "text": "ok"}]}],
                       "stream": True, "store": False}).encode()
    headers = {"Authorization": f"Bearer {access}", "Content-Type": "application/json"}
    if account:
        headers["ChatGPT-Account-Id"] = account
    req = urllib.request.Request(CODEX_API, data=body, headers=headers)
    try:
        r = opener(req, timeout=timeout)
    except urllib.error.HTTPError as e:
        if e.code in (401, 403):
            raise CodexUnauthorized(f"codex API HTTP {e.code}")
        raise RuntimeError(f"codex API HTTP {e.code}")
    with r:
        return codex_header_rows(r.headers)


def fetch_codex_api():
    # ponytail: account-level limits straight from the Codex API, so other machines' usage counts too
    access, refresh, account = codex_tokens()
    try:
        plan, rows = codex_api_rows(access, account)
    except CodexUnauthorized:
        if not refresh:
            raise
        new_access, new_account = codex_refresh_token(refresh)
        plan, rows = codex_api_rows(new_access, new_account or account)
    return plan, [(label, pct, resets, "") for label, pct, resets, _ in rows]


def fetch_codex_rollout():
    pattern = os.path.expanduser("~/.codex/sessions/*/*/*/rollout-*.jsonl")
    # ponytail: only the newest 20 rollouts are scanned; older limits are too stale to matter
    for f in sorted(glob.glob(pattern), key=mtime, reverse=True)[:20]:
        asof = dt.datetime.fromtimestamp(mtime(f)).strftime("%m-%d %H:%M")
        try:
            with open(f, errors="ignore") as fh:
                lines = fh.read().splitlines()
            plan, rows = parse_codex(lines)
        except (OSError, RuntimeError, ValueError, TypeError):
            continue
        return plan, [(label, pct, resets, f"data {asof}") for label, pct, resets, _ in rows]
    raise RuntimeError("no codex rollout with rate_limits")


def codex_usage(data):
    """wham/usage JSON -> (plan, rows). Same numbers the Responses probe reports, minus the spend."""
    if not isinstance(data, dict):
        raise RuntimeError("codex usage response is not an object")
    rl = data.get("rate_limit")
    rl = rl if isinstance(rl, dict) else {}
    rows = []
    for key in ("primary_window", "secondary_window"):
        w = rl.get(key)
        if not isinstance(w, dict) or w.get("used_percent") is None:
            continue
        try:
            pct = finite(w["used_percent"])
            minutes = int(w.get("limit_window_seconds") or 0) // 60
            resets = epoch(w.get("reset_at"))
        except (ValueError, TypeError):
            continue
        rows.append((win(minutes), pct, resets))
    if not rows:
        raise RuntimeError("no rate_limit windows in codex usage response")
    return titled(data.get("plan_type")), rows


def codex_usage_data(opener=urllib.request.urlopen, timeout=15):
    """Raw GET wham/usage (0 tokens), refreshing the token in memory on a 401."""
    access, refresh, account = codex_tokens()

    def get(tok, acct):
        headers = {"Authorization": f"Bearer {tok}"}
        if acct:
            headers["ChatGPT-Account-Id"] = acct
        try:
            with opener(urllib.request.Request(CODEX_USAGE, headers=headers), timeout=timeout) as r:
                return json.load(r)
        except urllib.error.HTTPError as e:
            if e.code == 429:
                raise RateLimited(f"codex usage HTTP {e.code}", retry_after(e.headers or {}))
            if e.code == 401:
                raise CodexUnauthorized(f"codex usage HTTP {e.code}")
            raise RuntimeError(f"codex usage HTTP {e.code}")

    try:
        return get(access, account)
    except CodexUnauthorized:
        if not refresh:
            raise
        new_access, new_account = codex_refresh_token(refresh)
        return get(new_access, new_account or account)


def codex_usage_call(opener=urllib.request.urlopen, timeout=15):
    """(plan, rows) from GET wham/usage: the TUI shape, kept for `scripts/quota`."""
    return codex_usage(codex_usage_data(opener=opener, timeout=timeout))


def codex_machine_rows(data):
    """Machine rows: `primary`->`5h`, `secondary`->`1wk`, raw percent and epoch."""
    if not isinstance(data, dict):
        raise RuntimeError("codex usage response is not an object")
    rl = data.get("rate_limit")
    rl = rl if isinstance(rl, dict) else {}
    plan = titled(data.get("plan_type"))
    rows = []
    for key, window in CODEX_MACHINE_WINDOWS.items():
        if key not in rl:
            continue
        w = rl[key]
        if not isinstance(w, dict):
            raise QuotaError("codex usage window is not an object")
        pct = required_measurement(w.get("used_percent"), "codex used_percent")
        resets = w.get("reset_at")
        rows.append({"window": window, "pct": pct,
                     "resets_epoch": checked_epoch(resets) if isinstance(resets, (int, float)) else None,
                     "plan": plan})
    if not rows:
        raise RuntimeError("no rate_limit windows in codex usage response")
    return rows


def parse_kenari(data):
    rows, plan = [], data.get("plan") or {}
    for label, w in (plan.get("windows") or {}).items():
        used, rem = finite(w.get("used_rp") or 0), finite(w.get("remaining_rp") or 0)
        pct = used / (used + rem) * 100 if used + rem else 0.0
        r = w.get("resets_at")
        rows.append((win(KENARI_WINDOWS[label]) if label in KENARI_WINDOWS else label,
                     pct, iso(r) if r else None, f"Rp{rem:,.0f}"))
    return titled(plan.get("name")), rows


def fetch_kenari(json_path=None):
    """Raw quota JSON: `KENARI_SEAM_JSON` (or `json_path`) wins before any key read.
    Returns the raw payload — `kenari_machine_rows` derives both machine and human shapes."""
    path = json_path or os.environ.get("KENARI_SEAM_JSON")
    if path:
        with open(path) as f:
            return json.load(f)
    key = read_key(KENARI_KEY)
    return get_json("https://kenari.id/v1/account/quota", "authorization", f"Bearer {key}")


def glm_label(unit, number):
    try:
        return win(GLM_UNITS[unit] * int(number))
    except (KeyError, TypeError, ValueError):
        return f"u{unit}x{number}"


def parse_glm(data):
    data = data.get("data") or {}
    return titled(data.get("level")), [
        (glm_label(x.get("unit"), x.get("number")), finite(x.get("percentage", 0)),
         epoch((x.get("nextResetTime") or 0) / 1000), f"{x.get('currentValue')}/{x.get('usage')}")
        for x in data.get("limits") or []]


def fetch_glm():
    key = read_key(GLM_KEY)
    return parse_glm(get_json("https://api.z.ai/api/monitor/usage/quota/limit", "Authorization", key))


def kenari_machine_rows(data):
    """Machine rows: raw ints plus the raw human fields `capacity.sh:40` prints."""
    if not isinstance(data, dict):
        raise QuotaError("kenari quota response is not an object")
    windows = (data.get("plan") or {}).get("windows") if isinstance(data.get("plan") or {}, dict) else None
    if not isinstance(windows, dict) or not windows:
        # `{}` or an API error object carries no quota data: an empty lane must not read as `ok`.
        raise QuotaError("no kenari quota windows in response")
    rows = []
    for key, w in windows.items():
        if not isinstance(w, dict):
            raise QuotaError("kenari quota window is not an object")
        used = int(required_measurement(w.get("used_rp"), "kenari used_rp"))
        rem = int(required_measurement(w.get("remaining_rp"), "kenari remaining_rp"))
        if used + rem == 0:
            raise QuotaError("kenari quota window has zero denominator")
        pct = used / (used + rem) * 100
        raw = w.get("resets_at")
        rows.append({"window": KENARI_MACHINE_WINDOWS.get(key, key), "pct": pct,
                     "remaining_rp": rem,
                     "resets_epoch": checked_epoch(iso(raw).timestamp()) if raw else None,
                     "key": key, "used_rp": used, "resets_raw": raw})
    return rows


def zai_window(unit, number):
    """unit 3 -> `5h`, unit 6 -> `1wk`; anything else stays visible as `u<m>x<n>`."""
    try:
        unit = int(unit)
    except (TypeError, ValueError):
        return f"u{unit}x{number}"
    return ZAI_UNITS.get(unit) or f"u{unit}x{number}"


def required_measurement(value, name="measurement"):
    """Return one required finite provider measurement, never a fabricated zero.

    Machine rows may use a legitimate numeric zero.  Absence, JSON null, booleans and
    non-finite/non-numeric values are instead one lane parse failure (I1).
    """
    if value is None or isinstance(value, bool):
        raise QuotaError(f"{name} is missing")
    try:
        return finite(value)
    except (TypeError, ValueError):
        raise QuotaError(f"{name} is not a finite number")


def _zai_int(value):
    """Integer caller of the shared required-measurement helper."""
    return int(required_measurement(value, "zai window measurement"))


def zai_machine_rows(data):
    """Machine rows plus the raw `level`/`unit`/`percentage` the frozen human format needs.

    An empty payload (`{}`), an API error object, or a window without `currentValue`/`usage` is a
    parse failure: the lane prints `used=- limit=-` and `state=unknown`, never `used=0 limit=0`.
    """
    if not isinstance(data, dict):
        raise QuotaError("zai quota response is not an object")
    body = data.get("data")
    limits = body.get("limits") if isinstance(body, dict) else None
    if not isinstance(limits, list) or not limits:
        raise QuotaError("no zai quota limits in response")
    rows = []
    for x in limits:
        if not isinstance(x, dict):
            raise QuotaError("zai quota limit is not an object")
        resets = x.get("nextResetTime")
        rows.append({"window": zai_window(x.get("unit"), x.get("number")),
                     "used": _zai_int(x.get("currentValue")), "limit": _zai_int(x.get("usage")),
                     "resets_epoch": checked_epoch(resets / 1000)
                     if isinstance(resets, (int, float)) else None,
                     "level": body.get("level"), "unit": x.get("unit"),
                     "percentage": x.get("percentage")})
    return rows


def fetch_zai(json_path=None):
    """`ZAI_QUOTA_JSON` wins before any key read; without it, key then GET."""
    path = os.environ.get("ZAI_QUOTA_JSON") if json_path is None else json_path
    if path:
        with open(path) as f:
            return json.load(f)
    key = read_key(GLM_KEY)
    return get_json("https://api.z.ai/api/monitor/usage/quota/limit", "Authorization", key)


# --- machine mode (capacity.sh --machine) ------------------------------------------------------
# Lane order is fixed so preflight can read key=value pairs positionally. Every value here is a
# raw number or an ISO8601 UTC Z timestamp; the TUI labels (`5hr`, `Rp1,040,198`) never appear.

LANES = ("claude", "chatgpt", "kenari", "zai")
SECTION_LANES = {"claude": "claude", "codex": "chatgpt", "chatgpt": "chatgpt",
                 "kenari": "kenari", "zai": "zai"}


def machine_state(source, resets_epoch, now):
    """Precedence: unknown > expired > stale > ok. `source` is `api`, `rollout`, or None."""
    if source is None:
        return "unknown"
    if resets_epoch is not None and resets_epoch <= now:
        return "expired"
    if source == "rollout":
        return "stale"
    return "ok"


def machine_exit(states):
    """0 when every lane is `ok`; 3 when any lane is not usable for a decision."""
    return 0 if all(s == "ok" for s in states) else 3


def _claude_lines(rows, now, read_at):
    out = []
    for account, account_rows in rows:
        for r in account_rows:
            state = machine_state("api", r.get("resets_epoch"), now)
            out.append((f"lane=claude account={account} window={r['window']} "
                        f"used_pct={r['pct']:.1f} resets={iso_z(r.get('resets_epoch'))} "
                        f"read_at={iso_z(read_at)} source=api state={state}", state))
    return out


def _chatgpt_lines(rows, source, read_at, now):
    out = []
    for r in rows:
        state = machine_state(source, r.get("resets_epoch"), now)
        out.append((f"lane=chatgpt account=- window={r['window']} used_pct={r['pct']:.1f} "
                    f"resets={iso_z(r.get('resets_epoch'))} read_at={iso_z(read_at)} "
                    f"source={source} state={state}", state))
    return out


def _kenari_lines(rows, now, read_at):
    out = []
    for r in rows:
        state = machine_state("api", r.get("resets_epoch"), now)
        out.append((f"lane=kenari account=- window={r['window']} used_pct={r['pct']:.1f} "
                    f"remaining_rp={r['remaining_rp']} resets={iso_z(r.get('resets_epoch'))} "
                    f"read_at={iso_z(read_at)} source=api state={state}", state))
    return out


def _zai_lines(rows, now, read_at):
    out = []
    for r in rows:
        state = machine_state("api", r.get("resets_epoch"), now)
        out.append((f"lane=zai account=- window={r['window']} used={r['used']} "
                    f"limit={r['limit']} resets={iso_z(r.get('resets_epoch'))} "
                    f"read_at={iso_z(read_at)} source=api state={state}", state))
    return out


def _failed_line(lane, reason, account="-"):
    """A failed lane still prints its shape, with `-` for every value it could not read.

    `account` is `a`/`b` for a failed Claude account: a consumer must be able to tie the failure
    to the account it configured, never to a bare `account=-`."""
    window = "5h"
    if lane == "kenari":
        body = f"lane=kenari account=- window={window} used_pct=- remaining_rp=-"
    elif lane == "zai":
        body = f"lane=zai account=- window={window} used=- limit=-"
    else:
        body = f"lane={lane} account={account} window={window} used_pct=-"
    return (f"{body} resets=- read_at=- source=- state=unknown "
            f"reason={reason_token(reason_of(reason))}", "unknown")


def claude_accounts():
    """`[(account, config_dir)]` for every configured account; `None` means "no CLAUDE_CONFIG_DIR"."""
    out = []
    if claude_account_a():
        out.append(("a", None))
    if claude_account_b():
        out.append(("b", "~/.claude-b"))
    return out


def default_fetchers(clock=None, liveness=None):
    """The free paths only. The paid harness/probe is never reachable from here.

    `clock()` stamps each fetch's completion time, so every account and every lane carries its own
    `read_at` instead of one invocation-time value for the whole run. `liveness` is the injected
    R1/R2 check (default `claude_liveness`, looked up at call time); a not-usable account
    contributes no line at all, so `machine_exit` judges the printed lines only (R3).
    """
    clock = clock or datetime_now

    def claude():
        # One failure boundary per configured account: a failed `a` neither skips `b` nor discards
        # its rows, and the failure carries the account name to the output.
        out = []
        for account, config_dir in claude_accounts():
            entry = (liveness or claude_liveness)(account, config_dir, clock=clock)
            if not entry["usable"]:
                continue
            try:
                rows = claude_rows(config_dir)
            except Exception as e:
                out.append((account, e, int(clock())))
            else:
                out.append((account, rows, int(clock())))
        return out

    def chatgpt():
        api_error = None
        try:
            rows = codex_machine_rows(codex_usage_data())
        except Exception as e:
            api_error = e
        else:
            return rows, "api", int(clock())
        try:
            rows, read_at = codex_rollout_machine()
        except Exception as rollout_error:
            # A rollout parse failure (QuotaError) is the more specific provenance; only a
            # generic "no usable rollout" defers to the API failure's own reason.
            if not isinstance(rollout_error, QuotaError) and api_error is not None:
                raise api_error from rollout_error
            raise
        return rows, "rollout", read_at

    def kenari():
        return kenari_machine_rows(fetch_kenari())

    def zai():
        return zai_machine_rows(fetch_zai())

    return {"claude": claude, "chatgpt": chatgpt, "kenari": kenari, "zai": zai}


def datetime_now():
    return time.time()


def _epoch_of(value):
    if value is None:
        return None
    if isinstance(value, (int, float)):
        return int(value)
    return int(value.timestamp())


def machine_lines(sections=None, now=None, fetchers=None, clock=None):
    """Fetch all selected lanes, then render them against one post-fetch judging clock (I2).

    Phase 1 retains each source's acquisition timestamp as ``read_at``.  Phase 2 reads
    ``judged_at`` exactly once after the final fetch, so no earlier account or lane can be
    classified before a later fetch crosses its reset.
    """
    if clock is None:
        clock = (lambda: int(now)) if now is not None else (lambda: int(datetime_now()))
    fetchers = fetchers or default_fetchers(clock=clock)
    lanes = [SECTION_LANES.get(section, section)
             for section in (sections if sections is not None else LANES)]
    fetched = []
    for lane in lanes:
        try:
            value = fetchers[lane]()
        except Exception as e:
            fetched.append((lane, e, None))
        else:
            # Default Claude has per-account completion times; other fetchers acquire here.
            fetched.append((lane, value, int(clock())))

    judged_at = int(clock())
    out = []
    for lane, value, read_at in fetched:
        if isinstance(value, BaseException):
            out.append(_failed_line(lane, value))
            continue
        if lane == "claude":
            for item in value:
                account, account_value = item[0], item[1]
                account_read_at = item[2] if len(item) > 2 and item[2] is not None else read_at
                if isinstance(account_value, BaseException):
                    out.append(_failed_line("claude", account_value, account=account))
                    continue
                try:
                    out.extend(_claude_lines([(account, account_value)], judged_at,
                                             account_read_at))
                except Exception as e:
                    out.append(_failed_line("claude", e, account=account))
        elif lane == "chatgpt":
            try:
                rows, source, lane_read_at = value
                out.extend(_chatgpt_lines(rows, source, lane_read_at, judged_at))
            except Exception as e:
                out.append(_failed_line(lane, e))
        elif lane == "kenari":
            try:
                out.extend(_kenari_lines(value, judged_at, read_at))
            except Exception as e:
                out.append(_failed_line(lane, e))
        elif lane == "zai":
            try:
                out.extend(_zai_lines(value, judged_at, read_at))
            except Exception as e:
                out.append(_failed_line(lane, e))
    return out


def parse_sections(value):
    """Split on commas, strip spaces, drop empty elements; an unknown name is an input error."""
    if value is None:
        return list(LANES)
    parts = [p.strip() for p in value.split(",")]
    parts = [p for p in parts if p]
    if not parts:
        raise ValueError("capacity: CAPACITY_SECTIONS selects no section")
    for p in parts:
        if p not in SECTION_LANES:
            raise ValueError(f"capacity: unknown section: {p}")
    return parts


def main(argv=None):
    """`--machine` prints the machine contract; without it, the frozen human output (exit 0)."""
    argv = sys.argv[1:] if argv is None else argv
    try:
        sections = parse_sections(os.environ.get("CAPACITY_SECTIONS"))
    except ValueError as e:
        print(e, file=sys.stderr)
        return 2
    if "--machine" not in argv:
        for line in human_lines(sections):
            print(line)
        return 0
    lines = machine_lines(sections)
    for line, _ in lines:
        print(line)
    return machine_exit([state for _, state in lines])


# --- human mode: frozen verbatim (spec §6) -----------------------------------------------------
# The human output of capacity.sh is frozen: headings, `glm-*` rows, `resets=-`, and exactly one
# `Z.ai: quota unavailable` line. Only the Z.ai section has an error line; every other section
# prints its heading alone when it fails.

HUMAN_HEADINGS = {"claude": "== Claude (Max/Pro)", "chatgpt": "== ChatGPT (Codex)",
                  "kenari": "== kenari (Studio)", "zai": "== Z.ai GLM Coding Plan"}


def jq_round(x):
    """jq's `round`: half away from zero (`18.5` -> `19`, `-0.5` -> `-1`).

    Python's built-in `round` is ties-to-even, which turned the old jq `18.5` into `18`.
    """
    x = finite(x)
    return int(math.floor(x + 0.5)) if x >= 0 else int(math.ceil(x - 0.5))


def _human_claude(data):
    """Frozen: the API's own window keys and the old jq `round` percent."""
    if not isinstance(data, dict):
        raise QuotaError("claude usage payload is not an object")
    out = []
    for key in ("five_hour", "seven_day", "seven_day_opus", "seven_day_sonnet"):
        w = data.get(key)
        if not isinstance(w, dict) or w.get("utilization") is None:
            continue
        resets = w.get("resets_at")
        epoch = checked_epoch(int(iso(resets).timestamp())) if resets else None
        out.append(f"{key} used={jq_round(w['utilization'])}% resets={iso_z(epoch)}")
    return out


def _num(x):
    """The old Codex renderer was Python: it printed the JSON number as it was (`50.0` stayed `50.0`)."""
    finite(x)  # still reject NaN/inf, exactly like the old renderer's float conversion
    return str(x)


def _human_chatgpt(rate_limits):
    """Frozen: literal `5h`/`week` labels, raw percent text, local naive minutes, raw plan string."""
    if not isinstance(rate_limits, dict):
        raise QuotaError("codex rollout payload is not an object")
    out = []
    for key, label in (("primary", "5h"), ("secondary", "week")):
        w = rate_limits.get(key)
        if not isinstance(w, dict):
            continue
        # A null or out-of-range `resets_at` is a payload failure, never a formatter crash.
        resets_at = checked_epoch(w.get("resets_at"))
        if resets_at is None:
            raise QuotaError("codex rollout window has no reset")
        resets = dt.datetime.fromtimestamp(resets_at).strftime("%Y-%m-%dT%H:%M")
        out.append(f"{label} used={_num(w['used_percent'])}% resets={resets}")
    if out:
        out[-1] = f"{out[-1]} plan={rate_limits.get('plan_type')}"
    return out


def _human_kenari(rows):
    """Frozen: raw key, raw rupiah integers, raw reset string (`null` stays `null`)."""
    return [f"{r['key']} used=Rp{r['used_rp']} remaining=Rp{r['remaining_rp']} "
            f"resets={'null' if r['resets_raw'] is None else r['resets_raw']}" for r in rows]


def _human_zai(rows):
    return [f"{r['level']} unit={r['unit']} used={r['used']}/{r['limit']} "
            f"({r['percentage']}%) resets={iso_z(r.get('resets_epoch'))}" for r in rows]


def human_lines(sections=None, fetchers=None):
    """The frozen human output; a failed section prints its heading and nothing else."""
    fetchers = fetchers or human_fetchers()
    out = []
    for section in (sections if sections is not None else list(HUMAN_HEADINGS)):
        lane = SECTION_LANES.get(section, section)
        out.append(HUMAN_HEADINGS[lane])
        try:
            # Fetch, parse and render are all inside this boundary: a bad payload in one lane must
            # not suppress the headings and rows of the lanes after it, and must not escape as a
            # traceback (human mode exits 0 on a lane failure; spec §6).
            value = fetchers[lane]()
            if lane == "claude":
                out.extend(_human_claude(value))
            elif lane == "chatgpt":
                out.extend(_human_chatgpt(value))
            elif lane == "kenari":
                out.extend(_human_kenari(value))
            else:
                out.extend(_human_zai(value))
        except Exception:
            if lane == "zai":
                out.append("Z.ai: quota unavailable")
            continue
    return out


TUI_TO_MACHINE = {"5hr": "5h", "1wk": "1wk", "1mo": "1mo"}


def codex_rollout_machine():
    """Validated fallback rows from the newest usable rollout, plus its mtime.

    This deliberately does not call the human `parse_codex`/`codex_rows` path: that path retains
    its frozen legacy `get("used_percent", 0)` behavior, while machine measurements must pass the
    shared I1 gate.
    """
    pattern = os.path.expanduser("~/.codex/sessions/*/*/*/rollout-*.jsonl")
    parse_error = None
    for f in sorted(glob.glob(pattern), key=mtime, reverse=True)[:20]:
        try:
            last = None
            with open(f, errors="ignore") as fh:
                for line in fh:
                    if '"rate_limits"' not in line:
                        continue
                    try:
                        candidate = json.loads(line)["payload"]["rate_limits"]
                    except (KeyError, TypeError, ValueError):
                        continue
                    # Absent `primary` = not a rate-limits record; a PRESENT but unusable
                    # `primary` is the reported measurement, so the file fails validation
                    # instead of being silently skipped (I1 / required change 6).
                    if isinstance(candidate, dict) and "primary" in candidate:
                        last = candidate
            if not last:
                raise RuntimeError("no rate_limits in rollout")
            out = []
            for key, minutes in (("primary", 300), ("secondary", 10080)):
                if key not in last:
                    continue
                window_data = last[key]
                if not isinstance(window_data, dict):
                    raise QuotaError("rollout window is not an object")
                # Legacy machine identity: an explicit null/zero duration still takes the
                # canonical primary/secondary default (spec §5 window identity).
                window_minutes = window_data.get("window_minutes") or minutes
                out.append({"window": win_machine(window_minutes) or win(window_minutes),
                            "pct": required_measurement(window_data.get("used_percent"),
                                                        "rollout used_percent"),
                            "resets_epoch": checked_epoch(window_data.get("resets_at"))
                            if window_data.get("resets_at") is not None else None,
                            "plan": titled(last.get("plan_type"))})
            if not out:
                raise RuntimeError("no rate_limits in rollout")
        except QuotaError as e:
            parse_error = e
            continue
        except (OSError, RuntimeError, ValueError, TypeError):
            continue
        return out, int(mtime(f))
    if parse_error is not None:
        raise parse_error
    raise RuntimeError("no codex rollout with rate_limits")


def codex_rollout_raw():
    """The newest rollout's raw `rate_limits` object, for the frozen human text only."""
    pattern = os.path.expanduser("~/.codex/sessions/*/*/*/rollout-*.jsonl")
    for f in sorted(glob.glob(pattern), key=mtime, reverse=True)[:20]:
        last = None
        try:
            with open(f, errors="ignore") as fh:
                for line in fh:
                    if '"rate_limits"' not in line:
                        continue
                    try:
                        r = json.loads(line)["payload"]["rate_limits"]
                    except Exception:
                        continue
                    if r and r.get("primary"):
                        last = r
        except OSError:
            continue
        if last:
            return last
    raise RuntimeError("no codex rollout with rate_limits")


def human_fetchers():
    def claude():
        # frozen shape: the account the old script probed, one API payload
        return claude_usage_data()

    def chatgpt():
        # frozen shape: the raw `used_percent`/`plan_type` text the jq version printed
        return codex_rollout_raw()

    def kenari():
        return kenari_machine_rows(fetch_kenari())

    def zai():
        return zai_machine_rows(fetch_zai())

    return {"claude": claude, "chatgpt": chatgpt, "kenari": kenari, "zai": zai}


if __name__ == "__main__":
    sys.exit(main())
