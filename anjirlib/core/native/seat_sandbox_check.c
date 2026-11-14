/*
 * PX8 (R9, spec §8): fixed-signature shim around the variadic `sandbox_check` symbol.
 *
 * The seatbelt query function is variadic and its SDK header (MacOSX.sdk/usr/include/sandbox.h) declares only
 * `sandbox_init`/`sandbox_free_error`. A ctypes call with no argument types passes the variadic arguments
 * wrongly on arm64 and answers 1 for every path (spike 48a), so the query goes through this compiled function
 * with a fixed signature instead.
 *
 * `anjir_seat_verdict` is the whole decision as a pure function, so the return contract is testable without a
 * sandboxed process. `anjir_seat_member` performs the two queries of spec §8 — `file-write-data` on the run's
 * own control literal (must be allowed) and on `<run>.no` (must be denied) — with the PATH filter plus the
 * no-report flag (`1 | 0x40000000`, spike-48 source). Both control files must exist: a nonexistent path is
 * denied for every process, which would identify nobody.
 *
 * Return: 1 only when allow == 0 and deny > 0; 0 for a nonmember; -1 when the query is unavailable or fails.
 * `anjir_seat_verdict` is that decision, and `anjir_seat_member` ends in it, so the tested function is the
 * shipped one.
 * Build (installer, spec §16): cc -O2 -dynamiclib -o seat_sandbox_check.dylib seat_sandbox_check.c
 */
#include <sys/types.h>

/* Declared here, not included: the SDK header no longer exposes the deprecated query symbol. */
extern int sandbox_check(pid_t pid, const char *operation, int filter_type, ...);

#define ANJIR_FILTER (1 | 0x40000000)

int anjir_seat_verdict(int allow, int deny)
{
    if (allow < 0 || deny < 0)
        return -1;
    if (allow != 0)
        return 0;
    return deny > 0 ? 1 : 0;
}

int anjir_seat_member(int pid, const char *allow, const char *deny)
{
    int allow_result, deny_result;

    if (allow == 0 || deny == 0)
        return -1;
    allow_result = sandbox_check((pid_t)pid, "file-write-data", ANJIR_FILTER, allow);
    if (allow_result < 0)
        return -1;
    if (allow_result != 0)
        return 0;
    deny_result = sandbox_check((pid_t)pid, "file-write-data", ANJIR_FILTER, deny);
    if (deny_result < 0)
        return -1;
    return anjir_seat_verdict(allow_result, deny_result);
}
