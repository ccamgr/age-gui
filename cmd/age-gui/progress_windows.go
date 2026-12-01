package main

import (
	"fmt"

	"age-gui/internal/job"
)

// Notifications include a running event followed by one terminal event.
type progressCounts struct {
	succeeded, failed, skipped, cancelled int
}

func (p *progressCounts) record(status job.Status) {
	switch status {
	case job.Succeeded:
		p.succeeded++
	case job.Failed:
		p.failed++
	case job.Skipped:
		p.skipped++
	case job.Cancelled:
		p.cancelled++
	}
}

func (p progressCounts) text(total int, current string) string {
	return fmt.Sprintf("処理済み %d / %d（成功 %d、失敗 %d、スキップ %d、中止 %d）：%s",
		p.succeeded+p.failed+p.skipped+p.cancelled, total,
		p.succeeded, p.failed, p.skipped, p.cancelled, current)
}
