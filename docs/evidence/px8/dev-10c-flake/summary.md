# PX8 Task 10c S14 flake investigation

Baseline `70198a2` reproduced the first-SIGTERM failure at iteration 78/78: the client waited 15 seconds and the test took 20.779s while the child still had its `time.sleep(20)` path. The previous 10b final failure similarly recorded client writes for SIGTERM then SIGINT but no daemon reader observation and lasted 22.286s.

The runner's `CancelSignal` represented cancellation as a one-shot event. Its watcher returned after forwarding only the first event, although the per-connection reader retains every accepted cancel frame and PX8 spec §3 requires each received SIGINT/SIGTERM/SIGHUP to be forwarded once to the new process group. The fix turns `CancelSignal` into a synchronized FIFO, preserves the first signal for client status, and makes `_cancel_watch` drain each received item until the run ends. The existing `test_cancel` method now asserts two queued cancel values retain first-status semantics and are independently available to the watcher; it is red before `wait_next` exists.

10b commits: `3ffc194` drop (fixture synchronization did not address the lost forwarding); `2e28519` drop (pipe EOF timing was not the product cause); `1ffe133` drop (waited for a trace that the broken runner never produces).

Focused `-k test_cancel` passed after the fix: 2 tests, 16.072s, OK. Required 400x post-fix loops and final suites were not completed before this record; see `DONE-10c.md`.
