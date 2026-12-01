//go:build !windows

package job

import "os/exec"

func identityConsole(cmd *exec.Cmd, identityFile string) {}
