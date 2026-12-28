package scratch

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const linkedRepo = "/anjir2-scratch-test/linked"

// trashEntry returns the one entry of root whose name starts with prefix.
func trashEntry(t *testing.T, root, prefix string) string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", root, err)
	}
	var found []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			found = append(found, entry.Name())
		}
	}
	if len(found) != 1 {
		t.Fatalf("entries of %s with prefix %q = %v, want one", root, prefix, found)
	}
	return filepath.Join(root, found[0])
}

func TestDiscardRenamesInsideTheRoot(t *testing.T) {
	setTemp(t)
	root := Root(repo)

	dir, err := Create(repo, "T-1")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "a.txt"), "data")
	moved, err := Discard(repo, "T-1")
	if err != nil || !moved {
		t.Fatalf("Discard(T-1) = %v, %v; want moved", moved, err)
	}
	if _, err := os.Lstat(Dir(repo, "T-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("T-1 still at its name: %v", err)
	}
	trashed := trashEntry(t, root, "trash-T-1-")
	wantContent(t, filepath.Join(trashed, "a.txt"), "data")

	moved, err = Discard(repo, "T-9")
	if err != nil || moved {
		t.Fatalf("Discard of an absent folder = %v, %v; want nothing moved", moved, err)
	}

	target := filepath.Join(t.TempDir(), "target")
	writeFile(t, filepath.Join(target, "keep.txt"), "keep")
	link := Dir(repo, "T-2")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	moved, err = Discard(repo, "T-2")
	if err != nil || !moved {
		t.Fatalf("Discard of a link = %v, %v; want the link moved", moved, err)
	}
	if _, err := os.Lstat(link); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("link still at its name: %v", err)
	}
	trashedLink := trashEntry(t, root, "trash-T-2-")
	info, err := os.Lstat(trashedLink)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("trashed entry = %v, %v; want the link itself", info, err)
	}
	wantContent(t, filepath.Join(target, "keep.txt"), "keep")

	rootTarget := filepath.Join(t.TempDir(), "root-target")
	if err := os.MkdirAll(rootTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(rootTarget, "keep.txt"), "keep")
	linkRoot := Root(linkedRepo)
	if err := os.Symlink(rootTarget, linkRoot); err != nil {
		t.Fatal(err)
	}
	moved, err = Discard(linkedRepo, "T-3")
	if !errors.Is(err, ErrRefused) || moved {
		t.Fatalf("Discard with a linked root = %v, %v; want ErrRefused", moved, err)
	}
	wantContent(t, filepath.Join(rootTarget, "keep.txt"), "keep")
}

func TestEmptyTrashDeletesOnlyTrash(t *testing.T) {
	setTemp(t)
	root := Root(repo)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
	})

	readOnly := filepath.Join(root, "trash-T-2-100")
	inner := filepath.Join(readOnly, "gomod", "pkg")
	writeFile(t, filepath.Join(inner, "mod.a"), "module")
	if err := os.Chmod(filepath.Join(inner, "mod.a"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(inner, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(inner), 0o555); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(readOnly, 0o555); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "keep")
	writeFile(t, filepath.Join(target, "keep.txt"), "keep")
	trashLink := filepath.Join(root, "trash-link-200")
	if err := os.Symlink(target, trashLink); err != nil {
		t.Fatal(err)
	}
	trashFile := filepath.Join(root, "trash-file-300")
	writeFile(t, trashFile, "gone")
	stay := filepath.Join(root, "T-1")
	writeFile(t, filepath.Join(stay, "x.txt"), "x")

	if err := EmptyTrash(repo); err != nil {
		t.Fatalf("EmptyTrash: %v", err)
	}
	for _, gone := range []string{readOnly, trashLink, trashFile} {
		if _, err := os.Lstat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still there after EmptyTrash: %v", gone, err)
		}
	}
	wantContent(t, filepath.Join(target, "keep.txt"), "keep")
	wantContent(t, filepath.Join(stay, "x.txt"), "x")
	if err := EmptyTrash(repo); err != nil {
		t.Fatalf("second EmptyTrash: %v", err)
	}

	if err := EmptyTrash("/anjir2-scratch-test/absent"); err != nil {
		t.Fatalf("EmptyTrash of an absent root: %v", err)
	}
	rootTarget := filepath.Join(t.TempDir(), "root-target")
	writeFile(t, filepath.Join(rootTarget, "trash-old", "x.txt"), "x")
	linkedRoot := Root("/anjir2-scratch-test/linked-trash")
	if err := os.Symlink(rootTarget, linkedRoot); err != nil {
		t.Fatal(err)
	}
	if err := EmptyTrash("/anjir2-scratch-test/linked-trash"); !errors.Is(err, ErrRefused) {
		t.Fatalf("EmptyTrash with a linked root = %v; want ErrRefused", err)
	}
	wantContent(t, filepath.Join(rootTarget, "trash-old", "x.txt"), "x")
}
