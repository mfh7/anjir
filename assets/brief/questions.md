# Questions for a brief review

Answer every question from the brief, its scope and the code. A question the
brief leaves open is a gap: name it, say which file or which part of the brief
shows it, and give VERDICT: blocking with the first gap.

1. A timeout: which operation has a bound, and what happens when it expires?
2. A crash halfway: which step is left half done, and what does a restart find?
3. An empty or unknown value: an empty field, an unknown status, a missing key?
4. Two runs at the same time: what happens when both do the same work?
5. An oversized input: a long line, a large file, many entries?
6. Is every path of the scope real, and does the scope cover what the brief asks?
   A new path needs its creation listed, and a file the brief changes needs to be
   in the scope. A task without a scope may change any path: this question does
   not apply to it.
7. Does a new value (an event kind, a status, a config key) or a new command need
   its validator's or pin test's file in the scope? A new command needs its usage or
   help text and the test that pins that text in the scope.
8. Does a test depend on timing (sleeps, races between threads, processes or
   goroutines) where a seam would make it deterministic?
9. Does a check compare a name or a path where the content matters?
10. Does a changed signature reach callers outside the scope?
