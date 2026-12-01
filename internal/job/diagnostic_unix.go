//go:build !windows

package job

import (
	"errors"
	"syscall"
)

func isNoSpace(err error) bool { return errors.Is(err, syscall.ENOSPC) }

func isPathTooLong(err error) bool { return errors.Is(err, syscall.ENAMETOOLONG) }
