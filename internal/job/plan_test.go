package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPlanningCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PlanContext(ctx, []string{t.TempDir()}, Encrypt); !errors.Is(err, context.Canceled) {
		t.Fatalf("plan did not cancel: %v", err)
	}
	if _, err := PlanArchivesContext(ctx, []string{t.TempDir()}); !errors.Is(err, context.Canceled) {
		t.Fatalf("archive plan did not cancel: %v", err)
	}
}

func TestArchivePlanExcludesSelectedDescendantsRegardlessOfOrder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "source")
	nested := filepath.Join(root, "nested")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(nested, "file")
	if err := os.WriteFile(child, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, selected := range [][]string{{root, nested, child}, {child, nested, root}} {
		items, err := PlanArchives(selected)
		if err != nil || len(items) != 1 || items[0].Input != root || !items[0].Archive {
			t.Fatalf("selection %v: items=%v error=%v", selected, items, err)
		}
	}
}

func TestPlanSnapshotsAndDeduplicates(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(nested, "文書.txt")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	items, err := Plan([]string{dir, file}, Encrypt)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Input != file || items[0].Output != file+".age" {
		t.Fatalf("unexpected plan: %#v", items)
	}
}

func TestDecryptOnlyAgeFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"one.txt", "two.txt.AGE"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	items, err := Plan([]string{dir}, Decrypt)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Output != filepath.Join(dir, "two.txt") {
		t.Fatalf("unexpected plan: %#v", items)
	}
}

func TestRemapOutputsPreservesDirectoryStructure(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(source, "nested", "document.txt")
	if err := os.WriteFile(input, nil, 0600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "destination")
	if err := os.Mkdir(dest, 0700); err != nil {
		t.Fatal(err)
	}
	items, err := Plan([]string{source}, Encrypt)
	if err != nil {
		t.Fatal(err)
	}
	if err := RemapOutputs(items, []string{source}, dest); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dest, "source", "nested", "document.txt.age")
	if len(items) != 1 || items[0].Output != want {
		t.Fatalf("got %#v, want %s", items, want)
	}
}

func TestPlansKeepAccessibleTargetsWhenAnotherIsMissing(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "present")
	missing := filepath.Join(dir, "missing")
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, planner := range []func([]string) ([]Item, error){func(p []string) ([]Item, error) { return Plan(p, Encrypt) }, PlanArchives} {
		items, err := planner([]string{missing, file})
		if err == nil || len(items) != 1 || items[0].Input != file {
			t.Fatalf("items=%v error=%v", items, err)
		}
		if err := RemapOutputs(items, []string{missing, file}, dir); err != nil {
			t.Fatal(err)
		}
	}
}
