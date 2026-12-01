package job

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotDetectsReplacementWithSameMetadata(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "source")
	if err := os.WriteFile(name, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := snapshotRegular(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(name, filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(name, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	after, err := snapshotRegular(name)
	if err != nil {
		t.Fatal(err)
	}
	if sameUnchanged(before, after) {
		t.Fatal("replacement was considered identical")
	}
}
