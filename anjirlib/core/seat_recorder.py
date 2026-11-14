"""PX8 §3/§4 (R2-R4) + PF (R1-R9): the `anjir seat-run` CLI client, its guard adapter and the PF evaluation.

PX8 side: the CLI keeps its own preflight (argument validation, the project identity, the log's existence, the
guard evaluation), snapshots the caller's environment and the absolute served ledger, and sends one framed
request to the host runner. It spawns no child and has no local-spawn fallback (spec §3); every run write
belongs to the runner.

PF side: the pure evaluation of the action-point launch preflight (the four raw inputs, P1-P4, the owned harness
handoff and the pre-spawn recheck) lives here as functions of explicit arguments. The client forwards the four
raw PF inputs in the request (`pf_inputs`); the **runner** calls `evaluate`/`finalize` after it has allocated
the run area and built the final argv/environment, persists the one refusal or authorized row and spawns with
the owned stdin (PF R1, spec A4). Nothing here writes a `seat_runs` row or spawns a child.
"""
import datetime, hashlib, io, os, re, signal, sqlite3, sys, threading, time
from dataclasses import dataclass, field

import anjirlib.core.db as db
import anjirlib.core.preflight as preflight
import anjirlib.core.roster as roster
import anjirlib.core.seat_names as seat_names
import anjirlib.core.seat_runs as seat_runs
import anjirlib.core.sessions as sessions
from anjirlib.core.errors import AnjirError

HARNESS_REF_MAX = 4096  # SO §3.7: one-line text, at most 4096 characters, no NUL/CR/LF

_SIGNALS = (signal.SIGTERM, signal.SIGINT, signal.SIGHUP)
_ENV_NAMES = ("ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_MODEL", "CLAUDE_CODE_SUBAGENT_MODEL", "CLAUDE_CODE_MAX_CONTEXT_TOKENS", "DISABLE_AUTO_COMPACT", "ANJIR_CLAUDE_COMMAND")
# R2: exactly the eleven names above are scrubbed; the explicit `--env` allowlist additionally permits one
# CLAUDE_CONFIG_DIR (whose empty value clears the variable).
ENV_ALLOWED = tuple(_ENV_NAMES) + ("CLAUDE_CONFIG_DIR",)

PF_PREFIX = "anjir: seat-run: pf: "
HEAD_RE = re.compile(r"^[0-9A-Fa-f]{7,40}$")
BASIS_RE = re.compile(r"^r-[0-9a-f]{12}$")
FIRST_OF_KIND = "first-of-kind"
CHECK_IDS = ("input", "P1", "P2", "P3", "P4")
REQUIRED_CHECKS = ("input", "P1", "P2", "P3")


# -----------------------------------------------------------------------------------------------------------
# R1/R2 interfaces: the raw CLI inputs, the launch context, the evaluation result and the test-only seam.
# -----------------------------------------------------------------------------------------------------------
# R2: the raw inputs are a frozen value in the pure preflight module (the CLI builds it there); the recorder
# re-exports the name so a caller can pass either spelling.
PFInput = preflight.PFInput


@dataclass(frozen=True)
class PFContext:
    """The final launch identity PF checks; every base field is already validated by the existing constraints."""
    cwd: str
    log: str
    slice: str
    phase: str
    seat: str
    model: str
    project_id: str | None
    child_env: dict


@dataclass
class PFResult:
    """One authoritative evaluation: the payload, the owned snapshot/handoff and the ordered checks."""
    payload: dict
    snapshot: object
    handoff: object
    checks: list = field(default_factory=list)
    notice: str | None = None

    @property
    def authorized(self):
        """R1: true only when no check failed and every required check completed (P4 may be inactive)."""
        states = {check.id: check.state for check in self.checks}
        return (not any(check.state == "fail" for check in self.checks)
                and all(states.get(name) == "pass" for name in REQUIRED_CHECKS)
                and states.get("P4") in ("pass", "inactive"))


def pf_before_spawn_hook():
    """R7: the production no-op seam between the first identity re-read and the second one.

    It exists so tests can inject a change at the action point. It can never authorize or skip validation: the
    second re-read runs unconditionally afterwards.
    """
    return None


def _utc(now):
    return datetime.datetime.fromtimestamp(now, datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _check(check_id, state, reasons=()):
    return preflight.Check(check_id, state, tuple(reasons))


# -----------------------------------------------------------------------------------------------------------
# R2: the four raw inputs in the fixed order brief, head, estimate, basis, collecting independent errors.
# An input refusal is not a P1/P3 content refusal (spec R2's boundary): an empty *file* is not an empty *value*.
# -----------------------------------------------------------------------------------------------------------
def _brief_reason_index(reasons):
    """R2 order: the brief's reasons come before head, estimate and basis. A read failure is inserted before the
    first head/estimate/basis reason, so it follows the brief's own validation reasons (there are none when the
    read was attempted) and precedes every later input reason."""
    for index, reason in enumerate(reasons):
        if reason.message.startswith(("input: --head", "input: --estimate", "input: --basis",
                                      "input: estimate ")):
            return index
    return len(reasons)


def _input_reasons(inputs):
    """(ordered reasons, resolved brief path or None, parsed estimate or None)."""
    reasons, brief_path, estimate = [], None, None
    if len(inputs.brief_values) > 1:
        reasons.append(preflight.Reason("input", "input: --brief is given twice"))
    elif not inputs.brief_values:
        reasons.append(preflight.Reason("input", "input: --brief is required"))
    elif inputs.brief_values[0] == "":
        reasons.append(preflight.Reason("input", "input: --brief is empty"))
    else:
        value = inputs.brief_values[0]
        path = os.path.abspath(value)
        if not os.path.isfile(path):
            reasons.append(preflight.Reason("input", f"input: --brief {preflight.one_line(value)} "
                                                    "is not a regular file"))
        elif not os.access(path, os.R_OK):
            reasons.append(preflight.Reason("input", f"input: --brief {preflight.one_line(value)} "
                                                    "is not readable"))
        else:
            brief_path = path
    if len(inputs.head_values) > 1:
        reasons.append(preflight.Reason("input", "input: --head is given twice"))
    elif not inputs.head_values:
        reasons.append(preflight.Reason("input", "input: --head is required"))
    elif inputs.head_values[0] == "":
        reasons.append(preflight.Reason("input", "input: --head is empty"))
    elif not HEAD_RE.fullmatch(inputs.head_values[0]):
        reasons.append(preflight.Reason("input", f"input: --head {preflight.one_line(inputs.head_values[0])} "
                                                "is not 7-40 hexadecimal characters"))
    if len(inputs.estimate_values) > 1:
        reasons.append(preflight.Reason("input", "input: --estimate is given twice"))
    elif not inputs.estimate_values:
        reasons.append(preflight.Reason("input", "input: --estimate is required"))
    elif inputs.estimate_values[0] == "":
        reasons.append(preflight.Reason("input", "input: --estimate is empty"))
    else:
        try:
            estimate = preflight.parse_estimate(inputs.estimate_values[0])
        except ValueError as error:
            reasons.append(preflight.Reason("input", f"input: {preflight.one_line(error)}"))
    if len(inputs.basis_values) > 1:
        reasons.append(preflight.Reason("input", "input: --basis is given twice"))
    elif not inputs.basis_values:
        reasons.append(preflight.Reason("input", "input: --basis is required"))
    elif inputs.basis_values[0] == "":
        reasons.append(preflight.Reason("input", "input: --basis is empty"))
    elif not (BASIS_RE.fullmatch(inputs.basis_values[0]) or inputs.basis_values[0] == FIRST_OF_KIND):
        reasons.append(preflight.Reason("input", f"input: --basis {preflight.one_line(inputs.basis_values[0])} "
                                                "is not r-<12 hex> or first-of-kind"))
    return reasons, brief_path, estimate


# -----------------------------------------------------------------------------------------------------------
# R1/R3: the one authoritative evaluation. P1, P2 (basis then reader), P3, P4 in that order, collecting every
# independently evaluable failure; a dependency that cannot be resolved is `not_evaluated`, never a pass.
# -----------------------------------------------------------------------------------------------------------
def _p2_check(conn, context, estimate, basis):
    """R5/R6: the P2 check, its selected-window metadata, the lane and the capacity return code.

    Basis first: a named run must exist in the served ledger, be executed, ended and of exactly this model;
    `first-of-kind` must not conflict. The reader runs only when model, account, estimate and basis all resolve,
    so a suppressed capacity leaves both metadata fields null and never reports a quota success.
    """
    basis_reasons = []
    if basis is not None:
        if context.project_id is None:
            basis_reasons = [preflight.Reason("basis", "P2: no resolvable project for basis "
                                              f"{preflight.one_line(basis)}")]
        else:
            try:
                basis_reasons = [preflight.Reason(item["code"], item["message"])
                                 for item in seat_runs.pf_basis_reasons(conn, context.project_id,
                                                                        context.model, context.phase, basis)]
            except Exception as error:  # a ledger read error fails closed, never as first-of-kind success
                basis_reasons = [preflight.Reason("basis", f"P2: basis {preflight.one_line(basis)} cannot be "
                                                          f"read: {preflight.one_line(error)}")]
    lane, account, lane_env, lane_reasons = preflight.resolve_lane_account(
        context.model, context.child_env, context.cwd)
    reasons = list(basis_reasons) + list(lane_reasons)
    # R2: any unresolved or rejected basis skips the reader entirely (no quota access, no reader latency). The
    # independent basis/lane diagnostics are retained and both capacity fields stay null; this is never a quota
    # success and never a `pass`.
    if estimate is None or basis is None or basis_reasons or lane is None or account is None:
        return _check("P2", "fail" if reasons else "not_evaluated", reasons), [], lane, account, None
    raw = preflight.read_capacity(lane, account, lane_env)
    check, metadata = preflight.capacity_check(raw, now=time.time(), lane=lane, account=account,
                                              estimate=estimate)
    reasons.extend(check.reasons)
    state = "fail" if reasons else "pass"
    return _check("P2", state, reasons), metadata, lane, account, raw.returncode


def _p4_check(conn, context, now):
    """R8: the P4 check and the one-time inactive notice; capable code reads fresh ordered history."""
    capable = preflight.PX8_PF_CONTAINMENT_V1
    try:
        cutoff = db.pf_activation(conn, capable=capable, now=now)
    except AnjirError as error:
        return _check("P4", "fail", [preflight.Reason("containment", preflight.one_line(error))]), None, None
    except Exception as error:  # unreadable/corrupt metadata is a refusal, never inactive success
        return _check("P4", "fail", [preflight.Reason("containment", "P4: cannot read containment activation: "
                                                                     f"{preflight.one_line(error)}")]), None, None
    reasons = []
    if cutoff is not None:
        try:
            reasons = [preflight.Reason(item["code"], item["message"])
                       for item in seat_runs.pf_containment_reasons(conn, context.project_id, context.slice,
                                                                    cutoff)]
        except Exception as error:
            reasons = [preflight.Reason("ledger", "P4: cannot read containment history: "
                                        f"{preflight.one_line(error)}")]
    check, notice = preflight.p4_check(capable=capable, reasons=reasons)
    return check, notice, cutoff


def _payload(context, inputs, checks, snapshot, estimate, basis, metadata, returncode, lane, account,
             observed, handoff, cutoff, now):
    """R3: the exact `pf_json` version-1 object: stable keys, null for every unavailable value, no secrets."""
    head = inputs.head_values[0] if len(inputs.head_values) == 1 else None
    return {
        "version": 1,
        "evaluated_at": _utc(now),
        "brief_path": None if snapshot is None else snapshot.path,
        "brief_sha256": None if snapshot is None else snapshot.sha256,
        "expected_head": head,
        "observed_head": observed.get("observed_head"),
        "cwd": context.cwd,
        "tmpdir": context.child_env.get("TMPDIR"),
        "harness": handoff.harness,
        "model": context.model,
        "lane": lane,
        "account": account,
        "estimate": None if estimate is None else estimate.value,
        "unit": None if estimate is None else estimate.unit,
        "basis": basis,
        "p4_active_since": cutoff,
        "pi_session_dir": handoff.pi_session_dir,
        "capacity_returncode": returncode,
        "capacity_windows": metadata or None,
        "checks": [check.as_dict() for check in checks],
    }


def evaluate(inputs, context, *, conn, now, argv=(), pi=None):
    """R1: evaluate P1-P4 for one launch and return the ordered `PFResult` (no persistence, no spawn).

    P3 owns unsupported harness/model/prompt errors even though the handoff is constructed before P1's text
    check. A check whose inputs are unavailable is `not_evaluated`, never pass; inactive P4 stays `inactive`.
    """
    input_reasons, brief_path, estimate = _input_reasons(inputs)
    # A malformed or repeated basis value is an input refusal, never a P2 basis claim: the P2 basis query only
    # sees a value that passed R2's grammar.
    basis = None
    if len(inputs.basis_values) == 1 and (BASIS_RE.fullmatch(inputs.basis_values[0])
                                          or inputs.basis_values[0] == FIRST_OF_KIND):
        basis = inputs.basis_values[0]

    snapshot = None
    if brief_path is not None:
        try:
            snapshot = preflight.read_brief(brief_path)
        except OSError as error:
            # R3 (cr-2 finding 6): the path passed isfile/access validation but the actual byte read failed (an
            # ordinary disappearance/permission/I/O race). That is an ordered, escaped input refusal naming the
            # brief and the read error, never a refusal with no diagnostic reason.
            snapshot = None
            read_reason = preflight.Reason(
                "input", f"input: --brief {preflight.one_line(inputs.brief_values[0])} cannot be read: "
                         f"{preflight.one_line(error) or error.__class__.__name__}")
            input_reasons.insert(_brief_reason_index(input_reasons), read_reason)
            brief_path = None
    # The input check is built after the read attempt, so a read failure is part of its ordered reasons.
    checks = [_check("input", "fail" if input_reasons else "pass", input_reasons)]

    handoff = preflight.build_handoff(list(argv), model=context.model, snapshot=snapshot, cwd=context.cwd,
                                      env=context.child_env, conn=conn, project_id=context.project_id,
                                      slice=context.slice, seat=context.seat, pi=pi)

    # P1: the final child's TMPDIR, then the checked brief text (unavailable text is not_evaluated).
    checks.append(preflight.p1_check(context.child_env.get("TMPDIR"),
                                     None if snapshot is None else snapshot.data, env=context.child_env))

    # P2: basis, lane/account, then the reader only when everything resolves.
    p2, metadata, lane, account, returncode = _p2_check(conn, context, estimate, basis)
    checks.append(p2)

    # P3: the stored-root/HEAD binding plus the handoff reasons, in one ordered check. A missing or malformed
    # HEAD (or a missing brief) leaves the binding unavailable, so P3 is `not_evaluated` even when the input
    # check already failed; it never claims a completed pass (cr-2 finding 5). Independently evaluable handoff
    # reasons still make it `fail`.
    observed, p3_reasons, dependent = {}, [], False
    if snapshot is None:
        dependent = True
        p3_reasons.extend(reason for reason in handoff.reasons
                          if not (reason.code == "prompt" and "no checked brief" in reason.message))
    else:
        p3_reasons.extend(handoff.reasons)
    head = inputs.head_values[0] if len(inputs.head_values) == 1 else None
    if snapshot is not None and head is not None and HEAD_RE.fullmatch(head):
        bind, observed = preflight.bind_brief_head(
            snapshot=snapshot, cwd=context.cwd, log=context.log, slice=context.slice,
            project_id=context.project_id, expected_head=head, env=context.child_env)
        p3_reasons = list(bind.reasons) + p3_reasons
        observed = bind and observed
    else:
        dependent = True
    checks.append(_check("P3", "fail" if p3_reasons else ("not_evaluated" if dependent else "pass"),
                         p3_reasons))

    # P4: inactive is `inactive` with no reasons, never pass.
    p4, notice, cutoff = _p4_check(conn, context, now)
    checks.append(p4)

    payload = _payload(context, inputs, checks, snapshot, estimate, basis, metadata, returncode, lane,
                       account, observed, handoff, cutoff, now)
    return PFResult(payload=payload, snapshot=snapshot, handoff=handoff, checks=checks, notice=notice)


def finalize(result, context, *, conn, before_spawn_hook):
    """R7/AC20: the pre-spawn identity recheck and the fresh P4 read; returns the same `PFResult`, updated.

    Order is: initial checked snapshot, first re-read, the replaceable hook, second re-read against the original
    snapshot, then one fresh P4 read. Nothing is cached, and a change anywhere refuses without a spawn.
    """
    if not result.authorized:
        return result
    checks = {check.id: check for check in result.checks}
    changed = ()
    for stage in ("first", "second"):
        if stage == "second":
            before_spawn_hook()
        observed = result.payload.get("observed_head")
        changed = preflight.recheck_identity(result.snapshot, context.cwd, observed, env=context.child_env) \
            if result.snapshot is not None else \
            (preflight.Reason("changed", "P3: checked input changed before spawn: brief"),)
        if changed:
            break
    p4, notice, cutoff = _p4_check(conn, context, time.time())
    checks["P4"] = p4
    result.notice = notice
    result.payload["p4_active_since"] = cutoff
    if changed:
        checks["P3"] = _check("P3", "fail", tuple(checks["P3"].reasons) + tuple(changed))
    result.checks = [checks[check_id] for check_id in CHECK_IDS]
    result.payload["checks"] = [check.as_dict() for check in result.checks]
    return result


def refusal_messages(result):
    """R3: one `anjir: seat-run: pf: <reason>` line per failing reason, in check order.

    The unsupported-harness reason is `harness not supported` alone, so the line is `pf: harness not supported`
    without a `P3:` family label; every other reason already carries its family prefix.
    """
    messages = []
    for check in result.checks:
        if check.state != "fail":
            continue
        for reason in check.reasons:
            messages.append(PF_PREFIX + preflight.one_line(reason.message))
    return messages


def _served_roster_path(conn):
    """SO2a §3.5 compatibility helper: the retired roster path. It is no longer a runtime source and is
    not used to recommend file edits; retained for callers that still name it."""
    filename = roster._served_db_filename(conn)
    return os.path.join(os.path.dirname(filename), "roster.toml") if filename else "roster.toml"


def _say(stream, text):
    try:
        print(text, file=stream, flush=True)
    except OSError:
        # cr-1 finding 2: the reader is gone (BrokenPipeError). Point the fd at devnull so the interpreter's
        # exit flush cannot raise again and change the returned status.
        try:
            os.dup2(os.open(os.devnull, os.O_WRONLY), stream.fileno())
        except OSError:
            pass


def _write(stream, text):
    """Write one diagnostic line to a text or binary stream; a broken reader never raises here."""
    try:
        stream.write(text)
    except TypeError:
        stream.write(text.encode("utf-8", "replace"))
    except OSError:
        return
    try:
        stream.flush()
    except (OSError, ValueError):
        pass


def _runner_client():
    """The private socket to the host runner. A seam: every unit test patches this at its fixture endpoint, so
    no test ever reaches the production endpoint (spec §3). There is no local-spawn fallback."""
    import anjirlib.core.seat_runner as seat_runner
    return seat_runner.connect_runner()


def request_run(payload, stdin, stdout, stderr):
    """Spec §3: send one run request over the private socket and consume its exact response frames.

    Execute mode sends exactly three descriptors (stdin/stdout/stderr); refuse mode sends none. The caller's
    signal handlers are preserved, including SIG_IGN, and each received SIGINT/SIGTERM/SIGHUP is forwarded
    once as a connection-owned cancel. The returned status is 128 + the first received signal, else the
    command's raw status (`finished.status`). Nothing about the environment is logged or persisted here.
    """
    import anjirlib.core.seat_runner as seat_runner
    mode = payload.get("mode")
    if mode not in seat_runner.MODES:
        _write(stderr, f"anjir: seat-run: unknown mode {mode!r}\n")
        return 2
    frame = seat_runner.request_frame("run", payload)
    try:
        sock = _runner_client()
    except (OSError, seat_runner.AnjirError) as error:
        # A refuse request has no durable outcome until its `refused` frame arrives.  Its transport failure
        # therefore cannot be presented as an ordinary recorded refusal (spec §4).
        prefix = "refusal not recorded: " if mode == "refuse" else ""
        _write(stderr, f"anjir: seat-run: {prefix}{error}\n")
        return 2
    _announce_build(stderr)
    received = []  # every received signum; status uses received[0]
    pending = []
    run_id = None
    sending = False

    def flush_cancels():
        """Write queued cancel frames without allowing a nested signal to interleave one.

        Python invokes signal handlers in this same main thread, including while send_frame is writing.  A
        nested handler therefore only appends and observes ``sending``; it never waits on state held by the
        interrupted handler or starts a second frame write.  The outer flush drains that append before it
        releases ``sending``.
        """
        nonlocal sending
        if sending or run_id is None:
            return
        sending = True
        try:
            while pending:
                signum = pending.pop(0)
                try:
                    seat_runner.send_frame(sock, seat_runner.request_frame(
                        "cancel", {"run_id": run_id, "signal": int(signum)}))
                except (OSError, seat_runner.AnjirError):
                    pass  # the connection is already gone; the disconnect rule owns the cancellation
        finally:
            sending = False
        # A handler can append immediately after the loop observed an empty queue.  It normally flushes its
        # own entry, but this tail check also covers that narrow interrupted-return ordering.
        if pending:
            flush_cancels()

    def forward(signum, frame_):
        received.append(signum)
        pending.append(signum)
        flush_cancels()

    # A signal handler can only be installed from the main thread. A caller in another thread forwards nothing:
    # the process-wide handler (if any) belongs to the main thread and this call must not steal or restore it.
    main_thread = threading.current_thread() is threading.main_thread()
    old = ({s: signal.signal(s, forward) for s in _SIGNALS if signal.getsignal(s) is not signal.SIG_IGN}
           if main_thread else {})
    try:
        fds = () if mode == "refuse" else tuple(_fds(stdin, stdout, stderr))
        try:
            seat_runner.send_frame(sock, frame, fds)
        except (OSError, seat_runner.AnjirError) as error:
            if mode == "refuse":
                _write(stderr, f"anjir: seat-run: refusal not recorded: {error}\n")
            else:
                _write(stderr, f"anjir: seat-run: runner connection lost: {error}\n")
            return 2
        while True:
            try:
                reply, got = seat_runner.recv_frame(sock, descriptors=0)
            except (OSError, EOFError, seat_runner.AnjirError) as error:
                if mode == "refuse":
                    _write(stderr, f"anjir: seat-run: refusal not recorded: {error}\n")
                else:
                    _write(stderr, f"anjir: seat-run: runner connection lost: {error}\n")
                return 2
            seat_runner.close_fds(got)
            kind = reply["response"]
            body = reply["payload"]
            if kind == "accepted":
                run_id = body["run_id"]
                # The start line can be observed before this frame is handled.  Signals received in that window
                # are already in pending; flush only after acceptance gives each one its connection-owned id.
                flush_cancels()
            elif kind == "diagnostic":
                _write(stderr, str(body.get("text", "")) + "\n")
            elif kind == "refused":
                body = reply["payload"]
                reason = body.get("reason", "refused")
                if isinstance(body.get("lines"), list):
                    # PF R3: the runner already wrote the refusal ID to stdout; stderr carries the full
                    # `anjir: seat-run: pf: ...` diagnostics verbatim, one physical line each.
                    for line in body["lines"]:
                        _write(stderr, str(line) + "\n")
                    return int(body.get("status", 2))
                if str(reason).startswith(seat_runner.ORPHAN_REFUSAL):
                    # spec §4: an unrecordable refusal is an explicit error, not a successful refusal record
                    _write(stderr, f"anjir: seat-run: refusal not recorded: "
                                   f"{str(reason).split(': ', 1)[-1]}\n")
                    return int(body.get("status", 2))
                _write(stderr, f"anjir: seat-run: {reason}\n")
                return int(body.get("status", 2))
            elif kind == "cancelled":
                continue  # this client's own cancel acknowledgement
            elif kind == "finished":
                if received:
                    return 128 + int(received[0])
                return int(body["status"])
            else:
                _write(stderr, f"anjir: seat-run: unexpected frame {kind}\n")
                return 2
    finally:
        for s, h in old.items():
            signal.signal(s, h)
        try:
            sock.close()
        except OSError:
            pass


def _announce_build(stderr):
    """One short line when the installed build is not the one the running runner serves (MP2 revision 4).

    The request is sent either way: this is information for the operator, never a refusal or a retry. An
    uninstalled client, a worktree process and an unknown runner identity all print nothing.
    """
    try:
        import anjirlib.core.seat_runner as seat_runner
        notice = seat_runner.build_notice()
    except Exception:  # noqa: BLE001 -- a notice must never change a launch
        return
    if notice:
        _write(stderr, notice + "\n")


def _fds(stdin, stdout, stderr):
    """The three descriptor numbers in the spec's exact stdin/stdout/stderr order."""
    return [stdin.fileno(), stdout.fileno(), stderr.fileno()]


# The rules `--override` may bypass (spec §4). `no-project` is deliberately absent: it is a hard refusal now,
# so a refusal naming it must never print the `--override` hint.
_BYPASSABLE = ("model-separation", "no-first-pass", "claude-after-ok", "claude-two-blocks", "no-actor")


def _preflight(argv, slice, phase, seat, model, log, override, env_pairs, harness_ref, brief, task=None):
    """The CLI's own preflight (spec §4: guard evaluation stays before sending; it is not guard ownership).

    Returns `(command, path, parsed, reason)`: the argv list, the absolute log path, the `--env` pairs and the
    first failing reason (or None). Every message keeps its historical text, so an operator's diagnostics and
    the existing tests read the same as before the switch. VERDICT-GUARD C1: an empty or malformed `--task` is
    one of those reasons, so it takes the same recorded-refusal path an empty or unusable `--brief` takes (a
    repeated value stays the CLI's own argument error, exactly like a repeated `--brief`).
    """
    command = list(argv)
    path = os.path.abspath(log)
    reason = seat_runs.validate(slice, phase, seat, model)
    if reason is None and not command:
        reason = "no command"
    if reason is None and not os.path.isdir(os.path.dirname(path)):
        reason = f"log directory missing: {os.path.dirname(path)}"
    parsed, names = [], set()
    if reason is None:
        for pair in env_pairs:
            name = pair.split("=", 1)[0]
            if "=" not in pair or not name or not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", name):
                reason = "--env needs NAME=VALUE"
                break
            if name not in ENV_ALLOWED:
                reason = f"--env name not allowed: {name}"
                break
            if name in names:
                reason = f"--env name given twice: {name}"
                break
            names.add(name)
            parsed.append(tuple(pair.split("=", 1)))
    if reason is None and override is not None and (not (1 <= len(override) <= 200) or "\n" in override or "\r" in override or not override.strip()):
        reason = "--override needs a one-line reason of at most 200 characters"
    if reason is None and harness_ref is not None and (not isinstance(harness_ref, str) or not harness_ref.strip()
            or len(harness_ref) > HARNESS_REF_MAX or any(ch in harness_ref for ch in "\x00\r\n")):
        reason = "--harness-ref needs one non-empty line of at most 4096 characters"
    if reason is None and brief is not None and not isinstance(brief, str):
        reason = "--brief needs a file path"
    if reason is None:
        reason = seat_runs.task_problem(task)  # VERDICT-GUARD C1: an empty or malformed task id
    return command, path, parsed, reason


def _child_env(parsed):
    """Spec §3: the caller's snapshot after the existing eleven removals and the explicit `--env` values.

    The runner overwrites `TMPDIR`, `ANJIR_SEAT_RUN` and Pi session storage itself; the four identity
    variables are never removed (process §2.11). PF R2 additionally allows one explicit `CLAUDE_CONFIG_DIR`
    (an empty value clears it).
    """
    env = dict(os.environ)
    for name in _ENV_NAMES:
        env.pop(name, None)
    for name, value in parsed:
        if value == "" and name == "CLAUDE_CONFIG_DIR":
            env.pop(name, None)  # PF R2: an empty config-dir override clears the variable
        else:
            env[name] = value  # every other name keeps the existing empty-string behaviour
    return env


def _project_of(cwd):
    """Spec §4: the launch's project is the git root's identity only; the log directory never rescues it."""
    try:
        return sessions.project_id(cwd)
    except AnjirError as error:  # SO §3.4: a malformed project file exits 2, no run row
        _say(sys.stderr, f"anjir: {error}")
        return False


def _guard_names(db_path, slice, phase, seat, model, project, task=None):
    """The guard rules the CLI sees before sending (spec §3: guard evaluation stays before the request).

    The runner re-evaluates the same rules inside the insertion transaction; this is a duplicate read of the
    same policy, never a second owner. A ledger that cannot be read is not a preflight refusal: the runner's
    storage validation owns that refusal and its explicit `refusal not recorded` diagnostic.

    VERDICT-GUARD C2: `task` is forwarded, so the CLI's own preflight counts the same per-task Claude history the
    runner will count; without it the whole-slice read is unchanged.
    """
    try:
        conn = db.connect(db_path)
    except (OSError, sqlite3.Error, AnjirError):
        return []
    try:
        return list(seat_runs.guard_rules(conn, slice, phase, seat, model, project, task))
    except sqlite3.Error:
        return []
    finally:
        conn.close()


_RULE_SPLIT = re.compile(r"; (?=" + "|".join(re.escape(name) + ":" for name in
                                             _BYPASSABLE + ("no-project",)) + ")")


def _rule_shaped(reason):
    """Whether the refusal is a guard rule the existing `--override` may bypass (spec §4)."""
    return any(reason.startswith(name + ":") for name in _BYPASSABLE)


def run_seat(argv, slice, phase, seat, model, log, override=None, env_pairs=(), stdin=None, stdout=None,
             stderr=None, harness_ref=None, brief=None, resume_run=None, *, pf_inputs=None, pi_json=False,
             result_root=None, result_file=None, competence=None, task=None):
    """Spec §3/§4: one `anjir seat-run`, through the validated host runner. Never spawns locally.

    The CLI keeps its preflight and sends the result as one framed request: execute mode with the caller's three
    descriptors, or refuse mode with no descriptors when the preflight already knows the run must not start.
    The runner re-evaluates the guards and the actor inside the insertion transaction, so a guard-only
    `--override` is decided there, on the row it writes. `resume_run` (spec §5) names an earlier ended Pi seat
    whose stored effective session directory this run continues; the runner resolves it and grants only that
    directory, so a continuation never infers the directory from this run's own area.

    PF R1/R2: `pf_inputs` carries every raw occurrence of `--brief/--head/--estimate/--basis`; `None` means four
    missing flags, never a compatibility mode. The brief keeps PX8 §4's rules (the client reads and hashes it);
    the head, estimate and basis values travel in the request as `pf_inputs` and are checked by the runner's PF
    evaluation (spec A4), after the existing guards.

    PI-N1 §4: `pi_json`/`result_root`/`result_file` are the optional Pi JSON fields. `pi_json` only records the
    caller's intent; the runner classifies on the harness argv it authorized. The three keys are added to the
    request **only** when one of them was given, so an ordinary launch stays byte-equal.

    COMPETENCE R1: `competence` is `{"stack", "tier"}` when both `--stack` and `--tier` were given (the CLI
    checks them before this call) and `None` otherwise; only then does the request carry the optional key
    `competence`, so an unlabelled request stays byte-identical to the one sent before the slice.

    VERDICT-GUARD C1: `task` is the optional task id the Claude review history guards count by. It is added to
    the request only when given, so a launch that names no task stays byte-equal, and it is null otherwise.
    """
    stdin = sys.stdin if stdin is None else stdin
    stdout = sys.stdout if stdout is None else stdout
    stderr = sys.stderr if stderr is None else stderr
    notice = io.StringIO()
    try:  # ROSTER R2: an explicit old seat name succeeds with a notice and is recorded canonical
        seat = seat_names.resolve_operand(seat, stream=notice)
    except AnjirError as error:
        _say(stderr, f"anjir: seat-run: {error}")
        return 2
    _write(stderr, notice.getvalue())  # the stream may be binary: `_write` handles both
    command, path, parsed, reason = _preflight(argv, slice, phase, seat, model, log, override, env_pairs,
                                              harness_ref, brief, task)
    # Invalid routing metadata and malformed resume ids never select a project or contact the runner.
    if seat_runs.validate(slice, phase, seat, model) is not None:
        _say(stderr, f"anjir: seat-run: {reason}")
        return 2
    malformed_resume = (resume_run is not None and (not isinstance(resume_run, str) or not resume_run.strip()
                                                     or len(resume_run) > 200
                                                     or any(ch in resume_run for ch in "\x00\r\n")))
    if malformed_resume:
        # A malformed id is a CLI argument refusal, never a runner request (spec §5).  A preflight error still
        # owns the diagnostic order, but neither may be submitted with an invalid resume id.
        _say(stderr, f"anjir: seat-run: {reason or '--resume-run needs one run id'}")
        return 2
    cwd = os.getcwd()
    pf_values = {"head": list((pf_inputs or PFInput()).head_values),
                 "estimate": list((pf_inputs or PFInput()).estimate_values),
                 "basis": list((pf_inputs or PFInput()).basis_values)}
    # The launch's identity is a hard refusal and is reported first; the brief is an argument of the launch
    # itself, so its absence is reported once the identity is known to be usable (spec §4).
    project = _project_of(cwd)
    if project is False:
        return 2

    def payload_for(brief_path="", brief_bytes=None):
        body = {"kind": "seat", "slice": slice, "phase": phase, "seat": seat, "model": model,
                "argv": command, "cwd": cwd, "project_id": project, "db_path": os.path.abspath(db.db_path()),
                "log": path, "brief_path": brief_path,
                "brief_sha256": "" if brief_bytes is None else hashlib.sha256(brief_bytes).hexdigest(),
                "env": _child_env(parsed), "env_names": [name for name, _ in parsed], "override": override,
                "harness_ref": harness_ref, "resume_run": resume_run, "guard_rules": [], "actor": None,
                "seat_address": None, "gap_line": None, "pf_inputs": pf_values}
        if pi_json or result_root is not None or result_file is not None:
            # PI-N1 §4: only a caller that asked for Pi JSON evidence adds the keys, so an ordinary request stays
            # byte-equal; the runner accepts them as optional keys and type-checks them.
            body["pi_json"] = bool(pi_json)
            body["result_root"] = result_root
            body["result_file"] = result_file
        if task is not None and seat_runs.task_problem(task) is None:
            # VERDICT-GUARD C1: a valid task id is added to the request, so an untasked launch stays byte-equal.
            # An unusable value never travels: the recorded refusal names it and the row keeps no task.
            body["task"] = task
        if competence is not None:  # COMPETENCE R1: optional key, only when both labels were given
            body["competence"] = {"stack": competence["stack"], "tier": competence["tier"]}
        return body

    def refuse_preflight(text, brief_path="", brief_bytes=None):
        # A known, project-routable CLI refusal has the ordinary seat envelope, but no descriptors or spawn.
        payload = payload_for(brief_path, brief_bytes)
        payload["mode"] = "refuse"
        payload["refusal_reason"] = text
        status, captured = _send(payload, stdin, stdout, stderr)
        _write(stderr, captured)
        return status

    if reason is not None:
        # Only the listed post-routing input refusals have a valid refusal envelope.  In particular a malformed
        # harness reference can contain a NUL and must remain a local CLI argument error.
        if (reason == "no command" or reason.startswith("log directory missing:")
                or reason.startswith("--env ") or reason.startswith("--override ")
                or reason == "--task is empty" or reason.startswith("invalid task ")):
            return refuse_preflight(reason)
        _say(stderr, f"anjir: seat-run: {reason}")
        return 2
    if brief is None:
        return refuse_preflight("--brief FILE is required: every executable launch carries one brief")
    if os.path.lexists(path):
        return refuse_preflight(f"log exists: {path}")
    try:
        with open(brief, "rb") as handle:
            brief_bytes = handle.read()
    except OSError as error:
        return refuse_preflight(f"brief: {error}")
    payload = payload_for(os.path.abspath(brief), brief_bytes)
    rules = _guard_names(payload["db_path"], slice, phase, seat, model, project, task)
    if rules and override is None:
        # Spec §3/§4: an already-detected CLI refusal is a refuse-mode request with the same metadata and no
        # descriptors; the runner validates peer/storage and records one ended refusal row, never a spawn.
        payload["mode"] = "refuse"
        payload["refusal_reason"] = "; ".join(f"{rule.name}: {rule.explanation}" for rule in rules)
        status, captured = _send(payload, stdin, stdout, stderr)
        # The runner's refusal text is the single source: the historical `refused:`/hint lines are re-shaped
        # from it, and an unrecordable refusal keeps the explicit error verbatim.
        _write(stderr, captured if "refusal not recorded:" in captured
               else _as_cli_lines(captured, status))
        return status
    payload["mode"] = "execute"
    payload["guard_rules"] = [rule.name for rule in rules]
    # The `--override not needed` line is the runner's: it is decided where the whole rule set (including the
    # actor rule, which this preflight cannot see) is evaluated inside the insertion transaction (spec §3).
    status, captured = _send(payload, stdin, stdout, stderr)
    if captured:
        _write(stderr, _as_cli_lines(captured, status))
    return status


def _as_cli_lines(captured, status):
    """Re-shape the runner's refusal text into the CLI's historical lines.

    A guard rule fired in the insertion transaction (a race the CLI's own preflight could not see): the runner's
    reason is rule-shaped, so the CLI prints `refused: <rule>: ...` and the `--override` hint exactly as before
    the switch. A hard refusal (peer, project, brief, log, ledger, harness, self-test) keeps the runner's own
    sentence, because `--override` cannot bypass it (spec §4).
    """
    prefix = "anjir: seat-run: "
    if status != 2 or not captured.startswith(prefix):
        return captured
    reason = captured[len(prefix):].rstrip("\n")
    if not _rule_shaped(reason):
        return captured
    lines = [f"{prefix}refused: {part}" for part in _RULE_SPLIT.split(reason)]
    lines.append(f"{prefix}not started; --override REASON starts it")
    return "\n".join(lines) + "\n"


def _send(payload, stdin, stdout, stderr):
    """Send one request and return `(status, captured)`: the client's own stderr lines, exactly as written.

    The runner's refusal text is the single source: one `refused` frame carries the reason. The caller decides
    which historical CLI lines to print for it (a rule-shaped reason keeps `refused: <rule>: ...` and the
    `--override` hint; a hard refusal prints the reason alone, because `--override` cannot bypass it, spec §4).
    The sink keeps the caller's real stderr descriptor, because spec §3 sends it to the runner so the runner's
    own diagnostic writes reach the operator.
    """
    sink = _Capture(stderr)
    status = request_run(payload, stdin, stdout, sink)
    return status, sink.text


class _Capture:
    """The caller's stderr with its text recorded: same descriptor, exactly the bytes the client wrote."""

    def __init__(self, stream):
        self.stream = stream
        self.parts = []

    @property
    def text(self):
        return "".join(self.parts)

    def write(self, text):
        self.parts.append(text)
        return len(text)

    def flush(self):
        return None

    def fileno(self):
        return self.stream.fileno()
