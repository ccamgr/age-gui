package job

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsPathTooLongDiagnostic(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", windows.ERROR_FILENAME_EXCED_RANGE)
	if got := Diagnostic(err); !strings.Contains(got, "長すぎ") {
		t.Fatalf("unexpected diagnostic: %q", got)
	}
}
