package job

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

type cancelReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r cancelReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

// copyOutput creates the final name exclusively. A crash can leave an incomplete
// final file; ordinary errors and cancellation remove the file we created.
func copyOutput(ctx context.Context, src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	created, statErr := out.Stat()
	if statErr != nil {
		_ = out.Close()
		return statErr
	}
	defer func() {
		if err == nil {
			return
		}
		now, e := os.Lstat(dst)
		if errors.Is(e, os.ErrNotExist) {
			return
		}
		if e != nil {
			err = errors.Join(err, &CleanupError{Path: dst, Err: e})
			return
		}
		if !os.SameFile(created, now) {
			err = errors.Join(err, &CleanupError{Path: dst, Err: errors.New("output replaced")})
			return
		}
		if e = os.Remove(dst); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, &CleanupError{Path: dst, Err: e})
		}
	}()
	_, copyErr := io.Copy(out, cancelReader{ctx, in})
	if copyErr == nil {
		copyErr = ctx.Err()
	}
	closeErr := out.Close()
	return errors.Join(copyErr, closeErr)
}

// copyDirectory creates the final directory exclusively. Cleanup removes only
// entries created by this operation, never arbitrary entries added by others.
func copyDirectory(ctx context.Context, src, dst string) (err error) {
	if err = os.Mkdir(dst, 0700); err != nil {
		return err
	}
	root, err := os.Lstat(dst)
	if err != nil {
		return err
	}
	type createdEntry struct {
		path string
		info os.FileInfo
	}
	created := []createdEntry{{dst, root}}
	defer func() {
		if err == nil {
			return
		}
		for i := len(created) - 1; i >= 0; i-- {
			item := created[i]
			now, e := os.Lstat(item.path)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil || !os.SameFile(item.info, now) {
				err = errors.Join(err, &CleanupError{Path: item.path, Err: errors.New("output entry changed")})
				continue
			}
			if e = os.Remove(item.path); e != nil && !errors.Is(e, os.ErrNotExist) {
				err = errors.Join(err, &CleanupError{Path: item.path, Err: e})
			}
		}
	}()
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		if path == src {
			return nil
		}
		rel, e := filepath.Rel(src, path)
		if e != nil {
			return e
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			if e = os.Mkdir(target, 0700); e != nil {
				return e
			}
		} else {
			if !entry.Type().IsRegular() {
				return errors.New("unexpected temporary archive entry")
			}
			if e = copyOutput(ctx, path, target); e != nil {
				return e
			}
		}
		info, e := os.Lstat(target)
		if e != nil {
			return e
		}
		created = append(created, createdEntry{target, info})
		return nil
	})
}
