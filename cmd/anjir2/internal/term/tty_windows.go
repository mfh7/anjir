//go:build windows

package term

import (
	"os"
	"syscall"
	"unsafe"
)

// Console mode bits. RawMode keeps processed input, so Ctrl-C stays a signal;
// RawInput clears it, so Ctrl-C arrives as byte 0x03.
const (
	enableProcessedInput       = 0x0001
	enableLineInput            = 0x0002
	enableEchoInput            = 0x0004
	enableVirtualTerminalInput = 0x0200

	enableVirtualTerminalProcessing = 0x0004
)

var (
	modKernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procSetConsoleMode             = modKernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = modKernel32.NewProc("GetConsoleScreenBufferInfo")
)

// coord is COORD, smallRect is SMALL_RECT, consoleScreenBufferInfo is
// CONSOLE_SCREEN_BUFFER_INFO.
type coord struct{ X, Y int16 }
type smallRect struct{ Left, Top, Right, Bottom int16 }

type consoleScreenBufferInfo struct {
	Size              coord
	CursorPosition    coord
	Attributes        uint16
	Window            smallRect
	MaximumWindowSize coord
}

// setConsoleMode takes SetConsoleMode from kernel32; syscall has only
// GetConsoleMode.
func setConsoleMode(h syscall.Handle, mode uint32) bool {
	r1, _, _ := procSetConsoleMode.Call(uintptr(h), uintptr(mode))
	return r1 != 0
}

func getConsoleScreenBufferInfo(h syscall.Handle, info *consoleScreenBufferInfo) bool {
	r1, _, _ := procGetConsoleScreenBufferInfo.Call(uintptr(h), uintptr(unsafe.Pointer(info)))
	return r1 != 0
}

// consoleWindowSize is srWindow in info, not the buffer size.
func consoleWindowSize(info *consoleScreenBufferInfo) (int, int, bool) {
	w := int(info.Window.Right-info.Window.Left) + 1
	h := int(info.Window.Bottom-info.Window.Top) + 1
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

// winsize asks the console for its visible window size. GetConsoleMode tells a
// console handle from a pipe or NUL and accepts both directions, but
// GetConsoleScreenBufferInfo takes an output handle only, so an input console
// handle is answered through CONOUT$.
func winsize(fd uintptr) (int, int, bool) {
	h := syscall.Handle(fd)
	var mode uint32
	if err := syscall.GetConsoleMode(h, &mode); err != nil {
		return 0, 0, false
	}
	var info consoleScreenBufferInfo
	if getConsoleScreenBufferInfo(h, &info) {
		return consoleWindowSize(&info)
	}
	name, err := syscall.UTF16PtrFromString("CONOUT$")
	if err != nil {
		return 0, 0, false
	}
	out, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, 0, false
	}
	defer syscall.CloseHandle(out)
	if !getConsoleScreenBufferInfo(out, &info) {
		return 0, 0, false
	}
	return consoleWindowSize(&info)
}

// ResizeSignals returns nil: the board and dashboard ask for the size at every
// draw, and Windows sends no resize signal.
func ResizeSignals() []os.Signal { return nil }

// setOutputVT turns on VT processing of os.Stdout when it is a console; ok is
// false only when the mode is refused.
func setOutputVT() (restore func(), ok bool) {
	h := syscall.Handle(os.Stdout.Fd())
	var old uint32
	if err := syscall.GetConsoleMode(h, &old); err != nil {
		return func() {}, true
	}
	if old&enableVirtualTerminalProcessing != 0 {
		return func() {}, true
	}
	if !setConsoleMode(h, old|enableVirtualTerminalProcessing) {
		return func() {}, false
	}
	return func() { _ = setConsoleMode(h, old) }, true
}

// setInput applies clear and set to the input mode of in. isConsole reports
// whether in is a console; ok is false when the mode is refused.
func setInput(in *os.File, clear, set uint32) (restore func(), isConsole, ok bool) {
	h := syscall.Handle(in.Fd())
	var old uint32
	if err := syscall.GetConsoleMode(h, &old); err != nil {
		return func() {}, false, false
	}
	want := (old &^ clear) | set
	if want == old {
		return func() {}, true, true
	}
	if !setConsoleMode(h, want) {
		return func() {}, true, false
	}
	return func() { _ = setConsoleMode(h, old) }, true, true
}

// RawMode turns off line input and echo and turns on VT input, so one key
// press reaches the reader, while processed input stays on so Ctrl-C is still
// a signal. It also turns on VT processing of os.Stdout, and when stdin is not
// a console only that output change is made. The returned function puts back
// the modes that changed.
func RawMode(in *os.File) func() {
	restoreOut, outOK := setOutputVT()
	if !outOK {
		restoreOut = func() {}
	}
	restoreIn, isConsole, inOK := setInput(in, enableLineInput|enableEchoInput, enableVirtualTerminalInput)
	if !isConsole {
		return restoreOut
	}
	if !inOK {
		restoreOut()
		return func() {}
	}
	return func() {
		restoreIn()
		restoreOut()
	}
}

// RawInput is RawMode for a line the user edits (EditLine): processed input is
// off too, so Ctrl-C arrives as a byte instead of a signal. ok is false, and
// nothing changed, when stdin is not a console or a mode cannot be set.
func RawInput(in *os.File) (func(), bool) {
	restoreIn, _, inOK := setInput(in, enableProcessedInput|enableLineInput|enableEchoInput, enableVirtualTerminalInput)
	if !inOK {
		return func() {}, false
	}
	restoreOut, outOK := setOutputVT()
	if !outOK {
		restoreIn()
		return func() {}, false
	}
	return func() {
		restoreIn()
		restoreOut()
	}, true
}
