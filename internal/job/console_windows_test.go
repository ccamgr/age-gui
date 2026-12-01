package job

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

func TestIdentityFileUsesInteractiveConsole(t *testing.T) {
	cmd := exec.Command("age.exe")
	identityConsole(cmd, `C:\keys\identity.txt`)
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&windows.CREATE_NEW_CONSOLE == 0 {
		t.Fatal("identity file must have its own console")
	}
	cmd = exec.Command("age.exe")
	identityConsole(cmd, "")
	if cmd.SysProcAttr != nil {
		t.Fatal("direct identity should not open a console")
	}
}
