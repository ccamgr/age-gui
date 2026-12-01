//go:build !windows && !linux

package job

import "errors"

func publishDirectory(source, destination string) error {
	return errors.New("exclusive directory publication is unsupported on this platform")
}
