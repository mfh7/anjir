//go:build windows

package cmdline

import (
	"reflect"
	"syscall"
	"testing"
	"unsafe"
)

// systemWords splits line with syscall.CommandLineToArgv, the Windows call.
func systemWords(t *testing.T, line string) []string {
	t.Helper()
	u16 := syscall.StringToUTF16(line)
	var argc int32
	argv, err := syscall.CommandLineToArgv(&u16[0], &argc)
	if err != nil {
		t.Fatalf("CommandLineToArgv(%q): %v", line, err)
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(argv))))
	var out []string
	for _, p := range (*argv)[:argc] {
		out = append(out, syscall.UTF16ToString(p[:]))
	}
	return out
}

// TestWordsMatchSystem checks Words with the Windows reading against
// syscall.CommandLineToArgv on every accepted, non-empty line of the shared
// table.
func TestWordsMatchSystem(t *testing.T) {
	for _, tc := range wordsCases {
		if tc.refused || tc.line == "" {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			got, err := Words(Windows, tc.line)
			if err != nil {
				t.Fatalf("Words(Windows, %q) error = %v, want none", tc.line, err)
			}
			want := systemWords(t, tc.line)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Words(Windows, %q) = %q, want system words %q", tc.line, got, want)
			}
		})
	}
}
