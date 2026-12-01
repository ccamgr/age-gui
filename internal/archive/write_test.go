package archive

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteTarIncludesEmptyDirectories(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "文書.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteTar(context.Background(), &buf, dir); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	tr := tar.NewReader(&buf)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		got[h.Name] = string(data)
	}
	if len(got) != 2 || got["文書.txt"] != "hello" {
		t.Fatalf("unexpected archive: %#v", got)
	}
	if _, ok := got["empty/"]; !ok {
		t.Fatalf("empty directory missing: %#v", got)
	}
}

func TestWriteTarRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "target"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "link")); err != nil {
		if os.IsNotExist(err) {
			t.Skipf("created symlink is not visible in this environment: %v", err)
		}
		t.Fatal(err)
	}
	if err := WriteTar(context.Background(), io.Discard, dir); err == nil {
		info, statErr := os.Lstat(filepath.Join(dir, "link"))
		entries, readErr := os.ReadDir(dir)
		t.Fatalf("link accepted; lstat=%v (%v), entries=%v (%v)", info, statErr, entries, readErr)
	}
}
