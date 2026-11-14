# D0 local probes — reproducible evidence

Captured: 2026-10-13. Command: `node anjir-pi/scripts/probe-d0-local.mjs` from repo root. Exit **0**; eight named check groups passed on Node **v24.21.0**, Linux **aarch64**. Script is investigation fixture, not product implementation. It creates a fresh OS-temp directory, uses only fixture data, and removes it in `finally`. No install, real provider, HTTP listener, active user session, credentials, Git mutation or package publication.

## Observations

| Check group | Observed result | Limit |
|---|---|---|
| sqlite_transaction_rollback | Transaction rollback preserved original revision | Toy DB, no ANJIR schema |
| sqlite_two_connections_reader_snapshot_writer_lock | Second connection read old committed value during write transaction; concurrent writer refused as locked; committed value became visible | Same process, two connections, not process-crash/concurrent-host proof |
| sqlite_migration_transaction_rollback | Rolled-back ALTER TABLE and user_version left schema/version unchanged | No disk/power loss or migration chain |
| sqlite_backup_reopen_integrity | Built-in backup reopened with committed value; integrity_check `ok`; original reopened with schema version intact; SQLite **3.53.4** | Static fixture; not hot-backup stress, restore-over-live-state or durability proof |
| pi_manual_compaction_success | Hook-provided deterministic summary persisted one compaction; extension events `before → compact` | In-memory Pi session; no summarizer/provider/automatic threshold |
| pi_manual_compaction_cancel | Cancellation rejected compact and appended no compaction; events `before → failed:true` | Fixture cancellation only |
| pi_manual_compaction_empty | Empty extension summary **was accepted and persisted** with success lifecycle | Negative safety observation: ANJIR must validate summary/coverage before returning it |
| pi_output_file_mode | Fixture output file content preserved; mode **0600**; fixture deleted exactly its returned path | Mode on this OS only; no retention policy proved |

Manual compaction hook contexts exposed neither `newSession` nor `waitForIdle` in all three cases (both `undefined`). This supports declared command-context separation; it does not prove every prohibited call's deadlock behavior. Model streams are overridden to throw if called; all compaction content is supplied by the extension. SDK discovery is disabled; settings/session manager are in-memory, auth path disposable, catalog network disabled.

## Provenance supplement

Reproduce fingerprints with `node anjir-pi/scripts/inspect-d0-provenance.mjs` (exit 0, denied root-lock read explicitly reported). Installed package manifests were resolved physically under Pi's pnpm dependency directory (package `exports` does not expose package.json via require.resolve). Direct `require.resolve` attempts failed with `ERR_PACKAGE_PATH_NOT_EXPORTED`; this was a discovery error, not runtime integration failure. `/opt/pi/pnpm-lock.yaml` is unreadable (**EACCES**); no privilege escalation was attempted. Readable virtual-store lock at `/opt/pi/node_modules/.pnpm/lock.yaml` has dependency resolution/integrity and snapshot sections.

| File / package manifest | Version | SHA-256 |
|---|---|---|
| pi-coding-agent package.json | 1.2.0 | d4231a02b6a2ccb357a8e9e420fab9c217490137ade958d4a45a12e169daad0c |
| pi-ai package.json | 1.2.0 | 3838d036bbb844ea6d4d08ef199423a0335022e34b5d5c8833257f64e4cae625 |
| pi-agent-core package.json | 1.2.0 | 541f131cd43832f75a9c64ee886c367c219c0772da7047c66053d7cc80db98b9 |
| pi-tui package.json | 1.2.0 | 825dd2b1199043dadd9c4f9251dac888e41feef2b82dedba24f8ce7c88cfd42c |
| typebox package.json | 1.3.27 | c59ddfd977ce941f1e8ee8b0a0b14396c332fa27cc5fa6fa165227ffd5a3992f |
| .pnpm/lock.yaml (36,691 bytes) | installed lock | 8761736660199321d7a2cda51100c62e0518abbf7333530fefd2232faf408d91 |
| dist/core/agent-session.js (167,446 bytes) | installed source | a5c9ff22e42215405804dc0c850e98aff424a1262829161155132a3da020b693 |
| dist/utils/output-files.js (1,533 bytes) | installed source | a0a93a0d0a64565da7218bcc72e5a468434d9625112820586c4b97f54075775c |
| dist/core/tools/output-accumulator.js (7,898 bytes) | installed source | 5416cd0ef5a8edc984093ed67053ae27ebfc7ed42699c452daddf94dd6217858 |

These identify the inspected installed files, not a verified upstream source commit, complete package-content integrity audit or license/security audit of every transitive dependency. The readable lock can be retained by hash as installation identity; its availability does not prove installed files match all lock integrities.

`output-files.js` uses random OS-temp paths, exclusive `wx` creation and mode 0600. `OutputAccumulator.closeTempFile()` closes without deletion. Targeted search of installed `dist/{utils,core,extensions}` for cleanup/output and unlink/rm of fullOutput/tempFile found no matching cleanup path. Scope-limited observation: do not infer an application-wide or OS retention guarantee. Recommendation: promote required output to ANJIR-owned artifacts with digest and policy, never depend on Pi temp retention for durable acceptance.

## Next gate

No P/C/S product acceptance is claimed. Carry real automatic threshold/continuation, disk crash, cross-process ownership, platform support, containment and clean installation to named later gates in [dispositions/test map](D0-dispositions-and-test-map.md).
