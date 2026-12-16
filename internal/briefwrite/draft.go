package briefwrite

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
)

// errDraftOverCap refuses a draft over MaxBytes. A stop gives it the cause
// outside (spec R2.5), so it is a value the stop can match.
var errDraftOverCap = errors.New("brief write: the draft is over 128 KiB (131072 bytes)")

// Draft reads the draft the brief-writer seat wrote and refuses one that is not
// a brief. It reads path as the caller gave it and keeps no state: it creates,
// removes and locks nothing.
//
// The checks run in this order, and the first refusal wins: the draft is
// missing, another read error, not a regular file, over MaxBytes, empty (zero
// bytes or only whitespace), and, in fix mode, unchanged from the input brief.
// The cap comes before the empty check, as it does for an input file, so a
// whitespace-only draft over the cap is refused as over the cap.
//
// The file is read through openInputFile and its own Stat, so a FIFO at the
// path is refused instead of opened waiting for a writer, and one byte past the
// cap is read so a larger draft is refused rather than cut.
//
// In fix mode inputSHA is the sha256 of the input brief, as FileSHA256 returns
// it, and a draft with the same sum is refused. The comparison is exact on
// lowercase hex: any other value, the uppercase form included, never matches.
// A symlink at the draft path is followed, as one at an input path is.
func Draft(path string, fixMode bool, inputSHA string) ([]byte, error) {
	draft, err := readDraftBytes(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(draft)) == 0 {
		return nil, errors.New("brief write: the draft is empty")
	}
	if fixMode && sum(draft) == inputSHA {
		return nil, errors.New("brief write: the fixed brief is unchanged from its input brief (same sha256)")
	}
	return draft, nil
}

// FileSHA256 returns the lowercase hex sha256 of the input brief at path, the
// sum a fix-mode Draft compares its draft against. It reads the brief as Read
// does, with the same cap and the same refusals.
func FileSHA256(path string) (string, error) {
	data, err := readInputBytes(path)
	if err != nil {
		return "", err
	}
	return sum(data), nil
}

// readDraftBytes reads the whole draft and refuses what Draft refuses before
// it looks at the content.
func readDraftBytes(path string) ([]byte, error) {
	f, err := openInputFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("brief write: the brief-writer reported but wrote no draft at %s", path)
	}
	if err != nil {
		return nil, fmt.Errorf("brief write: read the draft %s: %v", path, err)
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("brief write: read the draft %s: %v", path, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("brief write: the draft %s is not a regular file", path)
	}

	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("brief write: read the draft %s: %v", path, err)
	}
	if len(data) > MaxBytes {
		return nil, errDraftOverCap
	}
	return data, nil
}

// sum is the sha256 of data, in the lowercase hex brief check prints.
func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
