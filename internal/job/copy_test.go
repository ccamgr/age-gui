package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyOutputCollisionAndCancellation(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyOutput(context.Background(), src, dst); !errors.Is(err, os.ErrExist) {
		t.Fatalf("collision: %v", err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "old" {
		t.Fatalf("overwritten: %q", got)
	}
	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := copyOutput(ctx, src, dst); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial output remains: %v", err)
	}
	if err := copyOutput(context.Background(), src, dst); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "new" {
		t.Fatalf("bad output: %q", got)
	}
}

func TestCopyDirectoryNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source")
	dst := filepath.Join(dir, "destination")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "a"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyDirectory(context.Background(), src, dst); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "sub", "a")); err != nil || string(got) != "data" {
		t.Fatalf("bad output: %q %v", got, err)
	}
	if err := copyDirectory(context.Background(), src, dst); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing directory: %v", err)
	}
}

func TestCleanupPreservesEditedOutput(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "result")
	if err := os.WriteFile(src, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := copyOutputWithInfo(context.Background(), src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("user-edited-data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := removeCreatedFile(dst, info); err == nil {
		t.Fatal("cleanup deleted an edited file")
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "user-edited-data" {
		t.Fatalf("edited content lost: %q, %v", got, err)
	}
}
