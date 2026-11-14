"""PX3 (spec R2, R4, R6, R7): seat-run validation, verdicts, rows and the per-slice report. Pure: it never
starts a process; `seat_recorder.run_seat` does that and calls the functions here."""
import json, os, re, sqlite3, time, uuid
from decimal import Decimal

import anjirlib.core.db as db
import anjirlib.core.envelope as envelope
import anjirlib.core.roster as roster
from anjirlib.core.errors import AnjirError
from anjirlib.core.seat_names import canonical as canonical_seat

PHASES = ("spec", "plan", "develop", "first-pass", "code-review", "qa")
SLICE_RE = re.compile(r"^[a-z0-9][a-z0-9-]*$")
TASK_RE = re.compile(r"^[A-Za-z0-9._-]{1,64}$")  # VERDICT-GUARD C1: one optional task id
MODEL_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.:/@+-]{0,99}$")
RUN_WINDOW = 86400  # SO §3.7: `runs=<n>` and the stale finding use a 24-hour window
_VERDICTS = ("ok", "blocking", "blocked", "none", "error")
_STRIP = "*`_ \t\r\n\f\v"
_BLOCKED_RE = re.compile(r"^blocked\s*(?:\*\*)?\s*:", re.I)


def validate(slice, phase, seat, model):
    """First failing reason of R3 step 1 in the order slice, phase, seat, model; None when all are valid."""
    if not SLICE_RE.fullmatch(slice):
        return f"invalid slice {slice}"
    if phase not in PHASES:
        return f"unknown phase {phase} (one of {', '.join(PHASES)})"
    if not roster.SEAT_NAME_RE.fullmatch(seat):
        return f"invalid seat {seat}"
    if not MODEL_RE.fullmatch(model):
        return f"invalid model {model}"
    return None


Rule = __import__("collections").namedtuple("Rule", "name explanation")


def task_problem(task):
    """VERDICT-GUARD C1: the reason a `--task` value is unusable, or None (including for no value at all).

    One optional `[A-Za-z0-9._-]{1,64}` value names the ticket/task a review round belongs to, so the Claude
    history guards can count rounds per task instead of per slice.
    """
    if task is None:
        return None
    if not isinstance(task, str):
        return f"invalid task {task}"
    if not task:
        return "--task is empty"
    if not TASK_RE.fullmatch(task):
        return f"invalid task {task}"
    return None


def _has_kind(conn: object) -> bool:
    """PX8 §11: whether this ledger has the additive `kind` column; a missing table has no rows.
    Locked/malformed databases still raise: absence is not an OperationalError."""
    return any(row[1] == 'kind' for row in conn.execute('PRAGMA table_info(seat_runs)'))


def executed_predicate(alias: str = '') -> str:
    """PX8 §11: SQL predicate selecting executed seats only (kind seat or legacy NULL), with an optional
    trusted table alias for joined queries."""
    prefix = f"{alias}." if alias else ""
    return f"({prefix}kind IS NULL OR {prefix}kind='seat')"


def _executed(conn: object, alias: str = '') -> str:
    """PX8 §11: the predicate for this ledger, or the always-true SQL `1` when `kind` is absent (a
    pre-PX8 read-only ledger, which has only historical executed rows)."""
    return executed_predicate(alias) if _has_kind(conn) else '1'


def _has_task(conn: object) -> bool:
    """VERDICT-GUARD C1: whether this ledger has the additive `task` column. A ledger without it has no tasked
    rows, so a tasked run's history is empty; absence is not an error (a read-only pre-slice ledger)."""
    return any(row[1] == 'task' for row in conn.execute('PRAGMA table_info(seat_runs)'))


def _guarded_rows(conn, slice, project_id):
    """VERDICT-GUARD C2: the slice's executed rows in `(started_at, id)` order, each carrying its `task`.

    A ledger without the additive `task` column has no tasked rows, so every row's task reads None and a tasked
    run therefore sees an empty task history; absence is not an error (a read-only pre-slice ledger).
    """
    has_task = _has_task(conn)
    columns = "id,phase,seat,model,started_at,verdict" + (",task" if has_task else "")
    rows = conn.execute(f"SELECT {columns} FROM seat_runs WHERE slice=? AND project_id IS ? AND "
                        + _executed(conn) + " ORDER BY started_at,id", (slice, project_id))
    return [row if has_task else dict(row, task=None) for row in rows]


def guard_rules(conn, slice, phase, seat, model, project_id, task=None):
    """Return R1/R2 rules in R5 order; no process or schema effects.

    VERDICT-GUARD C2: `task` narrows only the Claude verdict history (`claude-after-ok`, `claude-two-blocks`) to
    the run's own task, and the refusal message names the task when one is given. `model-separation`,
    `no-first-pass`, `no-project` and the `senior-advisor` exemption read the whole slice exactly as before, and
    a `task` of None keeps today's behaviour byte for byte.
    """
    rows = _guarded_rows(conn, slice, project_id)
    out = []
    if phase == "qa":
        hit = next((r for r in rows if r["phase"] == "first-pass" and r["model"] == model), None)
        if hit:
            out.append(Rule("model-separation", f"model {model} also ran first-pass ({hit['id']})"))
        elif not any(r["phase"] == "first-pass" for r in rows):
            out.append(Rule("no-first-pass", f"slice {slice} has no first-pass run"))
    elif phase == "first-pass":
        hits = [(p, next((r for r in rows if r["phase"] == p and r["model"] == model), None)) for p in ("develop", "qa")]
        hits = [(p, r) for p, r in hits if r]
        if hits:
            out.append(Rule("model-separation", f"model {model} also ran " + ", ".join(f"{p} ({r['id']})" for p, r in hits)))
    # ROSTER R3: both sides are compared by canonical seat, so a renamed seat cannot reset claude-after-ok or
    # claude-two-blocks. `rows` keeps its (started_at, id) order, so the merged history of old and new spellings
    # stays in that order; the stored spelling in each row is never rewritten.
    seat = canonical_seat(seat)
    if model.startswith("claude-") and seat != "senior-advisor":
        history = [r for r in rows if r["phase"] == phase and canonical_seat(r["seat"]) == seat
                   and r["model"].startswith("claude-")]
        if task is not None:  # VERDICT-GUARD C2: a tasked run counts only its own task's Claude rows
            history = [r for r in history if r["task"] == task]
        scope = f" of task {task}" if task is not None else ""
        if history and history[-1]["verdict"] == "ok":
            r = history[-1]
            out.append(Rule("claude-after-ok", f"seat {seat} has an ok of a Claude run in phase {phase}{scope} ({r['id']}); the next run of this seat in this phase runs on a model that is not Claude"))
        else:
            last_ok = max((i for i, r in enumerate(history) if r["verdict"] == "ok"), default=-1)
            blocks = [r for r in history[last_ok + 1:] if r["verdict"] in ("blocking", "blocked")]
            if len(blocks) >= 2:
                a, b = blocks[-2:]
                out.append(Rule("claude-two-blocks", f"seat {seat} has two blocking Claude runs in phase {phase}{scope} since its last ok ({a['id']}, {b['id']})"))
    return out


def admit(effective, seat, model):
    """ROSTER R7: the trusted host's seat/model/actor policy, pure over one effective configuration.

    Returns `(actor_id, None)` when SEAT is a selected seat of the project, MODEL is exactly one of its
    `allowed_models` (full-id string equality: no prefix, substring or provider-stripping normalization) and
    an effective actor of the seat has that concrete model; otherwise `(None, reason)`. A null-model legacy
    actor is never a match and grants no wildcard permission. The reason names the seat, the requested model,
    the permitted models and the available actor choices, and never mentions `--override`: this policy is not
    bypassable (an actor placement is not a grant either). Nothing is written and no process starts."""
    canon = canonical_seat(seat)
    entry = effective.get("seats", {}).get(canon)
    if entry is None:
        selected = ", ".join(sorted(effective.get("seats", {}))) or "none"
        return None, (f"seat-policy: seat {canon} is not a selected seat of this project (selected seats: "
                      f"{selected}); requested model {model}")
    actors = effective.get("actors", {})
    permitted = list(entry.get("allowed_models") or [])
    listed = [(actor_id, (actors.get(actor_id) or {}).get("model")) for actor_id in entry.get("actors") or []]
    available = ", ".join(f"{actor_id} ({actor_model})" for actor_id, actor_model in listed
                          if actor_model is not None and actor_model in permitted) or "none"
    permitted_text = ", ".join(permitted) or "none"
    if model not in permitted:
        return None, (f"seat-policy: seat {canon} requested model {model} is not permitted; permitted models: "
                      f"{permitted_text}; available actors: {available}")
    # an actor has one model and a different model needs a different actor: the match is the same exact id, so
    # `zai/glm-5.3` and `kenari/glm-5-3` are never one actor (no provider-stripping normalization here either)
    match = next((actor_id for actor_id, actor_model in listed if actor_model == model), None)
    if match is None:
        return None, (f"seat-policy: seat {canon} has no effective actor for requested model {model}; "
                      f"permitted models: {permitted_text}; available actors: {available}")
    return match, None


def suggested_actor_id():
    """§3.7: a valid new actor id (`a-` plus 12 hex) for the no-actor suggestion."""
    return "a-" + uuid.uuid4().hex[:12]


def no_actor_explanation(seat, model, suggested, name, roster_path=None):
    """§3.5/§3.7: the exact one-physical-line no-actor explanation naming seat, model and the config
    commands. The final argument is kept for signature compatibility but is no longer used to recommend
    editing a retired roster file."""
    return (f'seat {seat} model {model} has no actor; add [actors.{suggested}] name="{name}", '
            f'model="{model}" and include {suggested} in seats.{seat}.actors with '
            f'`anjir config export DIR; edit DIR; anjir config import DIR`')


def open_run_counts(conn, project_id, now):
    """§3.7/§3.12 `runs=<n>`: this project's address rows, ended_at null, started_at >= now-86400."""
    counts = {}
    for row in conn.execute("SELECT seat_address, COUNT(*) AS n FROM seat_runs WHERE project_id IS ?"
                            " AND ended_at IS NULL AND started_at>=? AND seat_address IS NOT NULL AND "
                            + _executed(conn) +
                            " GROUP BY seat_address", (project_id, now - RUN_WINDOW)):
        counts[row["seat_address"]] = row["n"]
    return counts


def stale_open_runs(conn, now):
    """§3.7: open rows strictly older than 24 hours (id/address/start), oldest first; never ended."""
    return [dict(row) for row in conn.execute(
        "SELECT id, project_id, seat_address, started_at FROM seat_runs WHERE ended_at IS NULL"
        " AND started_at<? AND " + _executed(conn) + " ORDER BY started_at, id", (now - RUN_WINDOW,))]


def log_verdict(text, exit_code):
    """R4: last matching line of the log wins; a nonzero exit code turns the verdict into `error` (line kept)."""
    verdict = line = None
    for raw in text.splitlines():
        s = raw.strip(_STRIP)
        if s.lower().startswith("verdict:"):
            s = s[len("verdict:"):].strip(_STRIP)
        v = "blocked" if _BLOCKED_RE.match(s) else envelope.parse_verdict(s)
        if v:
            verdict, line = v, s[:200]
    if exit_code != 0:
        verdict = "error"
    return (verdict or "none"), line


def first_line_verdict(text):
    """VERDICT-GUARD C3: `parse_verdict` of the first nonempty line only, as `(verdict, line)`.

    A review brief puts its verdict on the first line of the report file it names as the result file, so a later
    line is never evidence: a first nonempty line without a verdict is `none`, never a fall-through. The stored
    line is the one stripped to the same 200-character bound `log_verdict` uses.
    """
    for raw in (text or "").splitlines():
        s = raw.strip(_STRIP)
        if s:
            return (envelope.parse_verdict(s) or "none"), s[:200]
    return "none", None


def _start(conn, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason=None,
           actor=None, seat_address=None, harness_ref=None, run_id: str | None = None, task=None):
    """Insert one run row and return its id.

    The trailing `run_id` lets the host runner supply the trusted id it already allocated an area and profile
    for, so orchestration can never write a row whose id differs from its area/profile/marker. Existing callers
    that omit it keep the old UUID default unchanged (spec §3).

    `task` (VERDICT-GUARD C1) is the optional task id the Claude history guards count by; it stays null when the
    launch named none, so a row written by any other caller is unchanged.
    """
    run_id = ("r-" + uuid.uuid4().hex[:12]) if run_id is None else run_id
    conn.execute("INSERT INTO seat_runs(id,slice,phase,seat,model,project_id,command,cwd,log,started_at,"
                 "override_reason,actor,seat_address,harness_ref,task) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                 (run_id, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason,
                  actor, seat_address, harness_ref, task))
    return run_id

def start(conn, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason=None,
          actor=None, seat_address=None, harness_ref=None, run_id: str | None = None, task=None):
    with db.tx(conn):
        return _start(conn, slice, phase, seat, model, project_id, command, cwd, log, now, override_reason,
                      actor, seat_address, harness_ref, run_id, task)


def finish(conn, run_id, ended_at, exit_code, verdict, line):
    with db.tx(conn):
        conn.execute("UPDATE seat_runs SET ended_at=?, exit_code=?, verdict=?, verdict_line=? WHERE id=?",
                     (ended_at, exit_code, verdict, line, run_id))


ORPHAN_REASON_MAX = 200  # ORPHAN-CLOSE C1: one stripped reason line of 1-200 characters
ORPHAN_LINE_PREFIX = "orphan closed: "
LEADER_GRACE = 60  # ORPHAN-CLOSE-LEADER C1(b): a dead leader's run is closable 60 s after its start


def orphan_reason_problem(reason):
    """ORPHAN-CLOSE C1: the reason a `--reason` value is unusable, or None.

    The value is one line after stripping, 1-200 characters. A newline anywhere in the raw value is refused, so
    a trailing line break cannot silently become part of the stored reason.
    """
    if reason is None:
        return "--reason is required"
    if not isinstance(reason, str):
        return f"invalid reason {reason!r}"
    if "\n" in reason or "\r" in reason:
        return "--reason must be one line"
    text = reason.strip()
    if not text:
        return "--reason is empty"
    if len(text) > ORPHAN_REASON_MAX:
        return f"--reason is longer than {ORPHAN_REASON_MAX} characters"
    return None


def _utc_iso(ts):
    """One UTC ISO8601 timestamp with a trailing `Z`, as the close line and refusal text print it."""
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(ts))


def _live_identity(pid, stored_start, *, at_or_before=False):
    """ORPHAN-CLOSE C2(5): whether PID is a live process that cannot be shown to be a reused one.

    The repository's existing pid/start comparison is reused (`seat_runner._alive`, `_start_epoch`,
    `_same_start`), imported at call time because `seat_runner` imports this module. A dead pid is not alive; a
    live pid whose start cannot be read is alive (fail closed); a live pid with no stored start is alive (nothing
    proves reuse); a live pid with a different start is a reused pid and does not refuse.

    `at_or_before` judges a long-lived process against a time it wrote itself: the runner daemon records the row's
    `started_at`, so a genuine runner started at or before it (within `_same_start`'s tolerance) and only a later
    start is a reused pid. Without it the starts must match, which is how a leader is judged against
    `leader_started_at`.
    """
    if pid is None:
        return False
    try:
        pid = int(pid)
    except (TypeError, ValueError):
        return False
    from . import seat_runner
    if not seat_runner._alive(pid):
        return False
    try:
        live = seat_runner._start_epoch(pid)
    except (OSError, TypeError, ValueError, AnjirError):
        return True
    if stored_start is None:
        return True
    if at_or_before:
        try:
            return float(live) <= float(stored_start) or seat_runner._same_start(stored_start, live)
        except (TypeError, ValueError):
            return True
    return seat_runner._same_start(stored_start, live)


def _group_alive(pgid):
    """ORPHAN-CLOSE-LEADER amendment 1 C6: whether process group PGID still has a live member.

    `os.killpg(pgid, 0)` is the probe: it succeeds for a live member, `ProcessLookupError` means the group is
    gone, and `PermissionError` means a member exists that this user may not signal (alive). Any other error
    fails closed, like `_live_identity`'s unreadable start.
    """
    if pgid is None:
        return False
    try:
        pgid = int(pgid)
    except (TypeError, ValueError):
        return False
    if pgid <= 0:
        return False
    try:
        os.killpg(pgid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    except OSError:
        return True
    return True


def _orphan_refusal(row, run_id, now):
    """ORPHAN-CLOSE C2 with ORPHAN-CLOSE-LEADER C1: the first refusal `(rule, explanation)` for ROW, in the
    contract's order; None to close.

    ORPHAN-CLOSE-LEADER C1 with amendment 1 C6: a row that recorded a `leader_pid` is judged by that child
    alone. A live leader (the `_live_identity` rule, `leader_started_at`) refuses `process-alive` at any age;
    a `process_group` that still has a live member refuses `process-alive` too, so a tree that is still ending
    is never closed as an orphan. A dead or reused leader with a gone group is closable once the row's
    `started_at` is strictly older than `LEADER_GRACE` before now, else `too-recent`. `runner_pid` is never
    consulted then, because the shared `seat_runner --serve` daemon outlives every run it serves, so its life
    says nothing about this run. A row with no `leader_pid` keeps C2 unchanged: `RUN_WINDOW` then the runner's
    liveness against `started_at`.
    """
    if row is None:
        return "unknown-run", f"no run with id {run_id}"
    if row["ended_at"] is not None:
        return "already-ended", f"run {run_id} already ended at {_utc_iso(row['ended_at'])}"
    if db._col(row, "kind") == "refusal":
        return "refused-row", f"run {run_id} is a recorder refusal row (it never ran a child)"
    started = row["started_at"]
    leader_pid = db._col(row, "leader_pid")
    if leader_pid is not None:
        if _live_identity(leader_pid, db._col(row, "leader_started_at")):
            return "process-alive", f"run {run_id} leader_pid {leader_pid} is still alive"
        group = db._col(row, "process_group")
        if _group_alive(group):
            return "process-alive", f"run {run_id} process_group {group} still has a live member"
        if not started < now - LEADER_GRACE:  # strict, like the 24 h window
            return "too-recent", (f"run {run_id} started at {_utc_iso(started)}, "
                                  f"not older than the {LEADER_GRACE} s leader grace")
        return None
    if not started < now - RUN_WINDOW:  # the same strict bound `stale_open_runs` uses
        return "too-recent", (f"run {run_id} started at {_utc_iso(started)}, "
                              f"not older than the {RUN_WINDOW // 3600} h window")
    runner_pid = db._col(row, "runner_pid")
    if _live_identity(runner_pid, started, at_or_before=True):
        return "process-alive", f"run {run_id} runner_pid {runner_pid} is still alive"
    return None


def close_orphan(conn, run_id, reason, now):
    """ORPHAN-CLOSE C1-C3: close one orphaned run as an error, or refuse without writing.

    Returns `(code, stdout_line, stderr_line)`: code 0 and the one stdout line on success, code 2 and one stderr
    line naming the rule on any refusal. The refusal checks run against the row as read inside the write
    transaction, in the contract's order. A refusal writes nothing: the machine id is created only after the
    checks pass, inside the same transaction. On success the same transaction writes exactly `ended_at`,
    `exit_code` (NULL), `verdict` (`error`) and `verdict_line` (`orphan closed: <reason>`), and appends the normal
    run-close competence event where a normal end writes one.
    """
    problem = orphan_reason_problem(reason)
    if problem is not None:
        return 2, None, f"anjir: seat-run-close: invalid-reason: {problem}"
    text = reason.strip()
    from . import competence  # imported at call time: competence imports this module
    wants = competence.close_wants_events(conn, run_id, "error")  # read-only, before the write transaction
    warning = None
    with db.tx(conn):
        row = conn.execute("SELECT * FROM seat_runs WHERE id=?", (run_id,)).fetchone()
        refusal = _orphan_refusal(row, run_id, now)
        if refusal is not None:
            return 2, None, f"anjir: seat-run-close: {refusal[0]}: {refusal[1]}"
        conn.execute("UPDATE seat_runs SET ended_at=?, exit_code=NULL, verdict='error', verdict_line=? "
                     "WHERE id=?", (now, ORPHAN_LINE_PREFIX + text, run_id))
        if wants:
            # Deliberately after the refusal checks and inside the write transaction, unlike the
            # `competence.machine_id` docstring's "Call it before the write transaction opens": creating the
            # machine-id file is itself a write, and a refusal must write nothing. The file I/O is brief under
            # `BEGIN IMMEDIATE`.
            try:
                machine = competence.machine_id(conn)
            except competence.MachineIdError as error:
                warning = (f"anjir: seat-run-close: {run_id}: competence event not written: "
                           f"machine id unreadable: {error}")
            else:
                problem = competence.append_close_events(conn, run_id, now, machine)
                if problem is not None:
                    warning = f"anjir: seat-run-close: {run_id}: competence event not written: {problem}"
        started = row["started_at"]
    return 0, f"seat-run {run_id} closed orphan started={_utc_iso(started)} reason={text}", warning


def _json_text(value):
    """PF R3: canonical JSON text with an exact decimal-to-text number for every `Decimal`.

    `json.dumps` cannot carry a `Decimal`, and `float(...)` would round the estimate; R3 requires the exact
    decimal as a JSON *number*. Scalars are still escaped by `json.dumps`, so keys are sorted and non-ASCII
    characters are kept exactly as the plain `json.dumps(..., sort_keys=True, ensure_ascii=False)` form.
    """
    if isinstance(value, Decimal):
        if not value.is_finite():
            raise ValueError(f"pf_json carries a non-finite decimal: {value!r}")
        return format(value, "f")
    if isinstance(value, dict):
        items = sorted(((str(key), item) for key, item in value.items()), key=lambda pair: pair[0])
        return "{" + ", ".join(f"{json.dumps(key, ensure_ascii=False)}: {_json_text(item)}"
                                for key, item in items) + "}"
    if isinstance(value, (list, tuple)):
        return "[" + ", ".join(_json_text(item) for item in value) + "]"
    return json.dumps(value, ensure_ascii=False)


def record_pf_attempt(conn, identity, pf_json, *, refused, ended_at, messages, run_id=None, extras=None):
    """PF R3: write one PF attempt row inside the caller's transaction; return the generated id.

    `identity` carries exactly the `_start` arguments (`slice, phase, seat, model, project_id, command, cwd,
    log, now, override_reason, actor, seat_address, harness_ref`). An authorization is an executed row (PX8
    `kind` `seat`) with a null `ended_at`; a refusal is an ended `refusal` row with exit 2, verdict `blocked` and
    its first full prefixed message (truncated to 200 characters) as `verdict_line`. No printing, no process
    action, no containment state, and no caller-supplied JSON shape is trusted beyond serialization.

    The host runner supplies the `run_id` it already allocated an area for, and `extras` (PX8 §11 columns such
    as `host_platform`, `runner_pid`, `refusal_reason`) written on the same row; both default to none.

    F5: the caller must already own a transaction. Outside one every statement autocommits and a failure can
    leave the identity row behind with no `kind`, so this raises `RuntimeError` before writing.

    cr-1 pm answers minor 2 (Task 6): a `Decimal` in the payload (the exact estimate) is written as an exact
    JSON number by `_json_text`, never as a float fit decision and never as a quoted string.
    """
    if not conn.in_transaction:
        raise RuntimeError("record_pf_attempt must run inside a caller-owned transaction")
    if refused and ended_at is None:
        raise ValueError("a PF refusal needs an ended_at")
    run_id = _start(conn, identity["slice"], identity["phase"], identity["seat"], identity["model"],
                    identity["project_id"], identity["command"], identity["cwd"], identity["log"],
                    identity["now"], identity.get("override_reason"), identity.get("actor"),
                    identity.get("seat_address"), identity.get("harness_ref"), run_id)
    payload = _json_text(pf_json)
    if refused:
        line = messages[0][:200] if messages else None
        conn.execute("UPDATE seat_runs SET kind='refusal', pf_json=?, ended_at=?, exit_code=2, verdict='blocked',"
                     " verdict_line=? WHERE id=?", (payload, ended_at, line, run_id))
    else:
        conn.execute("UPDATE seat_runs SET kind='seat', pf_json=? WHERE id=?", (payload, run_id))
    if extras:
        columns = list(extras)
        conn.execute(f"UPDATE seat_runs SET {', '.join(f'{column}=?' for column in columns)} WHERE id=?",
                     tuple(extras[column] for column in columns) + (run_id,))
    return run_id


def pf_basis_reasons(conn, project_id, model, phase, basis):
    """PF R6: `{code,message}` reasons for a `--basis` value; no mutation, errors propagate.

    A named basis must be an ended executed run of exactly this model in this project (any phase/slice, any
    verdict). `first-of-kind` passes only when this project has no ended executed row of the model and the
    requested phase in any slice. Conflicts name the earliest matching row by `(started_at,id)`.
    """
    if basis == "first-of-kind":
        row = conn.execute("SELECT id FROM seat_runs WHERE project_id IS ? AND model=? AND phase=?"
                           " AND ended_at IS NOT NULL AND " + _executed(conn) +
                           " ORDER BY started_at, id LIMIT 1", (project_id, model, phase)).fetchone()
        if row is None:
            return []
        return [{"code": "basis", "message": f"P2: first-of-kind conflicts with run {row['id']}"}]
    row = conn.execute("SELECT id FROM seat_runs WHERE id=? AND project_id IS ? AND model=?"
                       " AND ended_at IS NOT NULL AND " + _executed(conn), (basis, project_id, model)).fetchone()
    if row is not None:
        return []
    return [{"code": "basis", "message":
             f"P2: basis {basis} is not an ended executed run of model {model} in this project"}]


def pf_containment_reasons(conn, project_id, slice, cutoff):
    """PF R8: `{code,message}` reasons for every ended executed post-cutoff run in this project and slice.

    A fresh ordered read, never cached: the caller repeats it immediately before spawn so a completion already
    committed by that read is included. Only rows with `started_at` strictly greater than the cutoff and a
    non-null `ended_at` are selected; open rows of any age, refusals, pm rows and other projects/slices are
    excluded without any PID, process or liveness probe. A ledger error is a `ledger` reason, never a pass.
    """
    try:
        rows = conn.execute("SELECT id, containment FROM seat_runs WHERE project_id IS ?"
                            " AND slice=? AND started_at>? AND ended_at IS NOT NULL AND " + _executed(conn) +
                            " ORDER BY started_at, id", (project_id, slice, cutoff)).fetchall()
    except sqlite3.Error as error:
        return [{"code": "ledger", "message": f"P4: cannot read containment history: {error}"}]
    reasons = []
    for row in rows:
        if row["containment"] == "pass":
            continue
        state = row["containment"] if row["containment"] in ("fail", "error") else "missing"
        reasons.append({"code": "containment",
                        "message": f"P4: run {row['id']} containment is {state}; "
                                   f"run anjir seat-run-check {row['id']}"})
    return reasons


def pf_check_target(conn, project_id, run_id):
    """PF R9: the one eligible target row for `seat-run-check`, or `ValueError` without writing.

    The row must be an ended executed seat run of this project with exactly one matching identity. An unknown,
    foreign-project, refusal, pm or still-active row is rejected here, before any PX8 query, so a zero or
    unrelated selection can never become a vacuous pass.
    """
    rows = conn.execute("SELECT * FROM seat_runs WHERE id=? AND project_id IS ?", (run_id, project_id)).fetchall()
    if len(rows) != 1:
        raise ValueError(f"run {run_id} is not a recorded seat run of this project")
    row = rows[0]
    if db._col(row, "kind") not in (None, "seat"):   # PX8 §11: NULL (legacy) or `seat` is an executed run
        raise ValueError(f"run {run_id} is not an executed seat run")
    if row["ended_at"] is None:
        raise ValueError(f"run {run_id} has not ended")
    return dict(row)


CONTAINMENT_STATES = ("pass", "fail", "error")
CONTAINMENT_DETAIL_LIMIT = 2000


def store_containment(conn, run_id, state, checked_at, detail):
    """PF R9: atomically replace one row's containment mark, time and bounded diagnostic.

    Only `pass`/`fail`/`error` are accepted; no owner/tag/report/force input exists. The detail is escaped to
    one physical line and bounded to 2000 characters before it is stored, and the caller's own transaction is
    used when one is open so a failure cannot leave a half-written mark.
    """
    if state not in CONTAINMENT_STATES:
        raise ValueError(f"unknown containment state {state}")
    # One shared escaper, imported at call time: preflight also resolves seat_runs lazily, so neither module
    # owns a second, subtly different spelling of "one physical line".
    from . import preflight
    detail = preflight.one_line(detail)[:CONTAINMENT_DETAIL_LIMIT]
    sql = "UPDATE seat_runs SET containment=?, containment_checked_at=?, containment_detail=? WHERE id=?"
    values = (state, checked_at, detail, run_id)
    if conn.in_transaction:
        conn.execute(sql, values)
        return
    with db.tx(conn):
        conn.execute(sql, values)


def union_minutes(intervals):
    """Minutes covered by the union of (start, end) second pairs; parallel runs count once."""
    total, cur_s, cur_e = 0.0, None, None
    for s, e in sorted(intervals):
        if cur_e is None or s > cur_e:
            if cur_e is not None:
                total += cur_e - cur_s
            cur_s, cur_e = s, e
        else:
            cur_e = max(cur_e, e)
    if cur_e is not None:
        total += cur_e - cur_s
    return total / 60


def _mins(r):
    return (r["ended_at"] - r["started_at"]) / 60


def _block(rs):
    done = [r for r in rs if r["ended_at"] is not None]
    return {"runs": len(rs), "open": len(rs) - len(done),
            "counts": [sum(r["verdict"] == v for r in done) for v in _VERDICTS],
            "active": union_minutes([(r["started_at"], r["ended_at"]) for r in done]),
            "wall": (max(r["ended_at"] for r in done) - min(r["started_at"] for r in done)) / 60 if done else None,
            "minutes": sum(_mins(r) for r in done)}


def _reason_text(pf_json):
    """PF R3: `P1: tmpdir`-style one-line summary of a stored payload's failed reasons, for the refusal table.

    Only `fail` checks render a reason cell: cr-1 pm answers minor 4 keeps an inactive P4 without reasons, so
    an `inactive` (or any other non-fail) check contributes nothing here.
    """
    try:
        payload = json.loads(pf_json or "{}")
    except (TypeError, ValueError):
        return "unreadable pf_json"
    out = []
    for check in payload.get("checks") or []:
        if not isinstance(check, dict) or check.get("state") != "fail":
            continue
        for reason in check.get("reasons") or []:
            if not isinstance(reason, dict):
                continue
            out.append(f"{check.get('id')}: {reason.get('code')}: {reason.get('message')}")
    return ", ".join(out) or "none"


def _cell_text(value):
    """Escape table and control text: one physical line, `|` escaped for a markdown cell."""
    return "".join(ch if ch.isprintable() else f"\\x{ord(ch):02x}" for ch in str(value)).replace("|", "\\|")


def report_data(conn, slice):
    """R6-R7 numbers for one slice: rows ordered by (started_at, id), header values, per-phase and per-group blocks.

    PF R3: execution figures come from executed rows only; PF refusals are returned separately as `refusals` so
    they never contribute harness minutes, verdicts or open counts."""
    try:
        rows = [dict(r) for r in conn.execute("SELECT * FROM seat_runs WHERE slice=? ORDER BY started_at, id",
                                              (slice,))]
        for row in rows:
            row["override_reason"] = db._col(row, "override_reason")
            row["kind"] = db._col(row, "kind")  # PX8 §11: NULL (legacy) or `seat` is an executed run
    except sqlite3.OperationalError as e:  # an old database opened read-only has no seat_runs table yet
        if "no such table" not in str(e):  # cr-1 finding 3: a locked or malformed database is not "no rows"
            raise
        rows = []
    # PF refusals carry `pf_json`; PX8's own refusals (guard, preflight, sandbox) never did and stay out of the
    # report exactly as before the merge, as do PM-session rows.
    refusals = [r for r in rows if r["kind"] == "refusal" and r.get("pf_json") is not None]
    rows = [r for r in rows if r["kind"] in (None, "seat")]
    done = [r for r in rows if r["ended_at"] is not None]
    wall = (max(r["ended_at"] for r in done) - min(r["started_at"] for r in rows)) / 60 if done else None
    keys = sorted({(r["phase"], r["seat"], r["model"]) for r in rows}, key=lambda k: (PHASES.index(k[0]), k[1], k[2]))
    return {"rows": rows, "refusals": refusals, "projects": len({r["project_id"] for r in rows}),
            "first": min((r["started_at"] for r in rows), default=None),
            "last": max((r["ended_at"] for r in done), default=None),
            "wall": wall, "total": {**_block(rows), "wall": wall},
            "phases": [(p, _block([r for r in rows if r["phase"] == p])) for p in PHASES],
            "groups": [(k, _block([r for r in rows if (r["phase"], r["seat"], r["model"]) == k])) for k in keys]}


def _cells(*c):
    return "| " + " | ".join(str(x) for x in c) + " |"


def _sep(n):
    return _cells(*["---"] * n)


def _t(x):
    return "—" if x is None else time.strftime("%Y-%m-%d %H:%M", time.localtime(x))


def _f(x):
    return "—" if x is None else f"{x:.1f}"


def report_text(conn, slice):
    """R6: markdown report as (rc, text); no trailing newline. The `anjir metrics` arm prints it."""
    if not SLICE_RE.fullmatch(slice):
        return 2, f"anjir: metrics: invalid slice {slice}"
    d = report_data(conn, slice)
    if not d["rows"] and not d["refusals"]:
        return 1, f"slice {slice}: no seat runs"
    t = d["total"]
    out = [f"# Seat runs: {slice}", "",
           f"Runs: {t['runs']} (open: {t['open']}). Projects: {d['projects']}. First start: {_t(d['first'])}. "
           f"Last end: {_t(d['last'])}. Wall: {_f(d['wall'])} min. Times: {time.strftime('%Z')}.", "",
           "## Per phase", "",
           _cells("Phase", "Runs", "Active min", "Wall min", *_VERDICTS, "open"), _sep(10)]
    for name, b in d["phases"] + [("total", t)]:
        out.append(_cells(name, b["runs"], _f(b["active"]), _f(b["wall"]), *b["counts"], b["open"]))
    out += ["", "## Per seat and model", "",
            _cells("Phase", "Seat", "Model", "Runs", "Min", *_VERDICTS, "open"), _sep(11)]
    for (p, s, m), b in d["groups"]:
        out.append(_cells(p, s, m, b["runs"], _f(b["minutes"]), *b["counts"], b["open"]))
    out += ["", "## Runs", "",
            _cells("Id", "Phase", "Seat", "Model", "Start", "End", "Min", "Exit", "Verdict", "Verdict line", "Override"), _sep(11)]
    for r in d["rows"]:
        fin = r["ended_at"] is not None
        out.append(_cells(r["id"], r["phase"], r["seat"], r["model"], _t(r["started_at"]), _t(r["ended_at"]), _f(_mins(r)) if fin else "—", r["exit_code"] if fin else "—", r["verdict"] if fin else "open", (r["verdict_line"] or "")[:80].replace("|", "\\|"), (r["override_reason"] or "").replace("|", "\\|")))
    if d["refusals"]:
        out += ["", f"Refusals: {len(d['refusals'])}", "", "## PF refusals", "",
                _cells("Id", "Failed checks/reasons"), _sep(2)]
        for r in d["refusals"]:
            out.append(_cells(r["id"], _cell_text(_reason_text(r.get("pf_json")))))
    return 0, "\n".join(out)
