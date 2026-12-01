//go:build !windows

package job

import (
	"errors"
	"os"
)

type inputGuard struct {
	path    string
	initial os.FileInfo
}

func guardInput(path string) (*inputGuard, error) {
	initial, err := snapshotRegular(path)
	if err != nil {
		return nil, err
	}
	return &inputGuard{path: path, initial: initial}, nil
}
func (g *inputGuard) verify() error {
	current, err := snapshotRegular(g.path)
	if err != nil {
		return err
	}
	if !sameUnchanged(g.initial, current) {
		return errors.New("input changed during processing")
	}
	return nil
}
func (g *inputGuard) Close() error { return nil }
