//go:build !windows

package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func fakeAge(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "age")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExecutePreservesExistingOutput(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	if err := os.WriteFile(input, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	err := Execute(context.Background(), Request{Executable: fakeAge(t, "printf encrypted"), Operation: Encrypt, Item: Item{Input: input, Output: output}, Recipients: []string{"recipient"}})
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected collision, got %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != "existing" {
		t.Fatalf("output changed: %q %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("temporary output remained: %v %v", entries, err)
	}
}

func TestExecuteDirectIdentityUsesStdin(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "encrypted"), filepath.Join(dir, "plain")
	if err := os.WriteFile(input, []byte("ciphertext"), 0600); err != nil {
		t.Fatal(err)
	}
	executable := fakeAge(t, "read -r identity\n[ \"$identity\" = secret ] || exit 1\nprintf plaintext")
	if err := Execute(context.Background(), Request{Executable: executable, Operation: Decrypt, Item: Item{Input: input, Output: output}, Identity: []byte("secret\n")}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != "plaintext" {
		t.Fatalf("unexpected output: %q %v", data, err)
	}
}

func TestExecuteFailureDoesNotPublish(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	if err := os.WriteFile(input, nil, 0600); err != nil {
		t.Fatal(err)
	}
	err := Execute(context.Background(), Request{Executable: fakeAge(t, "printf partial\nexit 1"), Operation: Encrypt, Item: Item{Input: input, Output: output}, Recipients: []string{"recipient"}})
	if err == nil {
		t.Fatal("expected failure")
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial output published: %v", err)
	}
}

func TestExecuteDoesNotPublishIfSourceWasReplaced(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "input"), filepath.Join(dir, "output")
	if err := os.WriteFile(input, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	// The last argument passed to age is the absolute input path.
	executable := fakeAge(t, `for arg do input="$arg"; done
mv "$input" "$input.old"
printf other > "$input"
printf encrypted`)
	err := Execute(context.Background(), Request{Executable: executable, Operation: Encrypt, Item: Item{Input: input, Output: output}, Recipients: []string{"recipient"}})
	if err == nil {
		t.Fatal("replacement was accepted")
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("output published after replacement: %v", err)
	}
}
