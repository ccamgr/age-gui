//go:build !windows

package job

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBatchSeparatesSuccessAndCollision(t *testing.T) {
	dir := t.TempDir()
	var items []Item
	for _, name := range []string{"a", "b"} {
		input := filepath.Join(dir, name)
		if err := os.WriteFile(input, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		items = append(items, Item{Input: input, Output: input + ".age"})
	}
	if err := os.WriteFile(items[1].Output, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	var events []Status
	results := RunBatch(context.Background(), Request{Executable: fakeAge(t, "printf ciphertext"), Operation: Encrypt, Recipients: []string{"recipient"}}, items, func(r Result) { events = append(events, r.Status) })
	if results[0].Status != Succeeded || results[1].Status != Skipped || len(events) != 4 {
		t.Fatalf("results=%v events=%v", results, events)
	}
	if results[0].SourceInfo == nil || results[1].SourceInfo != nil {
		t.Fatal("deletion evidence must be available only for unchanged successful files")
	}
	data, err := os.ReadFile(items[1].Output)
	if err != nil || string(data) != "existing" {
		t.Fatalf("collision changed: %q %v", data, err)
	}
}

func TestBatchCancellationLeavesPendingItems(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	items := []Item{{Input: "a", Output: "b"}, {Input: "c", Output: "d"}}
	results := RunBatch(ctx, Request{}, items, nil)
	if results[0].Status != Pending || results[1].Status != Pending {
		t.Fatalf("unexpected results: %v", results)
	}
}

func TestBatchExplicitSkipDoesNotTouchInput(t *testing.T) {
	items := []Item{{Input: "missing", Output: "unused", Skip: true}}
	result := RunBatch(context.Background(), Request{}, items, nil)
	if len(result) != 1 || result[0].Status != Skipped || result[0].SourceInfo != nil {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestFailedArchiveNeverExposesDeletionCandidates(t *testing.T) {
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "file"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "archive.age")
	result := RunBatch(context.Background(), Request{Executable: fakeAge(t, "exit 1"), Operation: Encrypt, Recipients: []string{"recipient"}}, []Item{{Input: source, Output: output, Archive: true}}, nil)
	if result[0].Status != Failed || len(result[0].ArchiveSources) != 0 {
		t.Fatalf("failed archive exposed sources: %#v", result[0])
	}
}
