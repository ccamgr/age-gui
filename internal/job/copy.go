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
func copyOutput(ctx context.Context, src, dst string) error {
	_, err := copyOutputWithInfo(ctx, src, dst)
	return err
}

func copyOutputWithInfo(ctx context.Context, src, dst string) (info os.FileInfo, err error) {
	in, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	out, err := createOutput(dst)
	if err != nil {
		return nil, err
	}
	_, copyErr := io.Copy(out, cancelReader{ctx, in})
	if copyErr == nil {
		copyErr = ctx.Err()
	}
	info, statErr := out.Stat()
	closeErr := out.Close()
	err = errors.Join(copyErr, statErr, closeErr)
	if err != nil && info != nil {
		if e := removeCreatedFile(dst, info); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, &CleanupError{Path: dst, Err: e})
		}
	} else if err != nil {
		err = errors.Join(err, &CleanupError{Path: dst, Err: errors.New("cannot verify output identity")})
	}
	return info, err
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
	if !os.SameFile(root, root) {
		return &CleanupError{Path: dst, Err: errors.New("cannot determine output directory identity")}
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
			if item.info.IsDir() {
				e = os.Remove(item.path)
			} else {
				e = removeCreatedFile(item.path, item.info)
			}
			if e != nil && !errors.Is(e, os.ErrNotExist) {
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
			info, e := copyOutputWithInfo(ctx, path, target)
			if e != nil {
				return e
			}
			created = append(created, createdEntry{target, info})
			return nil
		}
		info, e := os.Lstat(target)
		if e != nil {
			return e
		}
		if !os.SameFile(info, info) {
			return &CleanupError{Path: target, Err: errors.New("cannot determine output directory identity")}
		}
		created = append(created, createdEntry{target, info})
		return nil
	})
}
