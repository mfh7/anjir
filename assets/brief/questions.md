# Questions for a brief review

Answer every question from the brief, its scope and the code. A question the
brief leaves open is a gap: name it, say which file or which part of the brief
shows it, and give VERDICT: blocking with the first gap. Block only on a
concrete gap one of these questions finds; a style or design preference is
not a gap.

A risk the brief lists under "Accepted risks" with the recorded decision (D-n)
that accepts it is settled: mention it, do not block on it. It is still a gap
when the brief describes the risk falsely.

1. Goal truth: is every claim of the brief true in the code today? Each named
   file, function, line, text and current behaviour must exist as the brief
   says. Name the first false claim.
2. Goal reach: does the change the brief asks for reach its goal? Each required
   test must check the behaviour of the goal, exist or be declared new, and be
   run by the acceptance command.
3. Reach: does the changed behaviour reach the place where it must act? Trace it
   from the changed function, method or field through every function that
   returns or wraps it, up to the public entry point and the place it is wired.
4. Pins: is every test that pins a changed text, value or name in the scope? A
   new value (an event kind, a status, a config key) needs its validator's or
   pin test's file in the scope. A new command needs its usage or help text and
   the test that pins that text in the scope.
5. Ripple: does a changed signature, value, text or file format reach callers,
   tests or stored data outside the scope?
6. Is every path of the scope real, and does the scope cover what the brief asks?
   A new path needs its creation listed, and a file the brief changes needs to be
   in the scope. A task without a scope may change any path: this question does
   not apply to it.
