package archive

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func makeTar(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, name := range names {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractTarRejectsUnsafeNames(t *testing.T) {
	for _, name := range []string{"../escape", "/absolute", `x\..\escape`, "C:/file", "con.txt", "con .txt", "COM¹.txt", "lpt²", "folder/LPT³.log", "folder./file", "x:stream"} {
		t.Run(name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "out")
			if err := ExtractTar(context.Background(), bytes.NewReader(makeTar(t, name)), dest); err == nil {
				t.Fatal("unsafe name accepted")
			}
		})
	}
}

func TestExtractTarRejectsCaseCollision(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	if err := ExtractTar(context.Background(), bytes.NewReader(makeTar(t, "Name", "name")), dest); err == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestExtractTarCreatesOnlyNewDirectory(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	if err := ExtractTar(context.Background(), bytes.NewReader(makeTar(t, "sub/file")), dest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "sub", "file"))
	if err != nil || string(data) != "x" {
		t.Fatalf("%q %v", data, err)
	}
	if err := ExtractTar(context.Background(), bytes.NewReader(makeTar(t, "file")), dest); err == nil {
		t.Fatal("existing destination accepted")
	}
}
