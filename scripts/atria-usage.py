#!/usr/bin/env python3
"""Atria token usage per API key, counted from client logs and OmniRoute.

Maps each key to its line number in ~/VSCode/omniroute/misc/atria.txt by comparing
SHA-256 fingerprints. Keys never leave the machine they are stored on and are never printed.

Sources:
  - Codex (Mac): ~/.codex/sessions, model_provider "atria" = direct key (~/Backups/omniroute/keys/atria.key)
  - OpenCode (Mac, VPS): session_message, providerID "atria" = that machine's ~/.config/opencode/atria.key
  - Claude Code (Mac): ~/.claude/projects transcripts, Atria models = claude-atria's key
    (~/Backups/omniroute/keys/atria-claude.key)
  - OmniRoute (VPS): usage_history per connection (Atria 1..5) = atria.txt lines 4-8 (user-confirmed)
  - Codex/OpenCode traffic via OmniRoute older than OmniRoute's first usage_history row: charged to key 5

Counts are client/gateway side only. Usage by other people on a shared key is not visible here.
Corrupt log lines, rows and files are skipped, so one bad record never hides the other keys.
Usage: python3 atria-usage.py [-v]   (default: total per key; -v/--verbose adds per-source rows)
"""
import glob, hashlib, json, os, re, sqlite3, subprocess, sys
from collections import defaultdict
from datetime import datetime

HOME = os.path.expanduser("~")
KEYLIST = f"{HOME}/VSCode/omniroute/misc/atria-keys.jsonl"  # JSONL: {n,file_line,slot,sha16,key}
KEYLIST_TXT = f"{HOME}/VSCode/omniroute/misc/atria.txt"  # legacy fallback bila jsonl hilang
MAC_DIRECT_KEY = f"{HOME}/Backups/omniroute/keys/atria.key"
MAC_CLAUDE_KEY = f"{HOME}/Backups/omniroute/keys/atria-claude.key"
MAC_OPENCODE_DB = f"{HOME}/.local/share/opencode/opencode.db"
SSH = ["ssh", "-i", f"{HOME}/.ssh/oci_free_vps", "-o", "ConnectTimeout=10", "ubuntu@168.110.192.238"]
OMNI_DB = "/var/lib/docker/volumes/omniroute-data/_data/storage.sqlite"
QUOTA = 100_000_000
SLOT_LIMIT = 28  # dashboard lane stays tidy; longer slot names are cut with "…"
# OmniRoute stores api_key encrypted and the container's CLI cannot decrypt it (no tsx), so
# connections are labelled by name. User-confirmed: 'Atria N' = key N = atria.txt line N+3.
OMNI_KEY = {f"Atria {n}": n for n in range(1, 6)}
OC_SQL = ("SELECT json_extract(data,'$.model.providerID'), json_extract(data,'$.time.created'), "
          "json_extract(data,'$.tokens') FROM session_message WHERE type='assistant' "
          "AND json_extract(data,'$.model.id') LIKE '%tria%'")


def sha(s):
    return hashlib.sha256(s.strip().encode()).hexdigest()


def iso_ms(ts):
    return int(datetime.fromisoformat(ts.replace("Z", "+00:00")).timestamp() * 1000)


_SLOT_OF = {}  # diisi main() dari jsonl; omni_label resolve slot bila ada.


def omni_label(n, slot_of=None):
    # Label gaya lama dipertahankan (kompat output historis); slot jsonl
    # ditampilkan sebagai prefix oleh pemanggil (omni_connections).
    return f"key {n} (line {n + 3})"


def omni_slot(n):
    return _SLOT_OF.get(n)


def key_lines(text):
    """key fingerprint -> "key N (line L)", N counting keys only (line 4 = key 1)."""
    line_of = {}
    # split on LF only, so numbers match grep -n / editors (the file has stray CRs)
    for n, line in enumerate(text.split("\n"), 1):
        if line.startswith("atr_"):
            line_of[sha(line.split()[0])] = f"key {len(line_of) + 1} (line {n})"
    return line_of


def key_lines_jsonl(path):
    """KEYLIST jsonl -> (fingerprint->label, nomor->slot)."""
    line_of, slot_of = {}, {}
    with open(path) as f:
        for raw in f:
            raw = raw.strip()
            if not raw:
                continue
            r = json.loads(raw)
            slot = r.get("slot") or f"bebas-key-{r['n']}"
            slot_of[r["n"]] = slot
            line_of[sha(r["key"])] = f"key {r['n']} (line {r['file_line']})"
    return line_of, slot_of


def label(line_of, fp):
    return line_of.get(fp, "key not in atria.txt")


def codex_file(lines, direct_lbl, add, via_omni):
    """One Codex rollout. total_token_usage is cumulative; deltas are robust to repeated events."""
    provider, model, prev = None, "", (0, 0)
    for line in lines:
        try:
            e = json.loads(line)
            p = e.get("payload") or {}
            if e.get("type") == "session_meta":
                provider = p.get("model_provider")
                continue
            if e.get("type") == "turn_context":
                model = p.get("model") or ""
                continue
            if not (p.get("type") == "token_count" and p.get("info") and "tria" in model.lower()):
                continue
            t = p["info"]["total_token_usage"]
            cur = (int(t["input_tokens"]), int(t["output_tokens"]))
            ts = iso_ms(e["timestamp"]) if provider == "omniroute" else 0
        except (ValueError, TypeError, KeyError, AttributeError):
            continue  # corrupt or truncated line: skip it, keep the rest of the file
        di, do = cur[0] - prev[0], cur[1] - prev[1]
        prev = cur
        if di < 0 or do < 0:  # counter reset (new thread in same file)
            di, do = cur
        if provider == "atria":
            add(f"{direct_lbl} (Codex direct)", di, do)
        elif provider == "omniroute":
            via_omni.append((ts, di, do, "Codex omni"))


def claude_file(lines, seen):
    """One Claude Code transcript into seen: message id -> (input incl. cache, output).
    Claude Code writes one line per content block, and resumed sessions copy earlier messages into
    the new file, so counting by message id keeps each response once. Copies can differ (a streamed
    line can carry a partial count), so each field keeps its maximum: the result does not depend on
    file or line order."""
    for line in lines:
        if "tria" not in line:
            continue
        try:
            m = json.loads(line).get("message") or {}
            if "tria" not in str(m.get("model", "")).lower():
                continue
            u = m["usage"]
            i = int(u.get("input_tokens") or 0) + int(u.get("cache_creation_input_tokens") or 0) \
                + int(u.get("cache_read_input_tokens") or 0)
            o = int(u.get("output_tokens") or 0)
            pi, po = seen.get(m["id"], (0, 0))
            seen[m["id"]] = (max(pi, i), max(po, o))
        except (ValueError, TypeError, KeyError, AttributeError):
            continue


def claude_source(key_path, paths, line_of, add):
    """Claude Code transcripts, charged to the key in key_path. The source is optional: a missing or
    unreadable key or transcript skips it and never stops the report."""
    try:
        with open(key_path) as f:
            lbl = label(line_of, sha(f.read()))
    except OSError:
        return
    seen = {}
    for path in paths:
        try:
            with open(path, errors="replace") as f:
                claude_file(f, seen)
        except OSError:
            continue
    for i, o in seen.values():
        add(f"{lbl} (Claude Code direct)", i, o)


def opencode_rows(rows, direct_lbl, where, add, via_omni):
    """AI SDK counts: input excludes cache, output excludes reasoning."""
    for row in rows:
        try:
            prov, ms, tok = row
            if not tok:
                continue
            if prov == "omniroute":
                ms = int(ms)  # compared with OmniRoute's log start; a bad timestamp skips the row
            t = json.loads(tok)
            cache = t.get("cache") or {}
            i = int(t.get("input", 0)) + int(cache.get("read", 0)) + int(cache.get("write", 0))
            o = int(t.get("output", 0)) + int(t.get("reasoning", 0))
        except (ValueError, TypeError, AttributeError):
            continue
        if prov == "atria":
            add(f"{direct_lbl} (OpenCode {where} direct)", i, o)
        elif prov == "omniroute":
            via_omni.append((ms, i, o, f"OpenCode {where} omni"))


def omni_connections(text):
    """'id<TAB>name' lines -> connection id -> label."""
    labels = {}
    for line in text.splitlines():
        cid, _, name = line.partition("\t")
        if cid:
            key = omni_label(OMNI_KEY[name]) if name in OMNI_KEY else "key unknown"
            slot = omni_slot(OMNI_KEY[name]) if name in OMNI_KEY else None
            labels[cid] = f"{key} (OmniRoute '{name}'){f' [{slot}]' if slot else ''}"
    return labels


def omni_history(hist, conn_label, add):
    """Add usage_history sums; return the first logged ms (inf when there is none)."""
    log_start = float("inf")
    for h in hist:
        try:
            first = iso_ms(h["first"])
            i, o = int(h.get("i") or 0), int(h.get("o") or 0)
        except (ValueError, TypeError, KeyError, AttributeError):
            continue
        log_start = min(log_start, first)
        add(conn_label.get(h.get("c"), f"unknown connection {h.get('c')}"), i, o)
    return log_start


def charge_before_log(via_omni, log_start, add):
    # Traffic through OmniRoute before its log starts is not in usage_history. Charged to key 5:
    # 'Atria 5' has OmniRoute priority 1 and took almost every logged request (user decision).
    for ms, i, o, src in via_omni:
        if ms < log_start:
            add(f"{omni_label(5)} ({src}, before OmniRoute log start)", i, o)


def report(usage, verbose):
    """Report lines: total per key; with verbose, one row per source first."""
    out = []
    if verbose:
        out.append(f"{'source':<80}{'input':>13}{'output':>11}{'total':>13}")
    per_key = defaultdict(int)
    for lbl, (i, o) in sorted(usage.items()):
        if verbose:
            out.append(f"{lbl:<80}{i:>13,}{o:>11,}{i + o:>13,}")
        per_key[lbl.split(" (OmniRoute")[0].split(" (Codex")[0].split(" (OpenCode")[0].split(" (Claude Code")[0]] += i + o
    if verbose:
        out.append("")
    for k, t in sorted(per_key.items()):
        pct = f"{t / QUOTA:.2%} of 100M" if k.startswith("key ") and "not in" not in k and "unknown" not in k else ""
        slot = ""
        m = re.match(r"key (\d+) \(line \d+\)$", k)
        if m:
            name = _SLOT_OF.get(int(m[1]))
            # "bebas-key-N" is only a placeholder for an unnamed key: never shown
            if name and not name.startswith("bebas-key-"):
                if len(name) > SLOT_LIMIT:
                    name = name[:SLOT_LIMIT - 1] + "…"
                slot = f" [{name}]"
        out.append(f"{k + slot:<30}{t:>15,}  {pct}")
    return out


def ssh(cmd):
    return subprocess.run(SSH + [cmd], capture_output=True, text=True, check=True, timeout=45).stdout


def warn(msg):
    print(f"atria-usage: warning: {msg}", file=sys.stderr)


def main():
    try:
        line_of, slot_of = key_lines_jsonl(KEYLIST)
        global _SLOT_OF
        _SLOT_OF = slot_of
    except (OSError, ValueError):
        slot_of = {}
        with open(KEYLIST_TXT, "rb") as f:
            line_of = key_lines(f.read().decode(errors="replace"))
    usage = defaultdict(lambda: [0, 0])  # label -> [input incl. cache, output incl. reasoning]
    via_omni = []  # (ms, input, output, source) for traffic sent through OmniRoute

    def add(lbl, i, o):
        usage[lbl][0] += i
        usage[lbl][1] += o

    with open(MAC_DIRECT_KEY) as f:
        mac_direct = label(line_of, sha(f.read()))
    for path in glob.glob(f"{HOME}/.codex/sessions/**/*.jsonl", recursive=True):
        try:
            with open(path, errors="replace") as f:
                codex_file(f, mac_direct, add, via_omni)
        except OSError:
            continue

    claude_source(MAC_CLAUDE_KEY, glob.glob(f"{HOME}/.claude/projects/**/*.jsonl", recursive=True), line_of, add)

    if os.path.exists(MAC_OPENCODE_DB):
        con = sqlite3.connect(f"file:{MAC_OPENCODE_DB}?mode=ro", uri=True)
        try:
            opencode_rows(con.execute(OC_SQL).fetchall(), mac_direct, "Mac", add, via_omni)
        finally:
            con.close()

    try:
        vps_direct = label(line_of, ssh("cat ~/.config/opencode/atria.key | tr -d '\\n\\r ' | sha256sum | cut -c1-64").strip())
        vps_rows = ssh(f"sqlite3 -readonly -json ~/.local/share/opencode/opencode.db \"{OC_SQL}\"").strip()
        opencode_rows([tuple(r.values()) for r in json.loads(vps_rows or "[]")], vps_direct, "VPS", add, via_omni)
    except Exception as e:
        warn(f"skipping VPS OpenCode source: {' '.join(str(e).split())[:120]}")

    try:
        conn_label = omni_connections(ssh(
            f"sudo -n sqlite3 -readonly -separator '\t' {OMNI_DB} \"SELECT id, name FROM provider_connections "
            f"WHERE name LIKE 'Atria%'\""))
        for lbl in conn_label.values():
            add(lbl, 0, 0)  # list idle connections too
        hist = json.loads(ssh(
            f"sudo -n sqlite3 -readonly -json {OMNI_DB} \"SELECT connection_id c, min(timestamp) first, "
            f"sum(tokens_input) i, sum(tokens_output) o FROM usage_history WHERE model LIKE '%tria%' GROUP BY 1\""
        ) or "[]")
        log_start = omni_history(hist, conn_label, add)
    except Exception as e:
        warn(f"skipping OmniRoute gateway source: {' '.join(str(e).split())[:120]}")
        log_start = float("inf")
    charge_before_log(via_omni, log_start, add)

    print("\n".join(report(usage, bool({"-v", "--verbose"} & set(sys.argv[1:])))))


if __name__ == "__main__":
    main()
