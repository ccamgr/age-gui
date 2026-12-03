package job

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
)

// Exclude writers and renames while copying, while allowing readers.
func createOutput(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE|windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, errors.New("cannot open output handle")
	}
	return f, nil
}

func removeCreatedFile(path string, expected os.FileInfo) error {
	return DeletePermanent(Result{Item: Item{Input: path}, Status: Succeeded, SourceInfo: expected})
}
