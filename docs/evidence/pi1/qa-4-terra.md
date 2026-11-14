# PI1 QA (Terra) round 4

AC16 — **pass** — `devrun-facts/qa-ac16-vps/rerun4/capture.md:30-46` records the killed Pi process and `dead` status; `:52-74` captures the exact `pi --session 01a14380-… -e …` resume command and proves same-id recovery with a new PID, recreated socket, and preserved two-record event log; `:95-130` captures the exact `/new` command, Pi’s “New session started” confirmation, removal of the old socket, preservation of the old two-record log, and publication of new-id facts/socket. The seed exchange and stored transition records are at `:21-27`; the prior crash-send failure remains evidenced at `devrun-facts/qa-ac16-vps/rerun3/capture.md:11,22-38`.

Round-3 finding — **resolved** — both previously uncaptured lifecycle operations are now present as exact timestamped `tmux send-keys` commands with before/after socket, facts, event-log, pane, and status evidence.

Findings: none.

OK
