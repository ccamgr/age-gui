package job

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestDiagnosticNeverEchoesErrorDetails(t *testing.T) {
	secret := "AGE-SECRET-KEY-private"
	message := Diagnostic(fmt.Errorf("%s: %w", secret, os.ErrPermission))
	if strings.Contains(message, secret) || !strings.Contains(message, "拒否") {
		t.Fatalf("unexpected diagnostic: %q", message)
	}
	message = Diagnostic(fmt.Errorf("%s", secret))
	if strings.Contains(message, secret) {
		t.Fatalf("secret leaked: %q", message)
	}
}

func TestDeletionDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{ErrSourceChanged, "変更"},
		{errors.Join(ErrRecycleUnconfirmed, os.ErrPermission), "ごみ箱"},
		{fmt.Errorf("%w: %w", ErrRecoveryLink, os.ErrPermission), "ハードリンク"},
	} {
		if got := Diagnostic(tc.err); !strings.Contains(got, tc.want) {
			t.Errorf("Diagnostic(%v) = %q; want %q", tc.err, got, tc.want)
		}
	}
}

func TestCleanupDiagnosticShowsLocationButNotCause(t *testing.T) {
	err := errors.Join(os.ErrPermission, &CleanupError{Path: `C:\tmp\.age-gui-123`, Err: errors.New("AGE-SECRET-KEY-private")})
	got := Diagnostic(err)
	if !strings.Contains(got, `C:\tmp\.age-gui-123`) || strings.Contains(got, "AGE-SECRET-KEY-private") {
		t.Fatalf("unexpected cleanup diagnostic: %q", got)
	}
}
