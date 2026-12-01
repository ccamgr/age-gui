package job

import (
	"os"
	"path/filepath"
	"testing"
)

// This intentionally creates a disposable item in the Recycle Bin; it is
// opt-in so normal tests never change a real user's Recycle Bin.
func TestRecycleDisposableLinkIntegration(t *testing.T) {
	if os.Getenv("AGE_GUI_TEST_RECYCLE") != "1" {
		t.Skip("set AGE_GUI_TEST_RECYCLE=1 on a disposable Windows account")
	}
	dir := t.TempDir()
	original := filepath.Join(dir, "original.txt")
	link := filepath.Join(dir, "disposable.txt")
	if err := os.WriteFile(original, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, link); err != nil {
		t.Fatal(err)
	}
	recycled, err := recycleDisposableLink(link)
	if err != nil || !recycled {
		t.Fatalf("recycle was not confirmed: %v", err)
	}
	data, err := os.ReadFile(original)
	if err != nil || string(data) != "test" {
		t.Fatalf("original changed: %q %v", data, err)
	}
}

func TestMoveToRecycleIntegration(t *testing.T) {
	if os.Getenv("AGE_GUI_TEST_RECYCLE") != "1" {
		t.Skip("set AGE_GUI_TEST_RECYCLE=1 on a disposable Windows account")
	}
	result, source := recycleFixture(t)
	if err := MoveToRecycle(result); err != nil {
		if data, readErr := os.ReadFile(source); readErr != nil || string(data) != "original" {
			t.Fatalf("recycle failed and source was not retained: %q %v (operation: %v)", data, readErr, err)
		}
		t.Fatalf("verified recycle failed (source retained): %v", err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("source was not removed after recycling: %v", err)
	}
}
