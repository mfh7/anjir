# Local async activation — successor verification

2026-10-15. Exact request: `PI-LOCAL-ASYNC-ACTIVATE-REFRESH-20261015-01`.

## Deterministic evidence

- Read root AGENTS.md, activation resume, baseline resume/manifest, latest delta and outbox protocol.
- Activation manifest SHA-256 `d8b8f62cb5b0c98b9fc28aa4065d3445a50cafb8d2437ab324e08a6547c86ee6` matches user pin; all 9 listed hashes match.
- Nested RESUME-NOW manifest hash matches activation manifest; all 20 baseline file hashes match. User analysis unchanged. Historical baseline files/manifests not rewritten.
- Environment: `PI_PROVIDER=openai`, `PI_MODEL=gpt-6.1-sol`, session `01a13d3c-3eb8-71ba-bf29-34ea5028a68d`. Native session JSONL header independently matches current session ID/cwd; latest assistant metadata independently reports openai/gpt-6.1-sol. Current session differs from activation source `01a13ced-e990-71ba-bf29-34e855805a15`.
- Actual session tool declarations expose `local_subagent`, `local_async_job`, `local_outbox_watch`, not merely source files. Actual `local_async_job` invocation with `action=list` succeeded: `[]`. Per user's list-only/no-inference constraint, no subagent/watch invocation was made. Thus list execution is proven; subagent provider execution, watcher runtime and automatic completion delivery are NOT independently exercised here. No claim that all three execution paths passed.
- Read exact-ID terminal pointer over SSH; validated fixed report path, request ID binding, local SHA-256, remote SHA-256, and stable pointer reread. Report hash `444e242a6e3c90af7e2973aaa5b86158d2d4b14ade254016efda49e614e1c502` agrees with pointer. Exact report/pointer bytes preserved alongside this note as `PM-LOCAL-ASYNC-ACTIVATE-REFRESH-REPORT.md` and `PM-LOCAL-ASYNC-ACTIVATE-REFRESH-OUTBOX.md`.
- Read full PM report. PM classification is completed **send steps**. Source idle/pane checks, one /new, Luna-to-Sol correction and bootstrap delivery are producer claims. Distinct successor, current Sol metadata, declared tool roster, list invocation and report integrity are successor-checked facts.

## Routing, limits and next action

This was deterministic verification/result collection using scripts, SSH and list-only tool access; no nested model job, provider probe, inference cost or replay. Historical offline test claims were not rerun or promoted to live execution proof. Latest observed coordinator usage snapshot 38,284/272K (~14.1%), plus subsequent tail; not exact live context.

Setup/activation authorization is already granted and is not requested again. Current activation bootstrap/result-collection queue is complete to the list-only boundary. No watcher is needed for this terminal request; none started. No worker pilot, private-input override, credential/config edit, wrapper installation/allow rule, Batch A/F0 or Git effect.

Next action: for the next task already inside an approved public/synthetic input/run/cost envelope, Pi may use the declared local route and validate actual results/usage. No such inference task is authorized by this activation packet; do not invent a pilot. Batch A remains behind its distinct private-input, native-mechanism and allocation/cost gates. Runtime execution of subagent/watch remains untested, not a tool mismatch or a blanket capability success.
