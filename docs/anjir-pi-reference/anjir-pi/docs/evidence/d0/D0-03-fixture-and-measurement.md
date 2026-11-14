# D0-03 — Fixture and measurement investigation (partial)

Updated: 2026-10-13 · Status: **REVIEW / candidate packet proposed, not a frozen fixture or benchmark run**.

No task was executed and no fixture/worktree was created. This is read-only screening to avoid baseline changes and avoid choosing a task whose scope would decide open D0-02 architecture questions. It does not satisfy B-01 or claim a comparative result.

## Pins and inspected state

- CC baseline: local `HEAD`/tag `v0.22.0`, `c2251a40f6bb352189f4544b713933ab107e2afe`; fetched `origin/master` ref `ec86176cb54db7d63407fc8debc9cd5103340779` is not used as the baseline. Neither was checked out or modified in this investigation.
- Repository declares Python `>=3.12`, `dependencies = []` in `pyproject.toml`. This is useful for a low-dependency CC fixture, subject to confirming actual test/runtime prerequisites and supported host environment.
- `tests/fixtures/` currently contains only `zai-quota-null-and-missing.json`; it is provider/quota-specific, not a candidate product task fixture.
- `scripts/quota` launches Claude and other providers and reads configured credentials; `scripts/atria-usage.py` references key files, local client stores, SSH and a remote OmniRoute DB. Exclude these scripts and all live quota/provider paths from any benchmark fixture.
- Existing root suite has many tests, including TCP-bound API tests. Prior F11 evidence records sandbox `PermissionError` on TCP bind while the host gates passed. A fixture must not mistake environment-specific bind denial for product failure; record exact interpreter/permissions and use a host gate if the chosen acceptance requires TCP.
- Read-only scan of root `docs/roadmap.md` finds Seat/Occupancy parked (with cardinality open), future FA/FH rows and backlog items some explicitly marked not approved; it does not supply a new, user-approved bounded feature task suitable for an unconfounded replay. Do not select an unapproved roadmap item or invent a code change as if authorized.
- No baseline mutation, package install, provider call, benchmark session or remote release action took place.

## Candidate strategies

| Candidate | Strength | Main confound/risk | Disposition |
|---|---|---|---|
| Replay a completed historical ANJIR CC slice (e.g. F11 handover) | Very representative process, detailed fixed test gates and review trail. | Exact solution, tests, decisions and acceptance are visible in Git history/review docs; historical task is relatively broad. Agents may retrieve the answer. A repeat would measure answer retrieval as much as workflow. | Do not use as primary matched benchmark; may be used for a code-free workflow rehearsal if answer visibility is disclosed. |
| New, bounded task against a sanitized export of the pinned CC codebase | Best fit to “ANJIR CC baseline”; can use a pure module and no-dependency tests; sanitized history can reduce solution leakage while preserving a source-tree hash. | A newly invented task needs an approved scope and fixed acceptance. Must not choose a Seat/Occupancy or other D0-open design as though it were decided. Reproducing `c2251a4` needs a manifest and proof of byte-equivalent source/test inputs. | **Preferred primary direction**, pending task choice after D0-02 screens candidate surfaces. |
| Small synthetic repository/task | Safest isolation and easiest deterministic blocker/QA fault injection. | Weak external validity for ANJIR CC and the real PM/codebase; cannot alone support a product-quality comparison. | Suitable as a preflight mechanics/control only, explicitly not B-01 outcome evidence. |

## Fixture requirements before freeze

1. Use the same pinned, source-hash-verified project snapshot, task brief, requirements packet, acceptance tests, tool/environment policy and artifact rules in both runs. Give each system an independent clean copy. The CC baseline stays read-only; task changes, test artifacts and logs stay in disposable fixture/worktrees.
2. Prefer an isolated, standard-library-only Python surface that does not require live network, credential access, TCP bind, external services, installation-wide configuration or a release action. Verify the actual selected test command and Python versions before pinning it.
3. Include a fixed blocker/revision scenario that can be adjudicated from an explicit requirement anchor, and a deterministic QA failure/fix case. Document how each is introduced, what the author/reviewer/QA are allowed to see, and how it is scored. Do not inject an undisclosed bug or count a scripted fault as a naturally discovered product failure.
4. Acceptance must check observable behavior and required artifacts, not file count, prose volume, number of agents, or a model's self-reported success. It must exercise no self-approval and the configured user release gate without fabricating a PR, merge or tag.
5. Keep code review/QA independence rules fixed and disclose author/reviewer identities, model/provider and context overlap. The required independence dimensions remain open in D0-02/D-023 and must not be silently chosen here.
6. Pin the base commit, tree/source manifest, task/acceptance revisions, runtime versions, test command, environment and run order before execution. If code history is removed to reduce answer leakage, preserve and publish the exact snapshot hash and document changed metadata.

## Proposed measurement contract (for review, not an observed benchmark)

### Primary: correctness and governance

- Pass/fail each observable acceptance item and each required workflow artifact, with direct evidence links.
- Blocker loop: reviewer finding linked to stated requirement, blocker disposition, author revision, independent re-review result, and proof no downstream phase advanced while blocking.
- QA loop: exact failing test/output, responsible repair, rerun command/result, and confirmation no unrelated acceptance was lost.
- User/release gates: exact action, scope/revision, pending/approved/refused state and evidence; no permission inferred from conversation or previous gate.
- Final artifact/schema correctness, source/test diff scope, baseline/fixture cleanliness and secret/containment audit. A merely settled worker is not accepted work.

### Secondary: effort and runtime (capture only what is actually observed)

- Wall-clock start/end and active time where reliably attributable; intervention count and reason; review/revision rounds; test attempts, retry/stall/timeout events; tool calls and operational dependencies.
- Actual provider, exact model identifier, reasoning/thinking setting, context/session conditions, enabled tools, runtime versions, and any prompt/loadout differences. Do not call distinct tool/context stacks “matched” merely because the model name matches.
- Input/output/cache/other usage fields only when available from the provider/runtime; identify source and whether counts are per request or cumulative. Record price estimates separately from an invoice; absent billed data is **unavailable**, not zero.
- Report each run independently and then the paired comparison. One pair is a workflow demonstration, not a statistically reliable performance or cost claim. Any later aggregation needs multiple independent pairs and a predeclared protocol.

### Confound and validity controls

- Pin evaluation criteria before either run; use independent clean snapshots; do not let the second system see the first run's patch, review notes or wrap. Counterbalance run order if repeated pairs are authorized.
- Same scope and acceptance, not necessarily same prompts or internal runtime mechanism. Preserve actual system-specific required PM/worker loadouts as part of what is measured.
- Record provider outages, sandbox denials, environment drift, manual corrections, hidden-state access and deviations. A blocked measurement is `NOT RUN`/`UNAVAILABLE`, never a fabricated PASS.
- No provider use or comparative run is authorized by this D0 investigation. Real-provider model/cost, fixture and execution approval remain separate.

## Candidate task supplement

[Gap dispositions and test map](D0-dispositions-and-test-map.md) now proposes an exact pure duration-formatting helper task in a disposable sanitized CC snapshot, acceptance examples and disclosed review/QA fault controls. This is a proposal, not an authorized task or selected representative benchmark; weak codebase-integration validity is explicitly recorded. Task choice, acceptance freeze, export verification and actual matched execution remain gates. No task code or fixture export was created.

## Open items / next investigation

- D0-02 must screen candidate pure CC modules against scope, review independence, safety and test constraints before an exact feature/task is proposed. The root roadmap scan also found no already-approved new task; a future benchmark task needs a clearly authorized task brief (or an explicitly synthetic workflow-only preflight).
- Choose one bounded task and write the task packet + acceptance anchors, the known reviewer blocker and the deterministic QA-failure setup; independently challenge the fixture for hidden requirements and answer leakage.
- Verify the pinned-tree export and test command in a disposable location only after the task shape is approved; capture hashes and exact Python/runtime/environment data. No change to the root baseline.
- Decide whether the synthetic project is only a preflight, whether a source-only sanitized CC export is acceptable, and the minimum number/order of future matched runs.
- Do not call B-01 passed until authorized matched executions produce an evidence bundle and the confounds are reported.
