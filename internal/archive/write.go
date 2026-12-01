// Package archive creates streaming tar archives without plaintext staging.
package archive

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// UnsupportedEntryError identifies an entry that cannot safely be archived.
type UnsupportedEntryError struct{ Path string }

func (e *UnsupportedEntryError) Error() string { return "unsupported entry: " + e.Path }

// WriteTar writes the contents of root, including empty directories. It
// refuses symbolic links and special files, and never follows them on purpose.
// The caller must discard all output if this returns an error.
func WriteTar(ctx context.Context, dst io.Writer, root string) error {
	return WriteTarWithSnapshots(ctx, dst, root, nil)
}

// WriteTarWithSnapshots reports each completely read regular file. Snapshots
// must not be used for deletion unless the entire archive operation succeeds.
func WriteTarWithSnapshots(ctx context.Context, dst io.Writer, root string, record func(string, os.FileInfo)) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("archive root must be a directory")
	}
	tw := tar.NewWriter(dst)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == root {
			return nil
		}
		before, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !before.IsDir() && !before.Mode().IsRegular() {
			return &UnsupportedEntryError{Path: path}
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return errors.New("invalid archive path")
		}
		header, err := tar.FileInfoHeader(before, "")
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		if before.IsDir() {
			header.Name += "/"
		}
		// Do not export host account identifiers or host-specific permissions.
		header.Uid, header.Gid, header.Uname, header.Gname = 0, 0, "", ""
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if before.IsDir() {
			return nil
		}
		// On Windows Lstat resolves file identity lazily via an exclusive open.
		// Resolve it before opening the read handle, then compare that handle.
		if !os.SameFile(before, before) {
			return fmt.Errorf("cannot determine input identity: %s", path)
		}
		f, err := openInput(path)
		if err != nil {
			return err
		}
		opened, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return err
		}
		if !os.SameFile(before, opened) {
			_ = f.Close()
			return fmt.Errorf("input changed: %s", path)
		}
		_, copyErr := io.Copy(tw, &contextReader{ctx: ctx, r: f})
		after, statErr := f.Stat()
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if statErr != nil {
			return statErr
		}
		if closeErr != nil {
			return closeErr
		}
		if before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			return fmt.Errorf("input changed: %s", path)
		}
		if record != nil {
			record(path, after)
		}
		return nil
	})
	if err != nil {
		_ = tw.Close()
		return err
	}
	return tw.Close()
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
