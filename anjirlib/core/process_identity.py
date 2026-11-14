"""Darwin process identity through ``sysctl(KERN_PROC)`` without executing ps.

The layout constants below are from the macOS SDK's ``sys/sysctl.h`` and
``sys/proc.h`` (not value matching): ``struct kinfo_proc.kp_proc`` supplies
``p_starttime``, ``p_stat`` and ``p_pid``; ``kp_eproc.e_ucred.cr_uid`` and
``kp_eproc.e_pgid`` supply the census fields.  A size mismatch fails closed.
"""
import ctypes
import errno
import os
import struct
import sys
import time

CTL_KERN, KERN_PROC, KERN_PROC_PID, KERN_PROC_UID = 1, 14, 1, 5
SZOMB = 5
KINFO_PROC_SIZE = 648
# MacOSX.sdk 27.0: offsetof(struct kinfo_proc, named-field), checked with cc.
START_OFFSET, STATUS_OFFSET, PID_OFFSET = 0, 36, 40
# e_ucred.cr_uid is effective uid (the value ps `uid=` reports).  p_ruid=392
# and p_svuid=396 are intentionally not used; e_pgid is process-group id.
UID_OFFSET, PGID_OFFSET = 420, 564


def _sysctl(mib, buffer=None):
    libc = ctypes.CDLL(None, use_errno=True)
    libc.sysctl.argtypes = (ctypes.POINTER(ctypes.c_int), ctypes.c_uint, ctypes.c_void_p,
                            ctypes.POINTER(ctypes.c_size_t), ctypes.c_void_p, ctypes.c_size_t)
    libc.sysctl.restype = ctypes.c_int
    values = (ctypes.c_int * len(mib))(*mib)
    size = ctypes.c_size_t(0 if buffer is None else ctypes.sizeof(buffer))
    target = None if buffer is None else ctypes.byref(buffer)
    ctypes.set_errno(0)
    rc = libc.sysctl(values, len(mib), target, ctypes.byref(size), None, 0)
    return rc, size.value, ctypes.get_errno()


def _record(raw):
    if len(raw) != KINFO_PROC_SIZE:
        raise OSError("unexpected struct kinfo_proc size")
    start = struct.unpack_from("<q", raw, START_OFFSET)[0]
    status = raw[STATUS_OFFSET]
    return {"pid": struct.unpack_from("<i", raw, PID_OFFSET)[0],
            "uid": struct.unpack_from("<I", raw, UID_OFFSET)[0],
            "pgid": struct.unpack_from("<i", raw, PGID_OFFSET)[0],
            "start": float(start), "lstart": time.strftime("%a %b %e %H:%M:%S %Y", time.localtime(start)),
            "zombie": status == SZOMB}


def process_info(pid):
    """Return one Darwin process record, or None when the pid no longer exists."""
    if sys.platform != "darwin":
        return None
    buffer = ctypes.create_string_buffer(KINFO_PROC_SIZE)
    rc, size, error = _sysctl((CTL_KERN, KERN_PROC, KERN_PROC_PID, int(pid)), buffer)
    if rc != 0:
        raise OSError(error, os.strerror(error))
    if size == 0:
        return None
    if size != KINFO_PROC_SIZE:
        raise OSError("unexpected struct kinfo_proc size")
    return _record(buffer.raw[:size])


def _kernel_record_size():
    """Prove the running kernel still returns this module's kinfo_proc ABI."""
    buffer = ctypes.create_string_buffer(KINFO_PROC_SIZE)
    rc, size, error = _sysctl((CTL_KERN, KERN_PROC, KERN_PROC_PID, os.getpid()), buffer)
    if rc != 0:
        raise OSError(error, os.strerror(error))
    if size != KINFO_PROC_SIZE:
        raise OSError("unexpected struct kinfo_proc size")
    return size


def process_table(uid=None):
    """Return all Darwin records for ``uid``; retry a growing census on ENOMEM."""
    if sys.platform != "darwin":
        return None
    # Aggregate census byte counts can be divisible by an obsolete stride.
    # A current PID result establishes the kernel's record size before slicing.
    _kernel_record_size()
    uid = os.getuid() if uid is None else int(uid)
    mib = (CTL_KERN, KERN_PROC, KERN_PROC_UID, uid)
    rc, size, error = _sysctl(mib)
    if rc != 0:
        raise OSError(error, os.strerror(error))
    for _ in range(3):
        buffer = ctypes.create_string_buffer(size + KINFO_PROC_SIZE * 16)
        rc, used, error = _sysctl(mib, buffer)
        if rc == 0:
            if used % KINFO_PROC_SIZE:
                raise OSError("unexpected struct kinfo_proc census size")
            return [_record(buffer.raw[offset:offset + KINFO_PROC_SIZE])
                    for offset in range(0, used, KINFO_PROC_SIZE)]
        if error != errno.ENOMEM:
            raise OSError(error, os.strerror(error))
        rc, size, error = _sysctl(mib)
        if rc != 0:
            raise OSError(error, os.strerror(error))
    raise OSError(errno.ENOMEM, "process census changed too quickly")
