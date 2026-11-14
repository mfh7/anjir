"""PR1 (docs/specs/2026-09-30-anjir-pr1-design.md): `anjir refresh`, the pm session's one-command refresh.

`background_jobs` reads the caller's transcript for the background work the session started. `refresh_main` checks
the caller and those jobs, writes the handoff, offers the pm seat and starts `anjir refresh-relay` in a detached
tmux window. `relay_main` is that window's process: it ends the old session in its own pane, starts the successor
there and waits for accept. Collaborators are module aliases read at call time; this module never imports the
facade or `anjirlib.api`.
"""
import json
import os
import re
import shutil
import subprocess
import sys
import time
from datetime import datetime, timezone

from anjirlib.core.errors import AnjirError
from anjirlib.core.seat_names import canonical as canonical_seat
import anjirlib.core.account_guard as account_guard
import anjirlib.core.seat_names as seat_names
import anjirlib.core.adapters as adapters_module
import anjirlib.core.config as config
import anjirlib.core.context as context
import anjirlib.core.db as db
import anjirlib.core.handoffs as handoffs
import anjirlib.core.handover as handover
import anjirlib.core.paths as paths
import anjirlib.core.seat_sandbox as seat_sandbox
import anjirlib.core.sessions as sessions

BOUNDARY_HOOKS = ("SessionStart:startup", "SessionStart:resume")  # spec §4.2 rule 1; spike S1 variant A
IDLE_LIMIT, GONE_LIMIT, ACCEPT_LIMIT = 120, 60, 300  # spec R7 (seconds)
# PI-N1 §5 (Task 9): the Pi relay's own bounds. The Claude relay keeps ACCEPT_LIMIT = 300 above.
PI_ACCEPT_LIMIT, PI_NOTICE_LIMIT, PI_IDLE_LIMIT, PI_GONE_LIMIT = 120, 120, 120, 60
PI_RELAY_COMMAND, PI_WINDOW = "pi-refresh-relay", "pi-relay"
RELAY_POLL, GONE_SETTLE = 1, 2  # spec §4.3 (seconds)
WAIT_MAX = 540  # spec R1 (seconds)
WAIT_POLL = 2  # spec R4 (seconds)
MANUAL_PATH = "manual path: anjir wrap, anjir handover --seat project-manager, then pm-relay by hand"
_OUTPUT_RE = re.compile(r"Output is being written to: (\S+?)\.?(\s|$)")
_BLOCK_RE = re.compile(r"<task-notification>(.*?)</task-notification>", re.S)


def _read_records(path):
    """(records, None) or (None, reason). A non-JSON line is unreadable unless it is the last line and has no
    newline (a record the harness is still writing); a JSON value that is not an object is skipped."""
    try:
        with open(path, encoding="utf-8", errors="replace") as f:
            lines = f.read().split("\n")
    except FileNotFoundError:
        return None, "transcript not found"
    except OSError:
        return None, "transcript unreadable"
    records = []
    for i, line in enumerate(lines):
        if not line.strip():
            continue
        try:
            obj = json.loads(line)
        except ValueError:
            if i == len(lines) - 1:
                continue
            return None, "transcript unreadable"
        if isinstance(obj, dict):
            records.append(obj)
    return records, None


def _tag(block, name):
    m = re.search(f"<{name}>(.*?)</{name}>", block, re.S)
    return m.group(1).strip() if m else None


def _texts(content):
    """The strings of a tool_result `content`: the string itself, or the `text` of each item of a list."""
    if isinstance(content, str):
        return [content]
    if isinstance(content, list):
        return [x["text"] for x in content if isinstance(x, dict) and isinstance(x.get("text"), str)]
    return []


def _result_log(rec):
    """The output path from the first tool_result text that has an `Output is being written to:` line."""
    message = rec.get("message")
    content = message.get("content") if isinstance(message, dict) else None
    for item in content if isinstance(content, list) else []:
        if isinstance(item, dict) and item.get("type") == "tool_result":
            for text in _texts(item.get("content")):
                m = _OUTPUT_RE.search(text)
                if m:
                    return m.group(1)
    return None


def _start(rec):
    """(id, kind, log or None) when `rec` starts a background job (spec §4.2 rule 3), else None."""
    result = rec.get("toolUseResult") if rec.get("type") == "user" else None
    if not isinstance(result, dict):
        return None
    if isinstance(result.get("backgroundTaskId"), str):
        return result["backgroundTaskId"], "bash", _result_log(rec)
    if isinstance(result.get("taskId"), str) and "timeoutMs" in result:
        return result["taskId"], "monitor", None
    if (result.get("isAsync") is True and result.get("status") == "async_launched"
            and isinstance(result.get("agentId"), str)):
        out = result.get("outputFile")
        return result["agentId"], "agent", out if isinstance(out, str) else None
    return None


def _notice_ends(rec):
    """[(id, end)] from the task-notification blocks of the two carriers (spec §4.2 rule 4): the `content` of a
    queue-operation record and the `prompt` of a queued_command attachment."""
    text = None
    if rec.get("type") == "queue-operation":
        text = rec.get("content")
    elif rec.get("type") == "attachment" and isinstance(rec.get("attachment"), dict) \
            and rec["attachment"].get("type") == "queued_command":
        text = rec["attachment"].get("prompt")
    ends = []
    for block in _BLOCK_RE.findall(text) if isinstance(text, str) else []:
        task_id, status, event = _tag(block, "task-id"), _tag(block, "status"), _tag(block, "event")
        if not task_id:
            continue
        if status is not None:
            ends.append((task_id, status))
        elif event is not None and event.startswith("[Monitor expired"):
            ends.append((task_id, "expired"))
    return ends


def _stop_end(rec):
    """The task id of a successful TaskStop result (spec §4.2 rule 4), else None."""
    result = rec.get("toolUseResult") if rec.get("type") == "user" else None
    if (isinstance(result, dict) and isinstance(result.get("task_id"), str) and "task_type" in result
            and isinstance(result.get("message"), str)
            and result["message"].startswith("Successfully stopped task")):
        return result["task_id"]
    return None


def _derived_log(native_id, cwd, job_id):
    # PX8 §5: the shared public encoder on the resolved cwd (write-list expansion uses the same value).
    return f"/private/tmp/claude-{os.getuid()}/{context.encode_cwd(os.path.realpath(cwd))}/{native_id}/tasks/{job_id}.output"


def background_jobs(path, native_id, cwd):
    """Every background job this session started, in start order (spec R3, §4.2). Returns `(jobs, None)` or
    `(None, reason)`; a job is a dict `{id, kind, started, log, end}` and is active while `end is None`."""
    records, reason = _read_records(path)
    if records is None:
        return None, reason
    first = 0
    for i, rec in enumerate(records):
        att = rec.get("attachment")
        if (rec.get("type") == "attachment" and isinstance(att, dict) and att.get("hookEvent") == "SessionStart"
                and att.get("hookName") in BOUNDARY_HOOKS):
            first = i + 1
    jobs = {}
    for rec in records[first:]:
        if rec.get("isSidechain") is True:
            continue
        started = _start(rec)
        if started and started[0] not in jobs:
            job_id, kind, log = started
            jobs[job_id] = {"id": job_id, "kind": kind, "started": rec.get("timestamp") or "-",
                            "log": log or _derived_log(native_id, cwd, job_id), "end": None}
        ends = _notice_ends(rec)
        stopped = _stop_end(rec)
        if stopped:
            ends.append((stopped, "stopped"))
        for job_id, end in ends:
            if job_id in jobs and jobs[job_id]["end"] is None:
                jobs[job_id]["end"] = end
    return list(jobs.values()), None


def resolve_tmux():
    """PI-N1 R7 (spec §5): the one call-time tmux resolver of the refresh path, and the only place a tmux
    executable is chosen. Absolute existing executables only, in this order: the C4 literal `handoffs.TMUX_BIN`
    (so the Mac keeps `/opt/homebrew/bin/tmux` whatever PATH says), the absolute result of
    `shutil.which("tmux")`, then `/usr/local/bin/tmux` and `/usr/bin/tmux`. `None` when no candidate exists.
    Never raises, never caches: the lookup happens at every call, and the result is run as an argv list."""
    try:
        found = shutil.which("tmux")
    except OSError:
        found = None
    for candidate in (handoffs.TMUX_BIN, found, "/usr/local/bin/tmux", "/usr/bin/tmux"):
        if not candidate or not os.path.isabs(candidate):  # a relative PATH entry is never a resolved executable
            continue
        try:
            if os.path.isfile(candidate) and os.access(candidate, os.X_OK):
                return candidate
        except OSError:
            continue
    return None

def _keys(run, socket, pane, text):
    """Type TEXT into PANE, then Enter as a separate call (spec §4.3). 0 on success, else the failing return code
    (-1 when no tmux resolves, or when tmux cannot run or times out)."""
    tmux = resolve_tmux()
    if tmux is None:  # R7: no tmux -> no argv, no run
        return -1
    for args in (("-l", text), ("Enter",)):
        try:
            result = run([tmux, "-S", socket, "send-keys", "-t", pane, *args],
                         capture_output=True, text=True, timeout=5)
        except (OSError, subprocess.TimeoutExpired):
            return -1
        if result.returncode:
            return result.returncode
    return 0


def relay_main(conn, offer_id, pane, socket, *, adapters=None, run=subprocess.run, sleep=time.sleep,
               clock=time.monotonic, log_path=None, launch_command=None):
    """The relay of spec §4.3: end the sender's session in PANE, type the successor's launch command, wait for
    accept. One log line and one `refresh_relay` event per step. Returns 0 only when the offer is accepted; every
    failure leaves the offer as it is and returns 1. PX5 R5: an optional launcher command replaces the literal
    `claude` in the typed launch command; absent/empty keeps literal `claude`."""
    claude = (adapters or adapters_module.ADAPTERS)["claude"]
    log_path = log_path or os.path.join(os.path.dirname(os.path.abspath(db.db_path())), f"relay-{offer_id}.log")

    def note(step, result, text):
        stamp = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        try:
            with open(log_path, "a", encoding="utf-8") as f:
                f.write(f"{stamp} {step} {text}\n")
        except OSError:
            pass
        db._try_event(conn, "refresh_relay", offer=offer_id, step=step, result=result)

    def fail(step, text):
        note(step, "failed", text)
        return 1

    note("start", "ok", f"relay for offer {offer_id} on pane {pane}")
    offer = conn.execute("SELECT * FROM handovers WHERE id=?", (offer_id,)).fetchone()
    if offer is None or offer["state"] != "open":
        return fail("offer", f"offer {offer_id} is {offer['state'] if offer else 'missing'}; nothing to do")
    sender = sessions.session_by_native(conn, offer["from_harness"], offer["from_native"])
    if sender is None:
        return fail("offer", f"sender session of offer {offer_id} not found; /exit not sent; "
                             f"offer {offer_id} left open")
    # ROSTER R2: the typed launch command and prompt name the canonical seat, whatever spelling an older
    # build stored the offer's address under.
    launch = handover._offer_launch(offer_id, canonical_seat(offer["seat"].rsplit("@", 1)[0]), offer["file"],
                                    offer["model"], offer["permission_mode"], False,
                                    launch_command=launch_command or "claude")
    note("offer", "ok", f"offer {offer_id} open; sender {sender['name']}")
    end = clock() + IDLE_LIMIT
    while claude.is_mid_turn(sender) is not False:
        if clock() >= end:
            return fail("idle", f"sender still busy after {IDLE_LIMIT} s; /exit not sent; offer {offer_id} left open")
        sleep(RELAY_POLL)
    again = conn.execute("SELECT state FROM handovers WHERE id=?", (offer_id,)).fetchone()
    if again is None or again["state"] != "open":
        return fail("idle", f"offer {offer_id} is {again['state'] if again else 'missing'}; /exit not sent")
    note("idle", "ok", "sender turn ended")
    code = _keys(run, socket, pane, "/exit")
    if code:
        return fail("exit", f"send-keys failed ({code}); offer {offer_id} left open")
    note("exit", "ok", "/exit sent")
    end = clock() + GONE_LIMIT
    while claude.is_alive(sender) is not False:
        if clock() >= end:
            return fail("gone", f"sender still alive {GONE_LIMIT} s after /exit; successor not started; "
                                f"offer {offer_id} left open; if the session exits later, type in pane {pane}: {launch}")
        sleep(RELAY_POLL)
    sleep(GONE_SETTLE)
    note("gone", "ok", "sender gone")
    code = _keys(run, socket, pane, launch)
    if code:
        return fail("launch", f"send-keys failed ({code}); offer {offer_id} left open")
    note("launch", "ok", "successor launch command typed")
    end = clock() + ACCEPT_LIMIT
    while True:
        row = conn.execute("SELECT state, accepted_by FROM handovers WHERE id=?", (offer_id,)).fetchone()
        if row["state"] == "accepted":
            note("accept", "ok", f"handover accepted by {row['accepted_by']}")
            return 0
        if row["state"] == "cancelled":
            return fail("accept", f"offer {offer_id} cancelled")
        if clock() >= end:
            return fail("accept", f"not accepted after {ACCEPT_LIMIT} s; offer {offer_id} left open")
        sleep(RELAY_POLL)


def _refusal(active, waited):
    """The exit 3 block of spec §4.1; `waited` is the --wait value that ran out, or None."""
    head = (f"refresh: refused: {len(active)} background job(s) still running after --wait {waited} s"
            if waited is not None else
            f"refresh: refused: {len(active)} background job(s) still running; wait for them or rerun with --wait")
    return ([head]
            + [f"job {j['id']} kind={j['kind']} started={j['started']} log={j['log']}" for j in active]
            + [f"refresh: if a listed job has already ended, use the {MANUAL_PATH}"])


def _jobs(me, path):
    jobs, reason = background_jobs(path, me["native_id"], me["cwd"])
    if jobs is None:
        raise AnjirError(f"refresh: cannot check background jobs: {reason}; {MANUAL_PATH}", 2)
    return jobs


def _model(me, given):
    """Spec §4.1 "Model": --model, else the last assistant model in the transcript, else the session row's."""
    if given:
        return given
    try:
        found = adapters_module.Claude.current_model(me)
    except Exception:
        found = None
    return found or me["last_model"]


def _start_relay(env, entry, offer_id, launch_command, run, *, relay_command="refresh-relay", cwd=None,
                 extra_env=()):
    """Start the named relay in a detached tmux window (spec R6). PX5 R5: a non-empty launcher command is
    passed as `--launch-command`; absent/empty values add no argument. None on success, else the reason
    (`tmux not found` when the resolver finds no tmux, before any argv is built). PI-N1 §5 (Task 9):
    `relay_command='pi-refresh-relay'` opens the Pi relay window in CWD with the explicit ENV pairs, appends
    the resolved `--tmux-bin`, and never forwards `CLAUDE_HOME` nor reads `paths.integration` (D-10)."""
    tmux = resolve_tmux()
    if tmux is None:  # R7: refuse with the named reason before any argv construction or run
        return "tmux not found"
    sock = env["TMUX"].split(",")[0]
    if relay_command == PI_RELAY_COMMAND:  # PI-N1 §5: the Pi relay window, apart from the sender process
        argv = [tmux, "-S", sock, "new-window", "-d", "-n", PI_WINDOW]
        if cwd:
            argv += ["-c", cwd]
        argv += ["-e", f"ANJIR_DB={os.path.abspath(db.db_path())}"]
        for name, value in extra_env:
            argv += ["-e", f"{name}={value}"]
        argv += [sys.executable, os.path.abspath(entry), relay_command, "--offer", offer_id,
                 "--pane", env["TMUX_PANE"], "--tmux-socket", sock, "--tmux-bin", tmux]
        if launch_command:
            argv += ["--launch-command", launch_command]
        try:
            result = run(argv, capture_output=True, text=True, timeout=5)
        except (OSError, subprocess.TimeoutExpired) as e:
            return f"{type(e).__name__}: {e}"
        return f"tmux exit {result.returncode}" if result.returncode else None
    argv = [tmux, "-S", sock, "new-window", "-d", "-n", "pm-relay",
            "-e", f"ANJIR_DB={os.path.abspath(db.db_path())}"]
    if env.get("CLAUDE_HOME"):
        argv += ["-e", f"CLAUDE_HOME={env['CLAUDE_HOME']}"]
    else:  # SO2a §3.1: forward the resolved (bootstrap-aware) Claude home across the relay's env boundary
        argv += ["-e", f"CLAUDE_HOME={paths.integration('claude_home', env=env)}"]
    argv += [sys.executable, os.path.abspath(entry), "refresh-relay", "--offer", offer_id,
             "--pane", env["TMUX_PANE"], "--tmux-socket", sock]
    if launch_command:
        argv += ["--launch-command", launch_command]
    try:
        result = run(argv, capture_output=True, text=True, timeout=5)
    except (OSError, subprocess.TimeoutExpired) as e:
        return f"{type(e).__name__}: {e}"
    return f"tmux exit {result.returncode}" if result.returncode else None


def refresh_main(conn, env, *, title, file, model, permission_mode, wait, entry, stdin,
                 run=subprocess.run, sleep=time.sleep, clock=time.monotonic):
    """`anjir refresh` (spec §4.1). Returns `(rc, lines)`: 0 with the success block, or 3 with the refusal block.
    A precondition failure raises `AnjirError(reason, 2)` (code 4 for the seat check) before any write."""
    me = sessions._caller_row(conn, env)
    if me is None:
        raise AnjirError("refresh: this session is not registered; run anjir register", 2)
    if me["harness"] != "claude":
        raise AnjirError("refresh: only Claude Code sessions can refresh; use anjir wrap and anjir handover", 2)
    # §3.2/§3.8: the held seat/address comes from the party/occupancy view plus the caller project's
    # effective configuration; never the sessions name column or the raw roster loader. Only an active
    # `pm@<caller project>` holder may refresh.
    effective = config.effective(conn, me["project_id"])
    seat = me["seat"]
    if seat is None or canonical_seat(seat) not in effective["seats"]:  # ROSTER compatibility seam
        raise AnjirError(f"refresh: session {me['handle']} holds no seat", 2)
    if canonical_seat(seat) != "project-manager":  # ROSTER seam: the PM is the canonical seat under either stored spelling
        raise AnjirError(f"refresh: only the project-manager seat can refresh (this session holds seat "
                         f"{canonical_seat(seat)}); use anjir wrap and anjir handover", 4)
    address = me["name"]  # `pm@<caller project>`: the party view's address
    if not me["socket"]:  # spec R2: liveness unknown, so the relay's gone step could not tell the exit
        raise AnjirError(f"refresh: session {canonical_seat(seat)} has no messaging socket; liveness unknown; "
                         "nothing was sent; "
                         "use anjir wrap and anjir handover", 2)
    if not (env.get("TMUX") and env.get("TMUX_PANE")):
        raise AnjirError("refresh: not inside tmux; use anjir wrap and anjir handover", 2)
    if handover._open_offer(conn, address):
        raise AnjirError(f"refresh: seat {address} already has an open offer (anjir handover cancel --seat "
                         f"{address})", 2)
    if wait is not None and not 1 <= wait <= WAIT_MAX:
        raise AnjirError(f"refresh: --wait must be 1-{WAIT_MAX} seconds", 2)
    if file is not None:
        try:
            with open(file, encoding="utf-8") as f:
                body = f.read()
        except (OSError, ValueError):
            raise AnjirError(f"refresh: {file} cannot be read", 2)
    else:
        try:
            body = "" if stdin.isatty() else stdin.read()
        except (OSError, ValueError):
            raise AnjirError("refresh: standard input cannot be read", 2)
    launcher = env.get("ANJIR_CLAUDE_COMMAND") or ""
    if launcher:
        # PX5 R5: with a declared launcher, resolve the current model by the existing sender-transcript path
        # with its session-row fallback, then refuse before any handoff/offer/relay write.
        current = _model(me, None)
        if not current:
            raise AnjirError("refresh: current model unknown while ANJIR_CLAUDE_COMMAND is set; "
                             "use anjir wrap and anjir handover", 2)
        if model and model != current:
            raise AnjirError(f"refresh: --model {model} does not match current model {current} while "
                             "ANJIR_CLAUDE_COMMAND is set; use anjir wrap and anjir handover", 2)
        model = current
    else:
        model = _model(me, model)
        if not model:
            raise AnjirError("refresh: current model unknown; pass --model", 2)
    # LANE-PRUNE R12: refuse before any handoff, offer, relay or event is written or started.
    account_guard.guard_refresh(env)
    title, body = handoffs._check_handoff(title, body)
    path = context.transcript_path(me, env)
    active = [j for j in _jobs(me, path) if j["end"] is None]
    if active and wait is None:
        return 3, _refusal(active, None)
    waited = []
    if active:
        first, end_at = active, clock() + wait
        while active:
            if clock() >= end_at:
                return 3, _refusal(active, wait)
            sleep(WAIT_POLL)
            jobs = _jobs(me, path)
            active = [j for j in jobs if j["end"] is None]
        by_id = {j["id"]: j for j in jobs}
        waited = [by_id[j["id"]] for j in first if j["id"] in by_id]
    if waited:
        body += ("\n\nBackground jobs waited for by anjir refresh --wait:\n"
                 + "\n".join(f"- job {j['id']} kind={j['kind']} end={j['end']} log={j['log']}" for j in waited))
        title, body = handoffs._check_handoff(title, body)
    hid, _key, _size = handoffs.write_handoff(conn, "claude", me["native_id"], seat_names.canonical_address(address),
                                              os.getcwd(), title, body)  # ROSTER R2: a new record is canonical
    offer = handover.handover_offer_data(conn, "project-manager", None, model, permission_mode, None, None,
                                         {"harness": "claude", "native_id": me["native_id"]})
    oid = offer["id"]
    failure = _start_relay(env, entry, oid, launcher, run)
    if failure:
        handover.handover_cancel(conn, "project-manager", env=env)
        raise AnjirError(f"refresh: relay window did not start ({failure}); offer {oid} cancelled; "
                         f"handoff {hid} stays open", 2)
    db._try_event(conn, "refresh_started", seat="project-manager", handoff=hid, offer=oid, model=model)
    log = os.path.join(os.path.dirname(os.path.abspath(db.db_path())), f"relay-{oid}.log")
    return 0, [f"handoff {hid} saved for seat project-manager",
               f"offer {oid} for seat project-manager: open until accepted (model {model})",
               f"relay started in tmux window pm-relay; log: {log}",
               "end this turn now: the relay exits this session when the turn ends and starts the successor in "
               "this pane",
               "if the log has no start line within 10 s, the relay did not run: anjir handover cancel --seat project-manager"]

# ---------- PI-N1 §5 (Task 9): the Pi prechecks, the offer and the detached accept-first relay ----------

def _pi_home_key(outputs):
    """PI-N1 §5: the first Pi harness-home key any `tmux show-environment` output sets, or None.

    Each output is checked independently and a key counts only as an exact `<KEY>=<value>` line, so an empty
    value is set and a `-<KEY>` removal marker is not. The tuple is the merged sandbox policy's, never a copy.
    """
    for output in outputs:
        for line in (output or "").splitlines():
            for key in seat_sandbox.HARNESS_HOME_ENV["pi"]:
                if line.startswith(f"{key}="):
                    return key
    return None

def _pi_notice_outcome(conn, offer_id):
    """PI-N1 §5: the delivery-outcome time of this offer's accepted notice, or None while pending/unavailable.

    It reads the sent accepted row or the `handover_notice` event for this offer/condition, never notice prose,
    and returns that post-delivery event's `events.at` (`db.event` writes it after delivery, `handover.py:303`).
    The row itself carries no sent timestamp, so its pre-delivery `claimed_at` is never used.
    """
    row = conn.execute("SELECT state FROM handover_notices WHERE offer_id=? AND condition='accepted'",
                       (offer_id,)).fetchone()
    outcome = None
    for event in conn.execute("SELECT at, detail FROM events WHERE kind='handover_notice' ORDER BY id"):
        try:
            detail = json.loads(event["detail"] or "{}")
        except ValueError:
            continue
        if isinstance(detail, dict) and detail.get("offer") == offer_id and detail.get("condition") == "accepted":
            outcome = event["at"]
    if outcome is None or (row is not None and row["state"] == "claimed"):
        return None
    return outcome

def _pi_idle_observed(adapter, sender):
    """PI-N1 §5/R1: `(idle, observed epoch)` from ONE schema-2 facts snapshot of the sender.

    The snapshot is read once through the adapter's own raw facts reader, so the schema discriminator, the
    session identity, the pid liveness, the canonical cwd binding, `idle` and `observed_at` all describe the
    same fact; `context_facts` cannot serve this gate because it re-reads the file and drops the schema. Only
    schema 2 with `idle` exactly `true` and a parsed `observed_at` is eligible, and the epoch is None when that
    time is absent or unparsable. Liveness is the one §5 pid-namespace rule (`adapters._pid_liveness`) over this
    snapshot: a dead decision or an unknown shape/namespace/overflow/endpoint decision answers `(False, None)`,
    a foreign pid slot (`pid-error`) keeps today's pass, and an alive decision continues the checks below.
    Schema 1, an invalid or dead identity, a cwd mismatch, a missing time and any mixed-snapshot evidence
    answer `(False, None)`, never a quit.
    """
    raw = adapter._facts(sender)
    if not isinstance(raw, dict):
        return False, None
    schema = raw.get("schema")
    if isinstance(schema, bool) or schema != 2:
        return False, None
    if not isinstance(raw.get("session_id"), str) or raw.get("session_id") != sender["native_id"]:
        return False, None
    pid = raw.get("pid")
    if isinstance(pid, bool) or not isinstance(pid, int) or pid <= 0:
        return False, None
    decision, cause = adapters_module._pid_liveness(raw)
    if decision == "dead":
        return False, None
    if decision == "unknown" and cause != "pid-error":  # a foreign slot keeps today's pass below
        return False, None
    bound = sender["cwd"]
    if (not isinstance(raw.get("cwd"), str) or not isinstance(bound, str)
            or os.path.realpath(raw["cwd"]) != os.path.realpath(bound)):
        return False, None
    if raw.get("idle") is not True:
        return False, None
    stamp = None
    observed = raw.get("observed_at")
    if isinstance(observed, str):
        try:
            moment = datetime.fromisoformat(observed.replace("Z", "+00:00"))
        except ValueError:
            moment = None
        if moment is not None:
            stamp = (moment if moment.tzinfo is not None else moment.replace(tzinfo=timezone.utc)).timestamp()
    return True, stamp

def _pi_launch_line(offer, launch_command):
    """PI-N1 §5: the offer's launch line rebuilt for the Pi relay and its starter-failure recovery.

    The seat id is the offer address before `@`, the file/model/permission mode are the committed row's, the
    fileless prompt is the shipped handoff tail, and the launcher is the carrier or `pi` (the offer's own
    `launch`, written by `handover_offer_data`, keeps the plain `pi` form of Task 1).
    """
    # The offer row keeps the holder's stored spelling (`pm@p`); the successor types the canonical id, as the
    # Claude path does, so no rename notice appears and the accept still works once the alias window closes.
    seat = canonical_seat(offer["seat"].rsplit("@", 1)[0])
    return handover._offer_launch(offer["id"], seat, offer["file"], offer["model"], offer["permission_mode"],
                                  not offer["file"].startswith("handoff:"), launch_command=launch_command,
                                  harness="pi")

def _pi_facts_home(env, cwd):
    """PI-N1 §5: the sender's Pi facts root as an absolute path, never empty and never relative.

    `paths.pi_home` is verbatim when absolute; a relative value is resolved against the sender cwd (the relay
    runs in that cwd), so `-e ANJIR_PI_HOME=` can never be relative or empty.
    """
    value = paths.pi_home(env=env)
    return os.path.abspath(value if os.path.isabs(value) else os.path.join(cwd, value))

def pi_refresh_main(conn, env, *, title, body, file, entry, run=subprocess.run):
    """PI-N1 §5 (R7, R9): `anjir pi-refresh`, the one Python decision point of a Pi refresh.

    Every precheck runs before any write, in this order: a registered Pi session, its held seat, no open
    offer, tmux (the marker variables and the call-time resolver), then — for the pm seat only — the five Pi
    home keys in the sender's session and global tmux environment and the per-session carrier, then the
    sender's current model for every seat. Only then does it write the wrap (title/body) or take the named
    file, create the ordinary core offer and start the detached `anjir pi-refresh-relay`. A relay that does
    not start leaves the offer open and prints the launch line for recovery; the Pi path never cancels it.
    """
    me = sessions._caller_row(conn, env)
    if me is None:
        raise AnjirError("pi-refresh: this session is not registered; run anjir register", 2)
    if me["harness"] != "pi":
        raise AnjirError("pi-refresh: only Pi sessions can refresh; use anjir wrap and anjir handover", 2)
    effective = config.effective(conn, me["project_id"])
    seat = me["seat"]
    if seat is not None:
        seat = canonical_seat(seat)  # a stored pre-ROSTER spelling (pm, dev) must not read as an unknown seat
    if seat is None or seat not in effective["seats"]:
        raise AnjirError(f"pi-refresh: session {me['handle']} holds no seat; use anjir wrap and anjir handover", 2)
    address = me["name"]
    if handover._open_offer(conn, address):
        raise AnjirError(f"pi-refresh: seat {address} already has an open offer (anjir handover cancel --seat "
                         f"{address}); use anjir wrap and anjir handover", 2)
    if not (env.get("TMUX") and env.get("TMUX_PANE")):
        raise AnjirError("refresh: not inside tmux; use anjir wrap and anjir handover", 2)
    tmux = resolve_tmux()
    if tmux is None:  # M7d (Task 9): the Pi guard, before any wrap, offer or process write
        raise AnjirError("refresh: tmux not found; use anjir wrap and anjir handover", 2)
    sock = env["TMUX"].split(",")[0]
    if canonical_seat(seat) == "project-manager":  # ROSTER seam: the PM under either stored spelling
        outputs = []
        for target in (["-t", env["TMUX_PANE"]], ["-g"]):
            try:
                shown = run([tmux, "-S", sock, "show-environment", *target],
                            capture_output=True, text=True, timeout=5)
            except (OSError, subprocess.TimeoutExpired) as error:
                raise AnjirError(f"refresh: cannot read the tmux environment ({error}); use anjir wrap and "
                                 "anjir handover", 2)
            if shown.returncode:
                raise AnjirError(f"refresh: cannot read the tmux environment (tmux exit {shown.returncode}); "
                                 "use anjir wrap and anjir handover", 2)
            outputs.append(shown.stdout or "")
        key = _pi_home_key(tuple(outputs))
        if key:
            raise AnjirError(f"refresh: {key} is set in the tmux environment; unset it in this session and "
                             "with tmux set-environment -g -u, then use anjir wrap and anjir handover", 2)
        carrier = env.get("ANJIR_PI_REFRESH_COMMAND") or ""
        if not carrier:
            raise AnjirError("refresh: the pm seat has no ANJIR_PI_REFRESH_COMMAND carrier; use anjir wrap and "
                             "anjir handover", 2)
    else:
        carrier = ""
    model = adapters_module.Pi.current_model(me)
    if not model:
        raise AnjirError("refresh: current model unknown; use anjir wrap and anjir handover", 2)
    if file is None:
        title, body = handoffs._check_handoff(title, body)
    cwd = me["cwd"] or os.getcwd()
    hid = None
    if file is None:
        hid, _key, _size = handoffs.write_handoff(conn, "pi", me["native_id"], address, os.getcwd(), title, body)
    offer = handover.handover_offer_data(conn, seat, file, model, "auto", None, None,
                                         {"harness": "pi", "native_id": me["native_id"]})
    oid = offer["id"]
    launch_command = carrier or "pi"
    extra = [("ANJIR_PI_HOME", _pi_facts_home(env, cwd))]
    agent = env.get("PI_CODING_AGENT_DIR")
    if canonical_seat(seat) != "project-manager" and agent:
        extra.append(("PI_CODING_AGENT_DIR", agent))
    failure = _start_relay(env, entry, oid, launch_command, run, relay_command=PI_RELAY_COMMAND, cwd=cwd,
                           extra_env=tuple(extra))
    row = conn.execute("SELECT * FROM handovers WHERE id=?", (oid,)).fetchone()
    if failure:
        return 1, [f"refresh: relay window did not start ({failure}); offer {oid} stays open; start it by hand "
                   "in a new window of this tmux session:",
                   _pi_launch_line(row, launch_command),
                   f"or cancel it while this session lives: anjir handover cancel --seat {seat}"]
    db._try_event(conn, "refresh_started", seat=seat, handoff=hid, offer=oid, model=model, harness="pi")
    log = os.path.join(os.path.dirname(os.path.abspath(db.db_path())), f"pi-relay-{oid}.log")
    lines = [f"handoff {hid} saved for seat {seat}"] if hid else []
    lines += [f"offer {oid} for seat {seat}: open until accepted (model {model})",
              f"relay started in tmux window {PI_WINDOW}; log: {log}",
              "the relay starts the successor and quits this session only after the seat is accepted and this "
              "session is idle"]
    return 0, lines

def pi_relay_main(conn, offer_id, pane, socket, *, tmux_bin, adapters=None, run=subprocess.run,
                  sleep=time.sleep, clock=time.monotonic, log_path=None, launch_command=None):
    """PI-N1 §5 (R7): the relay of a Pi refresh, apart from the sender process.

    It opens the receiver window in the sender's tmux session, types the offer's launch line there, and then
    waits in order for the core accept (120 s), the accepted-notice outcome (120 s) and a schema-2 idle fact
    observed strictly after that outcome (120 s); only then does it send `/quit` to the sender's own pane and
    wait, bounded at 60 s, for the sender to go. One log line and one `pi_refresh_relay` event per step.
    Returns 0 only on that success; every failure leaves the core state as it is (except what core itself did)
    and logs/shows the reason, with the launch line when the successor still has to be started by hand.
    """
    pi = (adapters or adapters_module.ADAPTERS)["pi"]
    launch_command = launch_command or "pi"
    env = os.environ
    log_path = log_path or os.path.join(os.path.dirname(os.path.abspath(db.db_path())), f"pi-relay-{offer_id}.log")

    def note(step, result, text):
        stamp = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        try:
            with open(log_path, "a", encoding="utf-8") as f:
                f.write(f"{stamp} {step} {text}\n")
        except OSError:
            pass
        db._try_event(conn, "pi_refresh_relay", offer=offer_id, step=step, result=result)

    def fail(step, text):
        note(step, "failed", text)
        print(text)  # the relay window shows it too; the sender's session is not touched
        return 1

    note("start", "ok", f"relay for offer {offer_id} on pane {pane}")
    offer = conn.execute("SELECT * FROM handovers WHERE id=?", (offer_id,)).fetchone()
    if offer is None or offer["state"] != "open":
        return fail("offer", f"offer {offer_id} is {offer['state'] if offer else 'missing'}; nothing to do")
    sender = sessions.session_by_native(conn, offer["from_harness"], offer["from_native"])
    if sender is None:
        return fail("offer", f"sender session of offer {offer_id} not found; offer {offer_id} left open")
    seat = offer["seat"].rsplit("@", 1)[0]
    launch = _pi_launch_line(offer, launch_command)
    note("offer", "ok", f"offer {offer_id} open; sender {sender['name']}; launch: {launch}")
    argv = [tmux_bin, "-S", socket, "new-window", "-P", "-F", "#{pane_id}", "-c", sender["cwd"],
            "-e", f"ANJIR_DB={os.path.abspath(db.db_path())}",
            "-e", f"ANJIR_PI_HOME={_pi_facts_home(env, sender['cwd'])}"]
    agent = env.get("PI_CODING_AGENT_DIR")
    if canonical_seat(seat) != "project-manager" and agent:  # §5: the conditional non-pm agent dir; pm relies on its clean checked tmux env
        argv += ["-e", f"PI_CODING_AGENT_DIR={agent}"]
    try:
        spun = run(argv, capture_output=True, text=True, timeout=5)
    except (OSError, subprocess.TimeoutExpired) as error:
        return fail("window", f"tmux new-window failed ({error}); offer {offer_id} left open; type in pane "
                              f"{pane}: {launch}")
    if spun.returncode:
        return fail("window", f"tmux new-window failed (tmux exit {spun.returncode}); offer {offer_id} left open; "
                              f"type in pane {pane}: {launch}")
    panes = (spun.stdout or "").strip().splitlines()
    receiver = panes[0] if panes else ""
    if not receiver:
        return fail("window", f"tmux new-window named no pane; offer {offer_id} left open; type in pane {pane}: "
                              f"{launch}")
    note("window", "ok", f"receiver window opened in {sender['cwd']} on pane {receiver}")
    again = conn.execute("SELECT state FROM handovers WHERE id=?", (offer_id,)).fetchone()
    if again is None or again["state"] != "open":  # R2: re-read the same offer right before the launch line
        return fail("launch", f"offer {offer_id} is {again['state'] if again else 'missing'}; nothing was sent to "
                              f"pane {receiver}")
    code = _keys(run, socket, receiver, launch)
    if code:
        return fail("launch", f"send-keys failed ({code}); offer {offer_id} left open; type in pane {receiver}: "
                              f"{launch}")
    note("launch", "ok", f"successor launch typed in pane {receiver}")
    end = clock() + PI_ACCEPT_LIMIT
    while True:
        row = conn.execute("SELECT state, accepted_by FROM handovers WHERE id=?", (offer_id,)).fetchone()
        if row is None:
            return fail("accept", f"offer {offer_id} disappeared; nothing was sent to pane {pane}")
        if row["state"] == "accepted":
            note("accept", "ok", f"handover accepted by {row['accepted_by']}")
            break
        if row["state"] != "open":
            return fail("accept", f"offer {offer_id} is {row['state']}; nothing was sent to pane {pane}")
        if clock() >= end:
            return fail("accept", f"not accepted after {PI_ACCEPT_LIMIT} s; offer {offer_id} left open; type in "
                                  f"pane {receiver}: {launch}")
        sleep(RELAY_POLL)
    end = clock() + PI_NOTICE_LIMIT
    outcome = _pi_notice_outcome(conn, offer_id)
    while outcome is None:
        if clock() >= end:
            return fail("notice", f"no accepted-notice outcome after {PI_NOTICE_LIMIT} s; offer {offer_id} stays "
                                  "accepted; the sender is left alive")
        sleep(RELAY_POLL)
        outcome = _pi_notice_outcome(conn, offer_id)
    note("notice", "ok", f"accepted notice outcome recorded at {outcome:.3f}")
    end = clock() + PI_IDLE_LIMIT
    while True:
        idle, stamp = _pi_idle_observed(pi, sender)
        if idle and stamp is not None and stamp > outcome:
            note("idle", "ok", "sender published idle after the accepted notice")
            break
        if clock() >= end:
            return fail("idle", f"sender not idle after {PI_IDLE_LIMIT} s; /quit not sent; offer {offer_id} stays "
                                "accepted")
        sleep(RELAY_POLL)
    current = conn.execute("SELECT state FROM handovers WHERE id=?", (offer_id,)).fetchone()
    if current is None or current["state"] != "accepted":  # R2: /quit only while the committed state is accepted
        return fail("quit", f"offer {offer_id} is {current['state'] if current else 'missing'}; /quit not sent; "
                            f"nothing was sent to pane {pane}")
    code = _keys(run, socket, pane, "/quit")
    if code:
        return fail("quit", f"send-keys failed ({code}); offer {offer_id} stays accepted; the sender is still alive")
    note("quit", "ok", "/quit sent to the sender pane")
    end = clock() + PI_GONE_LIMIT
    while True:
        try:
            gone = pi.is_alive(sender) is False
        except Exception:  # unknown liveness is never proof of exit
            gone = False
        if gone:
            note("gone", "ok", "sender gone")
            return 0
        if clock() >= end:
            return fail("gone", f"sender still alive {PI_GONE_LIMIT} s after /quit; offer {offer_id} stays accepted")
        sleep(RELAY_POLL)
