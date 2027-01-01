package ctxmeter

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// tailStart is the first window LastModel reads from the end of the file;
// tailMax caps the window, so one call never reads more than that.
const (
	tailStart = 64 << 10
	tailMax   = 8 << 20
)

// LastModel returns the model of the last qualifying usage record of the
// transcript at path: the record rule of LastUsage (usageOf). A record that
// names no model gives "" and is still the last record.
//
// It reads only the end of the file, not the whole of it, so it is cheap to
// call on every tick. The window starts at tailStart bytes and doubles until a
// record is found, up to tailMax bytes. A record that lies farther from the end
// than that is ErrNoUsage. Unlike LastUsage, lines outside the window are not
// checked, so a corrupt line there is not an error.
//
// Errors: ErrNoTranscript when the file is missing, ErrUnreadable when it
// cannot be opened or read, ErrNoUsage when no qualifying record is found.
func LastModel(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%w: %s", ErrNoTranscript, path)
		}
		return "", fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%w: %s is a directory", ErrUnreadable, path)
	}
	size := info.Size()
	for window := int64(tailStart); ; window *= 2 {
		if window > size {
			window = size
		}
		start := size - window
		buf := make([]byte, window)
		if _, err := io.ReadFull(io.NewSectionReader(f, start, window), buf); err != nil {
			return "", fmt.Errorf("%w: %s: %v", ErrUnreadable, path, err)
		}
		if u, ok := lastUsageIn(buf, start > 0); ok {
			return u.Model, nil
		}
		// The whole file has been read, or the window is at its cap.
		if window >= size || window >= tailMax {
			return "", fmt.Errorf("%w: %s", ErrNoUsage, path)
		}
	}
}

// lastUsageIn returns the usage of the last qualifying line in buf, scanning
// from the end. When cut is true, buf starts inside a line, so its first line
// is partial and is not a record. The bytes after the last newline are the
// record still being written and are ignored, as in eachRecord.
func lastUsageIn(buf []byte, cut bool) (Usage, bool) {
	pos := bytes.LastIndexByte(buf, '\n')
	for pos >= 0 {
		begin := bytes.LastIndexByte(buf[:pos], '\n') + 1
		if begin == 0 && cut {
			return Usage{}, false // the partial line at the window start
		}
		line := bytes.TrimSuffix(buf[begin:pos], []byte("\r"))
		if u, ok := usageOf(line); ok {
			return u, true
		}
		pos = begin - 1
	}
	return Usage{}, false
}
