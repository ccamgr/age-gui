package job

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// MoveToRecycle first recycles a disposable hard link. Only a positive shell
// notification permits deletion of the original, which is re-opened and
// checked under exclusive delete sharing by DeletePermanent.
func MoveToRecycle(result Result) error { return moveToRecycle(result, recycleDisposableLink) }

func moveToRecycle(result Result, recycle func(string) (bool, error)) (err error) {
	if result.Status != Succeeded || result.SourceInfo == nil {
		return errors.New("source is not eligible for deletion")
	}
	name, err := filepath.Abs(result.Item.Input)
	if err != nil {
		return err
	}
	before, err := snapshotRegular(name)
	if err != nil {
		return err
	}
	if !sameUnchanged(result.SourceInfo, before) {
		return ErrSourceChanged
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	// The link shares the source volume. If restored from the Recycle Bin it
	// appears alongside the original under this distinctive recovery name.
	link := name + ".age-gui-recovery-" + hex.EncodeToString(random[:])
	if err := os.Link(name, link); err != nil {
		return fmt.Errorf("%w: %w", ErrRecoveryLink, err)
	}
	defer func() {
		// Remove only the exact link we created; a replaced path is preserved.
		_, statErr := os.Lstat(link)
		if errors.Is(statErr, os.ErrNotExist) {
			return
		}
		if statErr != nil {
			err = errors.Join(err, statErr)
			return
		}
		cleanup := Result{Item: Item{Input: link}, Status: Succeeded, SourceInfo: result.SourceInfo}
		if cleanupErr := DeletePermanent(cleanup); cleanupErr != nil {
			err = errors.Join(err, &CleanupError{Path: link, Err: cleanupErr})
		}
	}()
	linked, err := snapshotRegular(link)
	if err != nil {
		return err
	}
	if !sameUnchanged(result.SourceInfo, linked) {
		return errors.New("recovery link does not match source")
	}
	// Prevent new writers while allowing the shell to move the link. File IDs
	// from these handles are checked before handing the disposable link over.
	sourceHandle, err := openRecycleGuard(name)
	if err != nil {
		return err
	}
	linkHandle, err := openRecycleGuard(link)
	if err != nil {
		_ = sourceHandle.Close()
		return err
	}
	sourceInfo, sourceErr := sourceHandle.Stat()
	linkInfo, linkErr := linkHandle.Stat()
	if sourceErr != nil || linkErr != nil || !sameUnchanged(result.SourceInfo, sourceInfo) || !sameUnchanged(result.SourceInfo, linkInfo) {
		_ = linkHandle.Close()
		_ = sourceHandle.Close()
		return ErrSourceChanged
	}
	recycled, recycleErr := recycle(link)
	linkClose := linkHandle.Close()
	sourceClose := sourceHandle.Close()
	if recycleErr != nil || !recycled || linkClose != nil || sourceClose != nil {
		return errors.Join(ErrRecycleUnconfirmed, recycleErr, linkClose, sourceClose)
	}
	// Re-open without delete sharing. If the source was moved or changed while
	// the shell worked, this fails closed and leaves the source in place.
	if err := DeletePermanent(result); err != nil {
		return fmt.Errorf("recycled copy exists but source was retained: %w", err)
	}
	return nil
}

func openRecycleGuard(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, errors.New("could not wrap source handle")
	}
	return f, nil
}
