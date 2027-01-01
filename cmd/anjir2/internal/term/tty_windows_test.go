//go:build windows

package term

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// A CI step has no console, so each test starts this test binary again as a
// helper with CREATE_NEW_CONSOLE. The helper opens CONIN$ and CONOUT$, sets
// os.Stdout to the latter, and writes what it saw to a JSON file.

const (
	consoleHelperEnv = "ANJIR2_TERM_CONSOLE_HELPER"
	consoleHelperOut = "ANJIR2_TERM_CONSOLE_OUT"
	createNewConsole = 0x00000010
	keyEvent         = 0x0001
	leftCtrlPressed  = 0x0008
	parentTimeout    = 20 * time.Second
	helperTimeout    = 15 * time.Second
	readTimeout      = 5 * time.Second
)

var (
	procWriteConsoleInputW         = modKernel32.NewProc("WriteConsoleInputW")
	procFlushConsoleInputBuffer    = modKernel32.NewProc("FlushConsoleInputBuffer")
	procSetConsoleScreenBufferSize = modKernel32.NewProc("SetConsoleScreenBufferSize")
	procSetConsoleWindowInfo       = modKernel32.NewProc("SetConsoleWindowInfo")
)

// keyEventRecord is KEY_EVENT_RECORD; inputRecord is INPUT_RECORD for a key.
type keyEventRecord struct {
	KeyDown         int32
	RepeatCount     uint16
	VirtualKeyCode  uint16
	VirtualScanCode uint16
	UnicodeChar     uint16
	ControlKeyState uint32
}

type inputRecord struct {
	EventType uint16
	_         uint16
	Event     keyEventRecord
}

// consoleObs is what the helper saw; Err is set when it could not finish.
type consoleObs struct {
	Err   string
	Ints  map[string]int
	Bools map[string]bool
	Modes map[string]uint32
}

// TestConsoleHelper is the helper role of the console tests; it skips unless
// the parent set consoleHelperEnv.
func TestConsoleHelper(t *testing.T) {
	mode := os.Getenv(consoleHelperEnv)
	if mode == "" {
		t.Skip("console helper; started by one of the console tests")
	}
	outPath := os.Getenv(consoleHelperOut)
	time.AfterFunc(helperTimeout, func() {
		_ = os.WriteFile(outPath, []byte(`{"Err":"timeout"}`), 0o600)
		os.Exit(2)
	})
	t.Cleanup(func() {
		if t.Failed() {
			_ = os.WriteFile(outPath, []byte(`{"Err":"failed"}`), 0o600)
		}
	})
	o := consoleObs{Ints: map[string]int{}, Bools: map[string]bool{}, Modes: map[string]uint32{}}
	helpers := map[string]func(*testing.T, *consoleObs){
		"size": helperSize, "modes": helperModes, "keys": helperKeys, "pipe": helperPipe,
	}
	h := helpers[mode]
	if h == nil {
		t.Fatalf("unknown helper mode %q", mode)
	}
	h(t, &o)
	data, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// helperConsole opens CONIN$ and CONOUT$ as os.Stdin and os.Stdout.
func helperConsole(t *testing.T) (in, out *os.File) {
	t.Helper()
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open CONIN$: %v", err)
	}
	out, err = os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		in.Close()
		t.Fatalf("open CONOUT$: %v", err)
	}
	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = in, out
	t.Cleanup(func() {
		os.Stdin, os.Stdout = oldIn, oldOut
		in.Close()
		out.Close()
	})
	return in, out
}

// recordModes stores both console modes under tag.
func recordModes(t *testing.T, obs *consoleObs, in, out syscall.Handle, tag string) {
	t.Helper()
	var im, om uint32
	if err := syscall.GetConsoleMode(in, &im); err != nil {
		t.Fatalf("GetConsoleMode input (%s): %v", tag, err)
	}
	if err := syscall.GetConsoleMode(out, &om); err != nil {
		t.Fatalf("GetConsoleMode output (%s): %v", tag, err)
	}
	obs.Modes["in_"+tag], obs.Modes["out_"+tag] = im, om
}

func setModes(t *testing.T, in, out syscall.Handle, im, om uint32) {
	t.Helper()
	if !setConsoleMode(in, im) || !setConsoleMode(out, om) {
		t.Fatalf("SetConsoleMode(0x%x, 0x%x) failed", im, om)
	}
}

// baselineModes turns line, echo and processed input on, VT input and output
// off, so every change RawMode and RawInput make is visible.
func baselineModes(t *testing.T, in, out syscall.Handle) {
	t.Helper()
	var curIn, curOut uint32
	if err := syscall.GetConsoleMode(in, &curIn); err != nil {
		t.Fatalf("GetConsoleMode input: %v", err)
	}
	if err := syscall.GetConsoleMode(out, &curOut); err != nil {
		t.Fatalf("GetConsoleMode output: %v", err)
	}
	baseIn := (curIn | enableProcessedInput | enableLineInput | enableEchoInput) &^ enableVirtualTerminalInput
	baseOut := curOut &^ enableVirtualTerminalProcessing
	setModes(t, in, out, baseIn, baseOut)
}

func helperSize(t *testing.T, obs *consoleObs) {
	in, out := helperConsole(t)
	outH := syscall.Handle(out.Fd())
	var info consoleScreenBufferInfo
	if !getConsoleScreenBufferInfo(outH, &info) {
		t.Fatal("GetConsoleScreenBufferInfo failed")
	}
	winW := int(info.Window.Right-info.Window.Left) + 1
	winH := int(info.Window.Bottom-info.Window.Top) + 1
	bufW := max(int(info.Size.X), winW+10, 120)
	bufH := max(int(info.Size.Y), winH+10, 300)
	size := uintptr(uint16(bufW)) | uintptr(uint16(bufH))<<16
	if r1, _, _ := procSetConsoleScreenBufferSize.Call(uintptr(outH), size); r1 == 0 {
		t.Fatalf("SetConsoleScreenBufferSize(%d, %d) failed", bufW, bufH)
	}
	rect := smallRect{Right: 59, Bottom: 14}
	if r1, _, _ := procSetConsoleWindowInfo.Call(uintptr(outH), 1, uintptr(unsafe.Pointer(&rect))); r1 == 0 {
		t.Fatal("SetConsoleWindowInfo failed")
	}
	if !getConsoleScreenBufferInfo(outH, &info) {
		t.Fatal("GetConsoleScreenBufferInfo after resize failed")
	}
	obs.Ints["buffer_w"], obs.Ints["buffer_h"] = int(info.Size.X), int(info.Size.Y)
	obs.Ints["out_w"], obs.Ints["out_h"], obs.Bools["out_ok"] = winsize(out.Fd())
	obs.Ints["in_w"], obs.Ints["in_h"], obs.Bools["in_ok"] = winsize(in.Fd())
}

// helperModes records the modes around RawMode and RawInput.
func helperModes(t *testing.T, obs *consoleObs) {
	in, out := helperConsole(t)
	inH, outH := syscall.Handle(in.Fd()), syscall.Handle(out.Fd())
	baselineModes(t, inH, outH)
	recordModes(t, obs, inH, outH, "before")
	restore := RawMode(in)
	recordModes(t, obs, inH, outH, "rawmode")
	restore()
	recordModes(t, obs, inH, outH, "rawmode_restored")
	restore, ok := RawInput(in)
	obs.Bools["rawinput_ok"] = ok
	if !ok {
		t.Fatal("RawInput returned ok false on a console")
	}
	recordModes(t, obs, inH, outH, "rawinput")
	restore()
	recordModes(t, obs, inH, outH, "rawinput_restored")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer r.Close()
	defer w.Close()
	recordModes(t, obs, inH, outH, "pipe_before")
	restore = RawMode(r)
	recordModes(t, obs, inH, outH, "pipe_rawmode")
	restore()
	recordModes(t, obs, inH, outH, "pipe_restored")
}

func helperKeys(t *testing.T, obs *consoleObs) {
	in, _ := helperConsole(t)
	inH := syscall.Handle(in.Fd())
	restore := RawMode(in)
	flushConsoleInput(t, inH)
	writeConsoleKey(t, inH, 'a', 'A', 0)
	obs.Ints["rawmode_key"] = int(readConsoleByte(t, in))
	restore()
	restore, ok := RawInput(in)
	obs.Bools["rawinput_ok"] = ok
	if !ok {
		t.Fatal("RawInput returned ok false on a console")
	}
	flushConsoleInput(t, inH)
	writeConsoleKey(t, inH, 0x03, 'C', leftCtrlPressed)
	obs.Ints["rawinput_ctrl_c"] = int(readConsoleByte(t, in))
	restore()
}

func helperPipe(t *testing.T, obs *consoleObs) {
	in, out := helperConsole(t)
	inH, outH := syscall.Handle(in.Fd()), syscall.Handle(out.Fd())
	baselineModes(t, inH, outH)
	recordModes(t, obs, inH, outH, "before")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer r.Close()
	defer w.Close()
	nul, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer nul.Close()
	_, _, obs.Bools["pipe_r"] = winsize(r.Fd())
	_, _, obs.Bools["pipe_w"] = winsize(w.Fd())
	_, _, obs.Bools["nul"] = winsize(nul.Fd())
	restore, ok := RawInput(r)
	obs.Bools["rawinput_pipe_ok"] = ok
	restore()
	recordModes(t, obs, inH, outH, "after")
}

// writeConsoleKey queues one key-down event on the console input.
func writeConsoleKey(t *testing.T, in syscall.Handle, char, vk uint16, state uint32) {
	t.Helper()
	rec := inputRecord{
		EventType: keyEvent,
		Event:     keyEventRecord{KeyDown: 1, RepeatCount: 1, VirtualKeyCode: vk, UnicodeChar: char, ControlKeyState: state},
	}
	var written uint32
	r1, _, err := procWriteConsoleInputW.Call(uintptr(in), uintptr(unsafe.Pointer(&rec)), 1, uintptr(unsafe.Pointer(&written)))
	if r1 == 0 || written != 1 {
		t.Fatalf("WriteConsoleInputW: %v (wrote %d events)", err, written)
	}
}

func flushConsoleInput(t *testing.T, in syscall.Handle) {
	t.Helper()
	if r1, _, _ := procFlushConsoleInputBuffer.Call(uintptr(in)); r1 == 0 {
		t.Fatal("FlushConsoleInputBuffer failed")
	}
}

// readConsoleByte reads one byte from f within readTimeout.
func readConsoleByte(t *testing.T, f *os.File) byte {
	t.Helper()
	ch := make(chan int, 1)
	go func() {
		buf := make([]byte, 1)
		if n, err := f.Read(buf); err == nil && n == 1 {
			ch <- int(buf[0])
			return
		}
		ch <- -1
	}()
	select {
	case b := <-ch:
		if b < 0 {
			t.Fatal("read console key failed")
		}
		return byte(b)
	case <-time.After(readTimeout):
		t.Fatalf("no console key arrived within %s", readTimeout)
		return 0
	}
}

// runConsoleHelper runs one helper case in a new console; the parent kills and
// waits for it when its time limit runs out.
func runConsoleHelper(t *testing.T, mode string) consoleObs {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), "console-"+mode+".json")
	ctx, cancel := context.WithTimeout(context.Background(), parentTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestConsoleHelper$")
	cmd.WaitDelay = 3 * time.Second
	cmd.Env = append(testenv.Env(t), consoleHelperEnv+"="+mode, consoleHelperOut+"="+outPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
	out, err := cmd.CombinedOutput()
	if err != nil {
		result := ""
		if data, rerr := os.ReadFile(outPath); rerr == nil {
			result = "\nresult: " + string(data)
		}
		if ctx.Err() == context.DeadlineExceeded {
			t.Fatalf("console helper %s timed out after %s%s", mode, parentTimeout, result)
		}
		t.Fatalf("console helper %s: %v\n%s%s", mode, err, out, result)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("console helper %s: read result: %v\n%s", mode, err, out)
	}
	var o consoleObs
	if err := json.Unmarshal(data, &o); err != nil {
		t.Fatalf("console helper %s: decode result: %v", mode, err)
	}
	if o.Err != "" {
		t.Fatalf("console helper %s: %s", mode, o.Err)
	}
	return o
}

func checkModeBits(t *testing.T, label string, got, on, off uint32) {
	t.Helper()
	if got&on != on || got&off != 0 {
		t.Errorf("%s: mode 0x%x, want bits 0x%x and none of 0x%x", label, got, on, off)
	}
}

func same[T comparable](t *testing.T, label string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", label, got, want)
	}
}

// TestConsoleSize: the same visible srWindow size from both handles.
func TestConsoleSize(t *testing.T) {
	obs := runConsoleHelper(t, "size")
	same(t, "out_ok", obs.Bools["out_ok"], true)
	same(t, "in_ok", obs.Bools["in_ok"], true)
	same(t, "out_w", obs.Ints["out_w"], 60)
	same(t, "out_h", obs.Ints["out_h"], 15)
	same(t, "in_w", obs.Ints["in_w"], obs.Ints["out_w"])
	same(t, "in_h", obs.Ints["in_h"], obs.Ints["out_h"])
	if obs.Ints["buffer_w"] == obs.Ints["out_w"] && obs.Ints["buffer_h"] == obs.Ints["out_h"] {
		t.Logf("this console has no separate buffer: buffer and window are both %dx%d", obs.Ints["buffer_w"], obs.Ints["buffer_h"])
	}
}

// TestConsoleWindowSize: consoleWindowSize reads the window, not the buffer,
// and refuses a window with no width.
func TestConsoleWindowSize(t *testing.T) {
	info := consoleScreenBufferInfo{
		Size:   coord{X: 120, Y: 300},
		Window: smallRect{Left: 5, Top: 20, Right: 64, Bottom: 34},
	}
	w, h, ok := consoleWindowSize(&info)
	same(t, "ok", ok, true)
	same(t, "w", w, 60)
	same(t, "h", h, 15)
	info.Window = smallRect{Left: 10, Top: 0, Right: 5, Bottom: 5}
	w, h, ok = consoleWindowSize(&info)
	same(t, "ok for empty window", ok, false)
	same(t, "w for empty window", w, 0)
	same(t, "h for empty window", h, 0)
}

// TestConsoleModes: the modes during and after RawMode and RawInput, and
// RawMode with a pipe as stdin.
func TestConsoleModes(t *testing.T) {
	obs := runConsoleHelper(t, "modes")
	m := obs.Modes
	checkModeBits(t, "RawMode input", m["in_rawmode"], enableVirtualTerminalInput|enableProcessedInput, enableLineInput|enableEchoInput)
	checkModeBits(t, "RawMode output", m["out_rawmode"], enableVirtualTerminalProcessing, 0)
	same(t, "RawMode input restore", m["in_rawmode_restored"], m["in_before"])
	same(t, "RawMode output restore", m["out_rawmode_restored"], m["out_before"])
	same(t, "RawInput ok", obs.Bools["rawinput_ok"], true)
	checkModeBits(t, "RawInput input", m["in_rawinput"], enableVirtualTerminalInput, enableProcessedInput|enableLineInput|enableEchoInput)
	checkModeBits(t, "RawInput output", m["out_rawinput"], enableVirtualTerminalProcessing, 0)
	same(t, "RawInput input restore", m["in_rawinput_restored"], m["in_before"])
	same(t, "RawInput output restore", m["out_rawinput_restored"], m["out_before"])
	same(t, "pipe output before", m["out_pipe_before"]&enableVirtualTerminalProcessing, uint32(0))
	if m["out_pipe_rawmode"]&enableVirtualTerminalProcessing == 0 {
		t.Errorf("RawMode with pipe stdin: output mode 0x%x, VT processing off", m["out_pipe_rawmode"])
	}
	same(t, "RawMode with pipe stdin restore", m["out_pipe_restored"], m["out_pipe_before"])
}

// TestConsoleKeys: a key arrives without Enter, and Ctrl-C as 0x03 in RawInput.
func TestConsoleKeys(t *testing.T) {
	obs := runConsoleHelper(t, "keys")
	same(t, "RawMode key", obs.Ints["rawmode_key"], int('a'))
	same(t, "RawInput ok", obs.Bools["rawinput_ok"], true)
	same(t, "RawInput Ctrl-C", obs.Ints["rawinput_ctrl_c"], 3)
}

// TestConsolePipe: no size for a pipe or NUL, and RawInput on a pipe fails.
func TestConsolePipe(t *testing.T) {
	obs := runConsoleHelper(t, "pipe")
	same(t, "winsize pipe read end", obs.Bools["pipe_r"], false)
	same(t, "winsize pipe write end", obs.Bools["pipe_w"], false)
	same(t, "winsize NUL", obs.Bools["nul"], false)
	same(t, "RawInput on pipe", obs.Bools["rawinput_pipe_ok"], false)
	same(t, "input mode after pipe", obs.Modes["in_after"], obs.Modes["in_before"])
	same(t, "output mode after pipe", obs.Modes["out_after"], obs.Modes["out_before"])
}
