Task 4

Consistency with Task 3 (`docs/evidence/px8/dev-3-mutation/plan-ambiguities.md`): the choices below are additive.
The two Task-3 decisions Task 4 touches are kept: `self_test` still reads its project prefix back out of
`expanded["area"]` rather than gaining a parameter, and the Mac `self_test` still runs through the one
`write_profile` writer. Nothing here re-opens a Task-3 choice.

- Plan line 112, `trace_leader_event(line: str, state: dict, argv: list[str]) -> tuple[int | None, bool]`: the
  plan does not say what `state` carries or how an `execve` is matched to `argv`. Resolved: `state["leader_pid"]`
  is the only key the function writes (the caller may add its own), and the match is the **basename of the
  executed program** against `os.path.basename(argv[0])`. A wrapper's argv (a launch prefix around a harness)
  therefore still identifies the harness, and the requested arguments are not required to match one for one.
  `exit_group` is parsed as an ordinary line and is never terminal, as the plan requires; a truncated first
  argument keeps its raw text and cannot match, which is spec §7's "raw, never guessed" rule.

- Plan line 112, `complete_vps(*, backend: object, trace_path: str, argv: list[str], cancelled_at: float | None)
  -> dict`: the plan names no way to observe the bwrap process group or the PID namespace, and the binding brief
  forbids invoking bwrap. Resolved: two new private seams, `_backend_group(backend)` and
  `_namespace_alive(backend)`, both patched by every unit test. `_namespace_alive` reads
  `/proc/<backend pid>/ns/pid` in production, which is the namespace's own lifetime, and a read error is
  **unprovable** (the row stays active), not "gone".

- Plan line 112, "preserve raw command status and 126/127 executable failure semantics": the plan does not say how
  the two interact with a **missing identity**. Resolved: 126/127 with no `execve` ever matching the command is the
  harness executable failing to execute, so it completes the row with that raw status and a diagnostic naming the
  missing identity (spec §8: "Spawn failures retain 126/127 semantics"). Any other status with no identity is an
  identity failure: the bwrap group is killed at its bound and the row stays active (containment 2). An identity
  that **was** learned but whose terminal line never arrived before cancellation completes with the raw status,
  because the pid is attributable and the run was cancelled.

- Plan line 113, "Add `marker_probe(...)` shared with Mac ... VPS invokes separate equivalent bwrap and strace
  **-A**": the plan gives `trace_path: str | None = None` but not what Mac returns when no observer is supplied.
  Resolved: `observe` is optional; without it Mac still writes the ctl profile and runs the marker attempt, and
  reports `marker-missing` with a diagnostic. A missing marker is informational in both branches and never raises,
  so no report condition can change a gate exit (spec §8). The plan's `observe` callback receives
  `{run_id, control, trace_path, profile, argv}` — `trace_path` is `None` on Mac — and returns
  `{marker_seen, diagnostics}` exactly as Task 8's step says.

- Plan line 113, "Mac returns observation/drain result using an injected observer at this boundary": the plan does
  not name the control profile's message. Resolved from spec §6/§8: a control probe/marker profile carries the
  message `anjir:<run>:ctl` and **does not** allow the run's control literal, which is what
  `mac_profile(..., ctl=True)` produces. The ctl profile is written at `run_id + "-marker"` through the same
  `write_profile` writer, so it stays inside the runtime-roots provider and is immutable 0600.

- Plan line 113, "Preserve original trace flags including -s 4096, no writable control bind": the plan does not say
  where the multi-line marker probe source lives. Resolved: `vps_argv` rejects a newline in any argv element
  (spec §6 escaping), so both the VPS self-test probe and the VPS marker probe are written mode 0600 into the run's
  own granted `<area>/self-test/` directory and passed by path. No argv element carries a newline, and the probe
  file is inside a grant the run already has.

- Plan line 112, `vps_capabilities() -> list[str]` ("print unsupported legacy names, reject missing required
  equivalents/options"): the plan does not define a "family". Resolved: `REQUIRED_FAMILIES` groups every traced
  name into the native family it belongs to (`chmod` = chmod/fchmod/fchmodat/fchmodat2, `utimes` =
  utimensat/utimes/futimesat, and so on); a family passes when **any** member is recognized, and a family with no
  recognized member refuses backend setup naming that family. `LEGACY_NAMES` is the subset whose absence is only a
  printed diagnostic because a newer architecture replaced it. `openat2` and `execve` are single-member families,
  so the plan's explicit "missing openat2/execve" refusal is exactly a missing family.

- Plan line 112, `vps_capabilities` option probing: the plan names no probe mechanism and the brief forbids
  invoking strace. Resolved: `_probe_environment()` is a private seam returning `{syscalls, options}`; production
  probes by running the tracer (`-e trace=<set>` for recognition, one run per required option), and every unit test
  injects its own mapping, so no test needs an installed strace or a host option. A probe `OSError` becomes
  `sandbox-unavailable` rather than a silent empty set.

- Plan line 111, "Extend `test_self_test` from Task 3 for injected EROFS/unchanged-sentinel backend results via
  `_run_backend`": the Task-3 probe source hard-coded `EPERM`. Resolved: the probe config now carries `refusal`
  (`EROFS` on VPS, `EPERM` on Mac) and `_probe_failure` compares against it, so one source serves both backends and
  an injected Mac errno on the VPS run still fails. `PROBE_SOURCE` keeps its shape otherwise, so Task 3's
  `passing_probe` fixture only needed the config's `refusal` key read.

- Plan line 111, Count "+1 (`test_vps_completion`)": resolved as exactly one new method in
  `tests/test_seat_sandbox.py` (8 → 9) with every case matrix a `subTest`; the Task-4 additions to `test_self_test`
  are new subtests in the existing method, no new identity. Discovery is 829.

- Plan line 111, "Assert append marker leaves original trace bytes intact": the plan does not say how the marker is
  observed in the trace. Resolved: the marker is "seen" when a complete line of the trace names the control target
  literally; the probe appends (`-A`) so the original bytes are a strict prefix, and the carrier asserts the full
  byte equality `original + appended` plus the unchanged prefix. A truncated path can never match, per spec §7.

- Plan line 111, "Assert ... marker absent stays informational": the plan does not say what a *successful* marker
  probe that leaves no trace line means. Resolved: the VPS marker result is `marker-seen` only when the trace names
  the target; otherwise `marker-missing` with a diagnostic, and a probe exit outside `{0, 1}` adds its stderr as a
  further diagnostic. Neither branch raises and neither is a verdict, so Task 8 can record the marker without a
  report condition changing the exit.
