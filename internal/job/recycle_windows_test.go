package job

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func recycleFixture(t *testing.T) (Result, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := snapshotRegular(path)
	if err != nil {
		t.Fatal(err)
	}
	return Result{Item: Item{Input: path}, Status: Succeeded, SourceInfo: info}, path
}

func TestRecycleFailureKeepsSource(t *testing.T) {
	result, path := recycleFixture(t)
	err := moveToRecycle(result, func(link string) (bool, error) { return false, errors.New("recycle unavailable") })
	if err == nil {
		t.Fatal("expected recycle failure")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatalf("source lost: %q %v", data, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("recovery link remained: %v %v", entries, err)
	}
}

func TestRecycleConfirmedBeforeSourceRemoval(t *testing.T) {
	result, path := recycleFixture(t)
	var recovered string
	err := moveToRecycle(result, func(link string) (bool, error) {
		if !strings.Contains(link, ".age-gui-recovery-") {
			t.Fatalf("unexpected recovery name: %s", link)
		}
		recovered = filepath.Join(filepath.Dir(path), "recovered.txt")
		if err := os.Rename(link, recovered); err != nil {
			return false, err
		}
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("source not removed: %v", err)
	}
	data, err := os.ReadFile(recovered)
	if err != nil || string(data) != "original" {
		t.Fatalf("recovery lost: %q %v", data, err)
	}
}

func TestRecycleRejectsChangedSource(t *testing.T) {
	result, path := recycleFixture(t)
	if err := os.WriteFile(path, []byte("changed data"), 0600); err != nil {
		t.Fatal(err)
	}
	called := false
	err := moveToRecycle(result, func(string) (bool, error) { called = true; return true, nil })
	if err == nil || called {
		t.Fatalf("changed source accepted: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
