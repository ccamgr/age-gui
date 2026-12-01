package job

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// DeletePermanent removes only the exact, unchanged regular file verified
// after a successful operation. Opening without write/delete sharing prevents
// replacement while the handle is checked and marked for deletion.
func DeletePermanent(result Result) error {
	if result.Status != Succeeded || result.SourceInfo == nil {
		return errors.New("source is not eligible for deletion")
	}
	name, err := windows.UTF16PtrFromString(result.Item.Input)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.DELETE|windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(h), result.Item.Input)
	if f == nil {
		_ = windows.CloseHandle(h)
		return errors.New("could not wrap file handle")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !sameUnchanged(result.SourceInfo, info) {
		return ErrSourceChanged
	}
	remove := byte(1)
	if err := windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &remove, 1); err != nil {
		return err
	}
	return f.Close()
}
