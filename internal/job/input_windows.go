package job

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

type inputGuard struct {
	file    *os.File
	initial os.FileInfo
}

func guardInput(path string) (*inputGuard, error) {
	initial, err := snapshotRegular(path)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// Deny write and delete sharing while age reads this path. Existing writers
	// make the open fail, so the GUI cannot mistakenly process a changing file.
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, errors.New("could not wrap file handle")
	}
	current, err := f.Stat()
	if err != nil || !sameUnchanged(initial, current) {
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("input changed while opening")
	}
	return &inputGuard{file: f, initial: current}, nil
}

func (g *inputGuard) verify() error {
	current, err := g.file.Stat()
	if err != nil {
		return err
	}
	if !sameUnchanged(g.initial, current) {
		return errors.New("input changed during processing")
	}
	return nil
}
func (g *inputGuard) Close() error { return g.file.Close() }
