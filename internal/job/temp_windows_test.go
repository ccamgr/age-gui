package job

import (
	"golang.org/x/sys/windows"
	"os"
	"testing"
)

func TestPrivateTempDirectoryHasProtectedDACL(t *testing.T) {
	dir, err := privateTempDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil {
		t.Fatal(err)
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("temporary directory inherits its parent ACL")
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		t.Fatalf("missing restricted ACL: %v", err)
	}
}
