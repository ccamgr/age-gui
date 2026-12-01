package job

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInputGuardDeniesWriteAndRenameUntilClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	guard, err := guardInput(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err == nil {
		t.Fatal("write succeeded while input is guarded")
	}
	if err := os.Rename(path, path+".moved"); err == nil {
		t.Fatal("rename succeeded while input is guarded")
	}
	if err := guard.verify(); err != nil {
		t.Fatal(err)
	}
	if err := guard.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
}
