package job

import (
	"errors"
	"os"
)

// snapshotRegular captures identity through an open handle, rather than
// retaining Windows Lstat's lazily loaded path-based file identity.
func snapshotRegular(path string) (os.FileInfo, error) {
	linkInfo, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !linkInfo.Mode().IsRegular() {
		return nil, errors.New("input is not a regular file")
	}
	// Windows Lstat lazily opens the path with exclusive sharing when its ID is
	// first compared. Resolve it before opening our read handle.
	if !os.SameFile(linkInfo, linkInfo) {
		return nil, errors.New("cannot determine input identity")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || !os.SameFile(linkInfo, info) || info.Size() != linkInfo.Size() || !info.ModTime().Equal(linkInfo.ModTime()) {
		return nil, errors.New("input changed while opening")
	}
	return info, nil
}
