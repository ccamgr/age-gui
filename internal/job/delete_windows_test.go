package job

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeletePermanentOnlySuccessfulUnchangedFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(name, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := snapshotRegular(name)
	if err != nil {
		t.Fatal(err)
	}
	result := Result{Item: Item{Input: name}, Status: Failed, SourceInfo: info}
	if err := DeletePermanent(result); err == nil {
		t.Fatal("failed operation was allowed to delete")
	}
	if _, err := os.Stat(name); err != nil {
		t.Fatal(err)
	}
	result.Status = Succeeded
	if err := DeletePermanent(result); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("source still exists: %v", err)
	}
}

func TestDeletePermanentRejectsReplacedSource(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "source.txt")
	if err := os.WriteFile(name, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := snapshotRegular(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(name, filepath.Join(dir, "original.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := DeletePermanent(Result{Item: Item{Input: name}, Status: Succeeded, SourceInfo: info}); err == nil {
		t.Fatal("replacement was allowed to delete")
	}
	data, err := os.ReadFile(name)
	if err != nil || string(data) != "second" {
		t.Fatalf("replacement changed: %q %v", data, err)
	}
}

func TestDeletePermanentRejectsModifiedSource(t *testing.T) {
	name := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := snapshotRegular(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("different contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := DeletePermanent(Result{Item: Item{Input: name}, Status: Succeeded, SourceInfo: info}); err == nil {
		t.Fatal("modified source was allowed to delete")
	}
	if _, err := os.Stat(name); err != nil {
		t.Fatal(err)
	}
}
