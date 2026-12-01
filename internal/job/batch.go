package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

type Status string

const (
	Pending   Status = "pending"
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
	Skipped   Status = "skipped"
	Cancelled Status = "cancelled"
)

type Result struct {
	Item   Item
	Status Status
	Err    error
	// SourceInfo is present only when the same regular file was observed
	// before and after successful processing. It is not a deletion permit by
	// itself; deletion must re-check the file using a safe platform API.
	SourceInfo     os.FileInfo
	ArchiveSources []ArchiveSource
}

type ArchiveSource struct {
	Path string
	Info os.FileInfo
}

// RunBatch processes a snapshot sequentially. Existing outputs are skipped;
// no input is deleted. Notifications run synchronously on the worker goroutine.
// The UI is responsible for dispatching them to its event thread.
func RunBatch(ctx context.Context, request Request, items []Item, notify func(Result)) []Result {
	results := make([]Result, len(items))
	for i, item := range items {
		results[i] = Result{Item: item, Status: Pending}
	}
	for i, item := range items {
		if ctx.Err() != nil {
			break
		}
		if item.Skip {
			results[i].Status = Skipped
			if notify != nil {
				notify(results[i])
			}
			continue
		}
		results[i].Status = Running
		if notify != nil {
			notify(results[i])
		}
		request.Item = item
		before, statErr := snapshotRegular(item.Input)
		var err error
		if err = os.MkdirAll(filepath.Dir(item.Output), 0700); err != nil {
			// Report the target as failed and continue with the next item.
		} else if item.Archive && request.Operation == Encrypt {
			var sources []ArchiveSource
			err = encryptDirectory(ctx, request.Executable, item.Input, item.Output, request.Recipients, func(path string, info os.FileInfo) { sources = append(sources, ArchiveSource{Path: path, Info: info}) })
			if err == nil {
				results[i].ArchiveSources = sources
			}
		} else if item.Archive && request.Operation == Decrypt {
			err = DecryptDirectory(ctx, request.Executable, item.Input, item.Output, request.Identity, request.IdentityFile)
		} else {
			err = Execute(ctx, request)
		}
		results[i].Err = err
		switch {
		case err == nil:
			results[i].Status = Succeeded
			if statErr == nil && before.Mode().IsRegular() {
				after, statErr := snapshotRegular(item.Input)
				if statErr == nil && sameUnchanged(before, after) {
					results[i].SourceInfo = after
				}
			}
		case ctx.Err() != nil:
			results[i].Status = Cancelled
		case errors.Is(err, os.ErrExist):
			results[i].Status = Skipped
		default:
			results[i].Status = Failed
		}
		if notify != nil {
			notify(results[i])
		}
	}
	return results
}

func sameUnchanged(before, after os.FileInfo) bool {
	return before != nil && after != nil && before.Mode().IsRegular() && after.Mode().IsRegular() && os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}
