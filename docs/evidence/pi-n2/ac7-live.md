# PI-N2 AC7 live check (VPS, 2026-11-03 07:17 WIB)

Host `vps-dev`, user `dev`, branch `pi-n2` at `7dc185b`, Pi 1.4.0 with `pi-extension/anjir.ts`, model
`openai/gpt-6.1-sol`, scratch `ANJIR_DB=/tmp/ac7/state.db`, hooks installed by the branch (`anjir gate
--install-hooks`). Driver: `run_ac7.sh` + `ac7_verdict.py` (PM scratch; reviewer side written through
`anjir.send` with the suite's adapter fake, the Pi side is the real session).

Pi ran, in one session: `anjir register --harness pi --name pi-ac7`; the reviewer `rev-ac7` answered
`blocking: AC7 test block` to pi-ac7's request; `git commit -m blocked`; revision + reviewer `OK`;
`git commit -m allowed`.

Result:

```
git log --oneline
f0a9930 allowed
6be74b3 root
sessions: [('pi-ac7', 'pi', '01a19ec4-c233-70c7-a022-5189c0f63337'), ('rev-ac7', 'codex', 't-ac7')]
Pi report: "The first commit was blocked (Git exit 1); the second succeeded (Git exit 0)."
```

The `blocked` commit is absent: the hook refused it for the real Pi session (identity from `PI_SESSION_ID` set by
the extension). After `OK` the commit went through. PASS.

A first run failed in the PM's helper (`module 'anjir' has no attribute 'db'`, then a fake without
`current_model`): no block existed, so both commits passed; that run is not evidence either way. Fixed in the
helper only.

Gates at `7dc185b`: Mac `suite: pass (Ran 2010)`, VPS `suite: pass (Ran 2010)`. A first Mac gate at `14e4580`
failed `test_t32_doctor_findings` (`codex code-mode host: did not start within 5 s`, two suites in parallel on the
Mac); not PI-N2 code, passed on the re-run.
