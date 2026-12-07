package main

import (
	"age-gui/internal/job"
	"context"
)

// deleteSuccessful removes only sources of completed jobs and records outcomes.
func deleteSuccessful(ctx context.Context, results []job.Result, operation job.Operation, deleteRequested, permanent bool) ([]string, int, int) {
	var deletionMessages []string
	deletionSucceeded, deletionFailed := 0, 0
	if deleteRequested {
		var candidates []job.Result
		for _, r := range results {
			if r.Status == job.Succeeded && r.SourceInfo != nil {
				candidates = append(candidates, r)
			} else if r.Status == job.Succeeded && r.Item.Archive && operation == job.Encrypt {
				for _, source := range r.ArchiveSources {
					candidates = append(candidates, job.Result{Item: job.Item{Input: source.Path}, Status: job.Succeeded, SourceInfo: source.Info})
				}
				if len(r.ArchiveSources) == 0 {
					deletionMessages = append(deletionMessages, "削除するファイルはありません："+r.Item.Input)
				}
			} else if r.Status == job.Succeeded {
				deletionFailed++
				deletionMessages = append(deletionMessages, "削除対象外（通常ファイルとして確認できません）："+r.Item.Input)
			}
		}
		for _, r := range candidates {
			if ctx.Err() != nil {
				deletionFailed++
				deletionMessages = append(deletionMessages, "削除を中止："+r.Item.Input)
				continue
			}
			var removeErr error
			if permanent {
				removeErr = job.DeletePermanent(r)
			} else {
				removeErr = job.MoveToRecycle(r)
			}
			if removeErr != nil {
				deletionFailed++
				deletionMessages = append(deletionMessages, "削除失敗（"+job.Diagnostic(removeErr)+"）："+r.Item.Input)
			} else if permanent {
				deletionSucceeded++
				deletionMessages = append(deletionMessages, "完全削除："+r.Item.Input)
			} else {
				deletionSucceeded++
				deletionMessages = append(deletionMessages, "ごみ箱へ移動："+r.Item.Input)
			}
		}
	}
	return deletionMessages, deletionSucceeded, deletionFailed
}
