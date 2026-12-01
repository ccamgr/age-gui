package archive

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenInputDeniesWriteWhileReading(t *testing.T) {
	file := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := openInput(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("new"), 0600); err == nil {
		t.Fatal("write succeeded during archival read")
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
