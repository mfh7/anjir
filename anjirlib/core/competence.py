"""COMPETENCE: labels, the immutable result events and their automatic writers.

An event is one append-only row of `competence_events` (ledger table, see db.SCHEMA). Automatic events (`run`,
`review`) are written by `seat_runner._close_run` inside the run-close transaction; this module owns the rules
for which events a close writes, the machine id every event carries, and the reader that tolerates a ledger
that predates the table. Standing, ceilings and admission are computed from the events elsewhere and are
never stored.
"""
import dataclasses
import json
import os
import re
import sqlite3
import types
import uuid

from anjirlib.core import preflight, seat_names, seat_runs

STACK_RE = re.compile(r"[a-z][a-z0-9-]{0,19}")
TIERS = ("low", "mid", "high")
LABEL_KEYS = ("stack", "tier")

TABLE = "competence_events"
EVENT_FIELDS = ("id", "machine", "at", "kind", "actor", "model", "stack", "tier", "project_id", "source",
                "result", "slice", "phase", "seat", "seat_run", "subject_run", "by", "detail")

DEVELOP_PHASE = "develop"
# The phases after `develop` are the review phases (first-pass, code-review, qa).
REVIEW_PHASES = seat_runs.PHASES[seat_runs.PHASES.index(DEVELOP_PHASE) + 1:]
# The seats whose verdict says how a develop result held up (canonical ids; a stored row's spelling is
# resolved through `seat_names.canonical` before it is compared).
REVIEW_SEATS = ("code-reviewer", "behavior-verifier")
assert set(REVIEW_SEATS) <= set(seat_names.CANONICAL_SEATS)
REVIEW_VERDICTS = ("ok", "blocking")
RUN_RESULTS = {"ok": "ok", "blocked": "fail", "blocking": "fail", "error": "neutral", "none": "neutral"}
AUTOMATIC_BY = "runner"
MACHINE_FILE = "machine-id"
_MACHINE_RE = re.compile(r"[0-9a-f]{32}")
SAVEPOINT = "competence_append"


# -- labels (R1) -------------------------------------------------------------------------------------------

def label_problem(competence):
    """The reason a runner payload's `competence` value is malformed, or None when it is exactly a valid
    `{stack, tier}` object."""
    if (not isinstance(competence, dict) or set(competence) != set(LABEL_KEYS)
            or not isinstance(competence["stack"], str) or not STACK_RE.fullmatch(competence["stack"])
            or competence["tier"] not in TIERS):
        return ("run payload field competence must be an object with exactly stack ([a-z][a-z0-9-]{0,19}) "
                "and tier (low, mid or high)")
    return None


def labels_from_args(stacks, tiers):
    """`(competence, error)` for the CLI's repeated `--stack`/`--tier` values.

    Both or neither: neither gives `(None, None)`; one alone, a repeat of either, a bad tier or a bad stack
    give `(None, one-line error)`."""
    if len(stacks) > 1:
        return None, "--stack given twice"
    if len(tiers) > 1:
        return None, "--tier given twice"
    if bool(stacks) != bool(tiers):
        return None, "--stack and --tier go together: give both or neither"
    if not stacks:
        return None, None
    stack, tier = stacks[0], tiers[0]
    if not isinstance(stack, str) or not STACK_RE.fullmatch(stack):
        return None, f"--stack needs a name matching [a-z][a-z0-9-]{{0,19}} (got {stack!r})"
    if tier not in TIERS:
        return None, f"--tier needs one of {', '.join(TIERS)} (got {tier!r})"
    return {"stack": stack, "tier": tier}, None


# -- reading -----------------------------------------------------------------------------------------------

def read_events(conn):
    """Every event as a dict, ordered by (`at`, `id`). A ledger without the table has no events and no
    error (R2), so a read-only reader of an unmigrated ledger works."""
    if conn.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (TABLE,)).fetchone() is None:
        return []
    columns = ", ".join(f'"{name}"' for name in EVENT_FIELDS)
    rows = conn.execute(f'SELECT {columns} FROM {TABLE} ORDER BY at, id').fetchall()
    return [dict(zip(EVENT_FIELDS, tuple(row))) for row in rows]


# -- machine id --------------------------------------------------------------------------------------------

class MachineIdError(Exception):
    pass


def machine_path(conn):
    """`machine-id` beside the ledger file this connection serves. The one place that decides the path, so the
    runner and the CLI writers can never use two ids for one ledger."""
    files = [row[2] for row in conn.execute("PRAGMA database_list") if row[1] == "main"]
    if not files or not files[0]:
        raise MachineIdError("the ledger has no file, so there is no machine-id beside it")
    return os.path.join(os.path.dirname(os.path.abspath(files[0])), MACHINE_FILE)


def _read_machine(path):
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    fd = os.open(path, flags)
    try:
        text = os.read(fd, 256).decode("ascii", "replace").strip()
    finally:
        os.close(fd)
    if not _MACHINE_RE.fullmatch(text):
        raise MachineIdError(f"{path} does not hold a machine id")
    return text


def machine_id(conn):
    """The ledger's machine id: read from `machine-id` beside the ledger, created once (random 128-bit hex,
    mode 0600) when absent. Raises `MachineIdError` when it cannot be read or created. Call it before the
    write transaction opens."""
    path = machine_path(conn)
    try:
        return _read_machine(path)
    except FileNotFoundError:
        pass
    except OSError as error:
        raise MachineIdError(f"{path}: {error.strerror or error}") from error
    value = uuid.uuid4().hex
    temporary = f"{path}.{os.getpid()}.{uuid.uuid4().hex[:8]}.tmp"
    try:
        fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        try:
            os.fchmod(fd, 0o600)
            os.write(fd, (value + "\n").encode("ascii"))
        finally:
            os.close(fd)
        try:
            os.link(temporary, path)  # atomic create-once: a racing creator wins and both read its value
        except FileExistsError:
            pass
        finally:
            os.unlink(temporary)
        return _read_machine(path)
    except OSError as error:
        raise MachineIdError(f"{path}: {error.strerror or error}") from error


# -- writing -----------------------------------------------------------------------------------------------

_INSERT = ("INSERT {mode} INTO " + TABLE + "(" + ", ".join(f'"{name}"' for name in EVENT_FIELDS) + ") VALUES("
           + ", ".join("?" for _ in EVENT_FIELDS) + ")")


def new_event(**fields):
    """A full event dict with a fresh random id; unnamed fields are NULL."""
    unknown = set(fields) - set(EVENT_FIELDS)
    if unknown:
        raise ValueError(f"unknown event fields: {', '.join(sorted(unknown))}")
    event = {name: None for name in EVENT_FIELDS}
    event["id"] = uuid.uuid4().hex
    event.update(fields)
    return event


def insert_event(conn, event, *, ignore=True):
    """Append one event inside the caller's transaction. `ignore` (the automatic and merge path) uses
    `INSERT OR IGNORE`; the return value says whether a row was added."""
    sql = _INSERT.format(mode="OR IGNORE" if ignore else "")
    cursor = conn.execute(sql, tuple(event[name] for name in EVENT_FIELDS))
    return cursor.rowcount > 0


def _executed(alias=""):
    return seat_runs.executed_predicate(alias)


def close_wants_events(conn, run_id, verdict):
    """True when closing this run could write an event: an executed labelled `develop` row that has an actor,
    or an executed labelled review by a review seat with a verdict of `ok` or `blocking`. Read before the
    close transaction, so a run that cannot write one never touches the machine id."""
    try:
        row = conn.execute(f"SELECT phase, seat, actor, stack, tier FROM seat_runs WHERE id=? AND {_executed()}",
                           (run_id,)).fetchone()
    except sqlite3.Error:
        return False
    if row is None or row[3] is None or row[4] is None:
        return False
    phase, seat, actor = row[0], row[1], row[2]
    if phase == DEVELOP_PHASE:
        return actor is not None
    return (phase in REVIEW_PHASES and seat_names.canonical(seat) in REVIEW_SEATS
            and verdict in REVIEW_VERDICTS)


def _run_row(conn, run_id):
    return conn.execute(f"SELECT id, slice, phase, seat, model, project_id, actor, stack, tier, started_at, "
                        f"ended_at, verdict FROM seat_runs WHERE id=? AND {_executed()}", (run_id,)).fetchone()


def _minutes(row, ended):
    return round((ended - row["started_at"]) / 60, 3)


def close_events(conn, run_id, ended, machine):
    """The automatic events the close of RUN_ID writes (dicts), read from the ledger as it stands inside the
    close transaction (the run row already holds its verdict)."""
    row = _run_row(conn, run_id)
    if row is None or row["stack"] is None or row["tier"] is None:
        return []
    verdict = row["verdict"]
    seat = seat_names.canonical(row["seat"])
    base = dict(machine=machine, at=ended, stack=row["stack"], project_id=row["project_id"],
                slice=row["slice"], phase=row["phase"], seat=seat, seat_run=run_id, by=AUTOMATIC_BY)
    if row["phase"] == DEVELOP_PHASE:
        if row["actor"] is None:
            return []
        return [new_event(kind="run", actor=row["actor"], model=row["model"], tier=row["tier"],
                          source="real-task", result=RUN_RESULTS.get(verdict, "neutral"),
                          detail=json.dumps({"minutes": _minutes(row, ended)}, sort_keys=True), **base)]
    if (row["phase"] not in REVIEW_PHASES or seat not in REVIEW_SEATS or verdict not in REVIEW_VERDICTS):
        return []
    previous = None
    for candidate in conn.execute(
            f"SELECT id, seat, started_at FROM seat_runs WHERE project_id IS ? AND slice=? AND stack=? "
            f"AND id!=? AND ended_at IS NOT NULL AND {_executed()} AND phase IN ({','.join('?' * len(REVIEW_PHASES))}) "
            f"AND verdict IN ({','.join('?' * len(REVIEW_VERDICTS))}) "
            f"AND (started_at < ? OR (started_at = ? AND id < ?)) ORDER BY started_at DESC, id DESC",
            (row["project_id"], row["slice"], row["stack"], run_id, *REVIEW_PHASES, *REVIEW_VERDICTS,
             row["started_at"], row["started_at"], run_id)):
        if seat_names.canonical(candidate["seat"]) in REVIEW_SEATS:
            previous = candidate
            break
    window = conn.execute(
        f"SELECT id, actor, tier, model, ended_at FROM seat_runs WHERE project_id IS ? AND slice=? AND stack=? "
        f"AND phase=? AND ended_at IS NOT NULL AND actor IS NOT NULL AND tier IS NOT NULL AND {_executed()} "
        f"AND ended_at <= ? AND (? IS NULL OR ended_at > ?) ORDER BY ended_at, id",
        (row["project_id"], row["slice"], row["stack"], DEVELOP_PHASE, row["started_at"],
         None if previous is None else previous["started_at"],
         None if previous is None else previous["started_at"])).fetchall()
    latest = {}
    for develop in window:  # ordered by (ended_at, id), so the last of a pair is its latest run
        latest[(develop["actor"], develop["tier"])] = develop
    result = "ok" if verdict == "ok" else "fail"
    detail = json.dumps({"minutes": _minutes(row, ended), "review_phase": row["phase"]}, sort_keys=True)
    return [new_event(kind="review", actor=actor, model=develop["model"], tier=tier, source="review",
                      result=result, subject_run=develop["id"], detail=detail, **base)
            for (actor, tier), develop in sorted(latest.items())]


def append_close_events(conn, run_id, ended, machine):
    """Append the close events of RUN_ID inside the caller's open transaction, under a savepoint so that a
    failure rolls back the events alone. Returns None, or one diagnostic reason; never raises."""
    try:
        conn.execute(f"SAVEPOINT {SAVEPOINT}")
    except sqlite3.Error as error:
        return str(error)
    try:
        for event in close_events(conn, run_id, ended, machine):
            insert_event(conn, event, ignore=True)
    except Exception as error:  # noqa: BLE001 -- an event failure must never fail or roll back the run close
        try:
            conn.execute(f"ROLLBACK TO {SAVEPOINT}")
            conn.execute(f"RELEASE {SAVEPOINT}")
        except sqlite3.Error:
            pass
        return str(error) or error.__class__.__name__
    try:
        conn.execute(f"RELEASE {SAVEPOINT}")
    except sqlite3.Error as error:
        return str(error)
    return None


# -- thresholds (R5, R9) -----------------------------------------------------------------------------------

SOURCES = ("calibration", "review", "real-task", "production-defect")  # weight order, lowest first
KIND_SOURCE = {"run": "real-task", "review": "review", "calibration": "calibration",
               "defect": "production-defect"}
CELL_KINDS = tuple(KIND_SOURCE)  # the kinds that are evidence for one (actor, stack, tier) cell
DAY = 86400.0
REPLAY_BASIS = ".devrun/competence/replay.txt"


@dataclasses.dataclass(frozen=True)
class Thresholds:
    weights: types.MappingProxyType  # source -> weight, strictly increasing in SOURCES order
    half_life_days: float
    proven_n: int
    proven_fail: float
    window: int
    probation_fail: float
    probation_min: int   # fewest non-neutral events in the window before the fail fraction can enter probation
    defect_days: float
    unused_days: float
    retest_n: int
    basis: str


# The one place the numbers live (R5); nothing tunes them elsewhere. The replay (`basis`) is thin: no old run
# carries a stack or a tier, so it only sees develop-to-review pairs per model (4 to 183 pairs; review fail
# fraction 0.33 deepseek, 0.49 terra, 1.00 sol on 5 pairs; the pairs of one model cluster on the same day, median
# spacing 0 days; verdict `none` hides 82% of deepseek develop runs and most openai/* runs). So these values are
# CONSERVATIVE, not fitted:
#   proven_n 15 and proven_fail 0.25: well above the evidence the replay offers (its review fail fractions for
#       the largest models are 0.33 and 0.49), so `proven` needs real-task `ok` runs to dilute review blocks,
#       over many events (events of one slice arrive on the same day, so 15 is several slices);
#   probation_fail 0.5 over the last 10 events: above the 0.33 and 0.49 pair fail fractions the replay shows
#       for models in normal use, so ordinary review blocking does not flap a working actor into probation;
#   probation_min 3 (PM decision 2026-11-02): a lone failure is not a verdict; the fraction needs at least 3
#       non-neutral events in the window before it can enter probation (a `defect` still enters at once);
#   defect_days 60, unused_days 60, retest_n 3: the longest values considered (replay spacing never exceeds
#       10 days), so a defect lingers and a quiet actor has to retest;
#   weights 0.5 / 1 / 2 / 4 and half_life_days 30: strictly increasing as R5 requires; a 30-day half-life keeps
#       one slice's evidence whole and fades it over a quarter.
# Reopens when any actor reaches `proven_n` real events (spec open question 2).
THRESHOLDS = Thresholds(
    weights=types.MappingProxyType({"calibration": 0.5, "review": 1.0, "real-task": 2.0,
                                    "production-defect": 4.0}),
    half_life_days=30.0, proven_n=15, proven_fail=0.25, window=10, probation_fail=0.5, probation_min=3,
    defect_days=60.0, unused_days=60.0, retest_n=3, basis=REPLAY_BASIS)

# The shipped wildcard baseline (R4): one row per shipped actor, none above `mid`, no wildcard `high`.
BASELINE = types.MappingProxyType({
    "code-writer-high": "mid", "code-writer-cloud": "mid", "code-writer-mid": "mid", "code-writer-budget": "mid",
    "code-writer-low": "low", "opus": "mid", "sol": "mid", "terra": "mid", "glm": "mid", "glm-kenari": "mid"})
WILDCARD = "*"
WILDCARD_CAP = "mid"
TIER_INDEX = {tier: index for index, tier in enumerate(TIERS)}


def declare_problem(stack, tier):
    """The reason `declare STACK TIER` is refused by the pure check, or None. `*` is accepted only by
    `declare` and never with `high` (R4)."""
    if tier not in TIERS:
        return f"--tier needs one of {', '.join(TIERS)} (got {tier!r})"
    if stack == WILDCARD:
        return "a wildcard declare is capped at mid: declare high per stack" if tier == "high" else None
    if not isinstance(stack, str) or not STACK_RE.fullmatch(stack):
        return f"--stack needs a name matching [a-z][a-z0-9-]{{0,19}} or * (got {stack!r})"
    return None


def tier_below(tier):
    """The tier just under TIER, or None under `low`."""
    index = TIER_INDEX[tier]
    return TIERS[index - 1] if index else None


def _lower(first, second):
    """The lower of two ceilings (None means no ceiling and is the lowest)."""
    if first is None or second is None:
        return None
    return first if TIER_INDEX[first] <= TIER_INDEX[second] else second


def _key(event):
    return (event["at"], event["id"])


def _ordered(events):
    """The events as a list ordered by (`at`, `id`) with duplicate ids collapsed: the same set in any order,
    with any repeats, gives the same list (R5, R8). An event without `at` or `id` is not evidence."""
    unique = {}
    for event in events:
        if event.get("id") is not None and event.get("at") is not None:
            unique.setdefault(event["id"], event)
    return sorted(unique.values(), key=_key)


def _latest(ordered, actor, kinds, stack=None):
    """The last event of ORDERED for ACTOR whose kind is in KINDS (and, when given, whose stack is STACK)."""
    found = None
    for event in ordered:
        if (event.get("actor") == actor and event.get("kind") in kinds
                and (stack is None or event.get("stack") == stack)):
            found = event
    return found


# -- ceiling (R4) ------------------------------------------------------------------------------------------

def _declared(ordered, actor, stack):
    """`(ceiling, stack_specific)`: the latest stack `declare` for (actor, stack), else the latest wildcard one
    (capped at `mid`), else the baseline row, else None."""
    own = _latest(ordered, actor, ("declare",), stack)
    if own is not None and own.get("tier") in TIER_INDEX:
        return own["tier"], True
    wild = _latest(ordered, actor, ("declare",), WILDCARD)
    if wild is not None and wild.get("tier") in TIER_INDEX:
        return _lower(wild["tier"], WILDCARD_CAP), False
    return BASELINE.get(actor), False


def declared_ceiling(events, actor, stack):
    """R4 declared ceiling of ACTOR for STACK, or None: a claim, not a result."""
    return _declared(_ordered(events), actor, stack)[0]


def ceiling(events, actor, stack, current_model=None, now=None, thresholds=THRESHOLDS):
    """R4 ceiling of ACTOR for STACK, or None. The declared ceiling, except that `high` is also permitted when
    no stack-specific `declare` exists and the cell (actor, stack, high) is `proven` for CURRENT_MODEL at NOW
    (skipped when either is not given). A stack-specific declare, including a lowering, is final."""
    ordered = _ordered(events)
    declared, specific = _declared(ordered, actor, stack)
    if (declared is not None and not specific and declared != "high" and current_model is not None
            and now is not None
            and _standing(ordered, actor, current_model, stack, "high", now, thresholds).status == "proven"):
        return "high"
    return declared


# -- standing (R5) -----------------------------------------------------------------------------------------

@dataclasses.dataclass(frozen=True)
class Standing:
    score: object        # weighted fail fraction of the cell's non-neutral events, None when it has none
    status: str          # retired | probation | stale | proven | unproven
    events: int          # non-neutral events of the cell
    neutral: int         # neutral events of the cell
    latest_at: object    # `at` of the cell's latest event, None when it has none


def _source(event):
    return event.get("source") or KIND_SOURCE.get(event.get("kind"))


def _result(event):
    if event.get("kind") == "defect":
        return "fail"
    return event.get("result") if event.get("result") in ("ok", "fail") else "neutral"


def _counts(event, thresholds):
    """True when EVENT is evidence in a fraction: a result of ok or fail and a source with a weight."""
    return _result(event) != "neutral" and _source(event) in thresholds.weights


def _fraction(cell, now, thresholds):
    """Weighted fail fraction of the counted events of CELL, None when there are none."""
    fail = total = 0.0
    for event in cell:
        if not _counts(event, thresholds):
            continue
        age = max(0.0, (now - event["at"]) / DAY)
        weight = thresholds.weights[_source(event)] * 0.5 ** (age / thresholds.half_life_days)
        total += weight
        if _result(event) == "fail":
            fail += weight
    return None if total == 0.0 else fail / total


def _is_retired(ordered, actor):
    last = _latest(ordered, actor, ("retire", "reinstate"))
    return last is not None and last["kind"] == "retire"


def _cell(ordered, actor, stack, tier):
    return [event for event in ordered if event.get("actor") == actor and event.get("stack") == stack
            and event.get("tier") == tier and event.get("kind") in CELL_KINDS]


def _on_probation(cell, current_model, now, thresholds):
    failures = [event for event in cell if _result(event) == "fail"]
    if not failures:
        return False
    latest_fail = _key(failures[-1])
    retests = sum(1 for event in cell if _result(event) == "ok" and event.get("model") == current_model
                  and _key(event) > latest_fail)
    if retests >= thresholds.retest_n:  # the explicit exit wins over any entry condition
        return False
    recent = [event for event in cell if _counts(event, thresholds)][-thresholds.window:]
    fraction = _fraction(recent, now, thresholds)
    if (len(recent) >= thresholds.probation_min and fraction is not None
            and fraction >= thresholds.probation_fail):
        return True
    return any(event.get("kind") == "defect" and (now - event["at"]) / DAY < thresholds.defect_days
               for event in cell)


def _standing(ordered, actor, current_model, stack, tier, now, thresholds):
    cell = _cell(ordered, actor, stack, tier)
    counted = [event for event in cell if _counts(event, thresholds)]
    score = _fraction(cell, now, thresholds)
    parts = dict(score=score, events=len(counted), neutral=len(cell) - len(counted),
                 latest_at=cell[-1]["at"] if cell else None)
    if _is_retired(ordered, actor):
        return Standing(status="retired", **parts)
    if _on_probation(cell, current_model, now, thresholds):
        return Standing(status="probation", **parts)
    if cell:
        retested = sum(1 for event in cell if _result(event) == "ok" and event.get("model") == current_model)
        foreign = any(event.get("model") != current_model for event in cell)
        if ((foreign and retested < thresholds.retest_n)
                or (now - cell[-1]["at"]) / DAY > thresholds.unused_days):
            return Standing(status="stale", **parts)
    real = [event for event in counted if _source(event) != "calibration"]
    if len(real) >= thresholds.proven_n and score is not None and score < thresholds.proven_fail:
        return Standing(status="proven", **parts)
    return Standing(status="unproven", **parts)


def standing(events, actor, current_model, stack, tier, now, thresholds=THRESHOLDS):
    """R5: the `Standing` of the cell (ACTOR, STACK, TIER) at NOW for an actor whose model is CURRENT_MODEL,
    a pure function of the event set (order and duplicate ids do not matter)."""
    return _standing(_ordered(events), actor, current_model, stack, tier, now, thresholds)


def lowest_probation_tier(events, actor, current_model, stack, now, thresholds=THRESHOLDS):
    """The lowest tier at which the cell (ACTOR, STACK, tier) is on probation, or None (R6 step 2). Judged on
    the cell's own events, so a retired actor still reports the probation under it."""
    ordered = _ordered(events)
    for tier in TIERS:
        if _on_probation(_cell(ordered, actor, stack, tier), current_model, now, thresholds):
            return tier
    return None


def merge_events(conn, foreign):
    """R8: add FOREIGN events (dicts, as `read_events` returns them) to the ledger by `INSERT OR IGNORE`; the
    id and the R2 automatic-event index both dedupe. Returns the number of events added."""
    added = 0
    for event in foreign:
        added += bool(insert_event(conn, {name: event.get(name) for name in EVENT_FIELDS}, ignore=True))
    return added


# -- admission (R6) ----------------------------------------------------------------------------------------

def seat_view(effective, seat):
    """`(actors, allowed_models)` of SEAT in an effective configuration, or None when the seat is not
    effective. `actors` are the seat's effective actors in seat-list order as `(actor_id, model)` pairs; an
    actor without a model never matches and is left out."""
    entry = effective.get("seats", {}).get(seat_names.canonical(seat))
    if entry is None:
        return None
    table = effective.get("actors", {})
    pairs = [(actor_id, (table.get(actor_id) or {}).get("model")) for actor_id in entry.get("actors") or []]
    return [pair for pair in pairs if pair[1] is not None], list(entry.get("allowed_models") or [])


@dataclasses.dataclass(frozen=True)
class Candidate:
    actor: str
    model: str
    declared: object          # R4 declared ceiling, None when there is none
    ceiling: object           # R4 ceiling (declared, or `high` through a proven record)
    effective: object         # ceiling lowered below the lowest probation tier, None when nothing is left
    status: str               # standing status of the cell (actor, stack, tier)
    score: object
    latest_at: object
    retired: bool
    probation_tier: object    # lowest probation tier of the stack, None when there is none
    outcome: str              # admit | refuse (the table result, before the same-model rule)
    cause: object             # why this candidate is refused, None when it is admitted
    notice: object            # the admit notice, or None


def _assess(ordered, actor, model, stack, tier, now, thresholds):
    declared, _ = _declared(ordered, actor, stack)
    top = ceiling(ordered, actor, stack, model, now, thresholds)
    retired = _is_retired(ordered, actor)
    low = lowest_probation_tier(ordered, actor, model, stack, now, thresholds)
    effective = top if low is None else _lower(top, tier_below(low))
    cell = _standing(ordered, actor, model, stack, tier, now, thresholds)
    cause = notice = None
    if retired:
        cause = "retired"
    elif low is not None and TIER_INDEX[low] <= TIER_INDEX[tier]:
        cause = f"probation at {low}"
    elif top is None:
        cause = "no ceiling"
    elif effective is None or TIER_INDEX[tier] > TIER_INDEX[effective]:
        cause = ("withdrawn high: needs a stack declare of high or a proven record" if tier == "high"
                 else f"above the ceiling {effective}")
    elif cell.status == "stale" and tier == "high":
        cause = "stale at high: retest due"
    elif cell.status == "stale":
        notice = "retest due"
    elif cell.status == "unproven":
        notice = "no proven record"
    return Candidate(actor=actor, model=model, declared=declared, ceiling=top, effective=effective,
                     status=cell.status, score=cell.score, latest_at=cell.latest_at, retired=retired,
                     probation_tier=low, outcome="refuse" if cause else "admit", cause=cause, notice=notice)


def _blocks(candidate, tier):
    """R6 step 3: a retired candidate, or one on probation at or below TIER, refuses every same-model actor."""
    return candidate.retired or (candidate.probation_tier is not None
                                 and TIER_INDEX[candidate.probation_tier] <= TIER_INDEX[tier])


def _describe(candidate):
    return (f"{candidate.actor} (declared {candidate.declared or 'none'}, effective {candidate.effective or 'none'}, "
            f"status {candidate.status}, cause {candidate.cause or 'none'})")


@dataclasses.dataclass(frozen=True)
class Decision:
    actor: object             # the chosen actor id, None on a refusal
    notices: tuple            # admit notice lines (at most one)
    candidates: tuple         # Candidate of every actor whose model is the requested one, in seat order
    fitting: tuple            # actors of the seat, in any allowed model, that would be admitted
    model: str
    stack: str
    tier: str

    @property
    def admitted(self):
        return self.actor is not None

    def refusal(self, seat):
        """The one-line refusal text: seat, model, stack, tier, each candidate's ceilings, status and cause,
        then the fitting actors. It never names a way around the refusal."""
        head = f"competence: seat {seat} model {self.model} stack {self.stack} tier {self.tier} refused"
        body = ("; ".join(_describe(candidate) for candidate in self.candidates)
                or "no effective actor has this model")
        return f"{head}; candidates: {body}; actors that fit: {', '.join(self.fitting) or 'none'}"


def decide(events, actors, model, stack, tier, now, thresholds, allowed_models):
    """R6 steps 2-4, pure: ACTORS are the seat's effective `(actor_id, model)` pairs in seat-list order and
    ALLOWED_MODELS its `allowed_models`. Candidates are the actors whose model equals MODEL exactly. If any
    candidate is retired or on probation at or below TIER, every candidate is refused; otherwise the first
    candidate the table admits is chosen. `fitting` lists, in seat order, every actor whose model is in
    ALLOWED_MODELS that would be admitted for (STACK, TIER) under the same rules. No I/O."""
    ordered = _ordered(events)
    cache = {}

    def assess(pair):
        if pair not in cache:
            cache[pair] = _assess(ordered, pair[0], pair[1], stack, tier, now, thresholds)
        return cache[pair]

    candidates = [assess(pair) for pair in actors if pair[1] == model]
    blocker = next((candidate for candidate in candidates if _blocks(candidate, tier)), None)
    chosen = None
    if blocker is not None:
        candidates = [candidate if _blocks(candidate, tier) else dataclasses.replace(
            candidate, outcome="refuse", cause=f"same-model actor {blocker.actor} is {blocker.cause}")
            for candidate in candidates]
    else:
        chosen = next((candidate for candidate in candidates if candidate.outcome == "admit"), None)
    fitting = []
    for pair in actors:
        if pair[1] not in allowed_models:
            continue
        group = [assess(other) for other in actors if other[1] == pair[1]]
        if not any(_blocks(candidate, tier) for candidate in group) and assess(pair).outcome == "admit":
            fitting.append(pair[0])
    notices = ()
    if chosen is not None and chosen.notice:
        notices = (f"competence: {chosen.actor} admitted for stack {stack} tier {tier}: {chosen.notice}",)
    return Decision(actor=None if chosen is None else chosen.actor, notices=notices, candidates=tuple(candidates),
                    fitting=tuple(fitting), model=model, stack=stack, tier=tier)


def missing_labels_reason(seat, model):
    """R6 step 1: the refusal text of a `develop` request that carries no `competence` labels."""
    return (f"competence: phase develop needs --stack and --tier (seat {seat} model {model}); "
            f"add both flags to the seat-run request")


# -- reports for `anjir competence` (R7) -------------------------------------------------------------------

def lane(model):
    """The static lane of MODEL: the first matching prefix of `preflight.LANE_PREFIXES`, `?` when none
    matches. No quota is read."""
    return next((name for prefix, name in preflight.LANE_PREFIXES if model.startswith(prefix)), "?")


def _age_days(latest_at, now):
    return None if latest_at is None else max(0.0, (now - latest_at) / DAY)


def fit_report(events, effective, seat, stack, tier, now, thresholds=THRESHOLDS):
    """`(rows, fitting)` for `anjir competence fit`, or None when SEAT is not effective. One row per effective
    actor of the seat (seat-list order): the model, its lane, whether the model is in `allowed_models`, the
    declared and effective ceiling, status, score, age of the cell's latest event and the `decide` outcome for
    that actor's own model. The rows come from `decide` itself, so `fit` and the host refusal cannot differ."""
    view = seat_view(effective, seat)
    if view is None:
        return None
    actors, allowed = view
    rows, fitting = [], ()
    for actor_id, model in actors:
        decision = decide(events, actors, model, stack, tier, now, thresholds, allowed)
        candidate = next(found for found in decision.candidates if found.actor == actor_id)
        if candidate.outcome == "admit" and decision.admitted:
            reason = (candidate.notice or "proven") if decision.actor == actor_id else f"{decision.actor} is chosen first"
        else:
            reason = candidate.cause
        rows.append(dict(actor=actor_id, model=model, lane=lane(model), allowed=model in allowed,
                         declared=candidate.declared, effective=candidate.effective, status=candidate.status,
                         score=candidate.score, age_days=_age_days(candidate.latest_at, now),
                         decision="admit" if candidate.outcome == "admit" and decision.admitted else "refuse",
                         reason=reason, chosen=decision.actor == actor_id))
        fitting = decision.fitting
    return rows, fitting


def show_report(events, actor_models, now, thresholds=THRESHOLDS, actor=None):
    """One row per cell (actor, stack, tier) that has events, for `anjir competence show [ACTOR]`. ACTOR_MODELS
    maps an installation actor id to its current model; an actor not in it is judged on the model of its latest
    event. Each row carries the status, score, counted and neutral events, age and the declared and R4 ceiling."""
    ordered = _ordered(events)
    cells = sorted({(event["actor"], event["stack"], event["tier"]) for event in ordered
                    if event.get("kind") in CELL_KINDS and event.get("actor") is not None
                    and (actor is None or event["actor"] == actor)},
                   key=lambda cell: (cell[0], cell[1] or "", TIER_INDEX.get(cell[2], -1)))
    rows = []
    for cell_actor, stack, tier in cells:
        latest = _latest(ordered, cell_actor, CELL_KINDS)
        model = actor_models.get(cell_actor) or (latest or {}).get("model")
        result = _standing(ordered, cell_actor, model, stack, tier, now, thresholds)
        rows.append(dict(actor=cell_actor, stack=stack, tier=tier, model=model, status=result.status,
                         score=result.score, events=result.events, neutral=result.neutral,
                         age_days=_age_days(result.latest_at, now),
                         declared=_declared(ordered, cell_actor, stack)[0],
                         ceiling=ceiling(ordered, cell_actor, stack, model, now, thresholds)))
    return rows


def write_event(conn, machine, now, kind, actor, model, *, stack=None, tier=None, result=None, project_id=None,
                by, subject_run=None):
    """Append one `declare`, `calibration`, `defect`, `retire` or `reinstate` event for ACTOR inside the
    caller's transaction (a plain INSERT, so a failure is an error, not a silent no-op). Returns the event."""
    source = {"calibration": "calibration", "defect": "production-defect"}.get(kind, "decision")
    event = new_event(machine=machine, at=now, kind=kind, actor=actor, model=model, stack=stack, tier=tier,
                      project_id=project_id, source=source, result=result, subject_run=subject_run, by=by)
    insert_event(conn, event, ignore=False)
    return event
