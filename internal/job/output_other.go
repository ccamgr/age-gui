//go:build !windows

package job

import (
	"errors"
	"os"
)

func createOutput(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
}
func removeCreatedFile(path string, expected os.FileInfo) error {
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !sameUnchanged(expected, current) {
		return errors.New("output file changed")
	}
	return os.Remove(path)
}
