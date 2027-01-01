package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	standinRecordName = "herdrcheck-standin.json"
	standinLife       = 3 * time.Minute
)

type standinRecord struct {
	Args   []string `json:"args"`
	TMPDIR string   `json:"tmpdir"`
	TMP    string   `json:"tmp"`
	TEMP   string   `json:"temp"`
}

// runStandin is the copied program under an agent's name: it records its
// arguments and temp variables, then waits until the check stops the server
// tree or its own bounded time ends.
func runStandin() int {
	dir := os.Getenv("TMPDIR")
	if dir == "" {
		dir = os.TempDir()
	}
	rec := standinRecord{
		Args:   append([]string(nil), os.Args[1:]...),
		TMPDIR: os.Getenv("TMPDIR"),
		TMP:    os.Getenv("TMP"),
		TEMP:   os.Getenv("TEMP"),
	}
	if err := writeStandinRecord(filepath.Join(dir, standinRecordName), rec); err != nil {
		fmt.Fprintf(os.Stderr, "herdrcheck stand-in: %v\n", err)
		return 1
	}
	time.Sleep(standinLife)
	return 0
}

func writeStandinRecord(path string, rec standinRecord) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".standin-*.json")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
