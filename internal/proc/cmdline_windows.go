//go:build windows

package proc

import (
	"syscall"
	"unsafe"
)

// ProcessCommandLineInformation is class 60 of NtQueryInformationProcess,
// which Windows 8.1 and later provide. The handle needs only
// PROCESS_QUERY_LIMITED_INFORMATION.
const (
	processCommandLineInformation = 60
	statusInfoLengthMismatch      = 0xc0000004
)

var ntQueryInformationProcess = syscall.NewLazyDLL("ntdll.dll").NewProc("NtQueryInformationProcess")

// unicodeString matches the Windows UNICODE_STRING structure the query writes
// at the start of the buffer.
type unicodeString struct {
	Length        uint16
	MaximumLength uint16
	Buffer        *uint16
}

// processCommandLine reads the full command line of the process behind h. ok
// is false when the procedure is missing, the query fails, or the answer does
// not point inside the buffer that was given to the kernel.
func processCommandLine(h syscall.Handle) (cmd string, ok bool) {
	if err := ntQueryInformationProcess.Find(); err != nil {
		return "", false
	}
	var need uint32
	status, _, _ := ntQueryInformationProcess.Call(
		uintptr(h),
		processCommandLineInformation,
		0,
		0,
		uintptr(unsafe.Pointer(&need)),
	)
	if uint32(status) != statusInfoLengthMismatch || need == 0 {
		return "", false
	}
	word := uintptr(unsafe.Sizeof(uintptr(0)))
	words := (uintptr(need) + word - 1) / word
	// A uintptr slice is aligned for the pointer inside UNICODE_STRING.
	buf := make([]uintptr, words)
	size := uintptr(len(buf)) * word
	var got uint32
	status, _, _ = ntQueryInformationProcess.Call(
		uintptr(h),
		processCommandLineInformation,
		uintptr(unsafe.Pointer(&buf[0])),
		size,
		uintptr(unsafe.Pointer(&got)),
	)
	if uint32(status) != 0 {
		return "", false
	}
	us := (*unicodeString)(unsafe.Pointer(&buf[0]))
	if us.Length == 0 || us.Length%2 != 0 || us.Buffer == nil {
		return "", false
	}
	base := uintptr(unsafe.Pointer(&buf[0]))
	end := base + size
	ptr := uintptr(unsafe.Pointer(us.Buffer))
	if ptr < base || ptr > end || uintptr(us.Length) > end-ptr {
		return "", false
	}
	chars := unsafe.Slice(us.Buffer, int(us.Length/2))
	return syscall.UTF16ToString(chars), true
}
