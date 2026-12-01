package job

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// age reads passphrases via CONIN$/CONOUT$, not redirected stdin. An identity
// file may be passphrase-protected, so provide a separate interactive console.
func identityConsole(cmd *exec.Cmd, identityFile string) {
	if identityFile != "" {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	}
}
