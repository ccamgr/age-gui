package main

import (
	"strings"
	"testing"

	"age-gui/internal/job"
)

func TestProgressShowsTerminalCountsAndCurrentItem(t *testing.T) {
	var p progressCounts
	for _, status := range []job.Status{job.Running, job.Succeeded, job.Running, job.Failed, job.Skipped, job.Cancelled, job.Running} {
		p.record(status)
	}
	got := p.text(7, "対象.age")
	for _, expected := range []string{"4 / 7", "成功 1", "失敗 1", "スキップ 1", "中止 1", "対象.age"} {
		if !strings.Contains(got, expected) {
			t.Errorf("progress %q lacks %q", got, expected)
		}
	}
}
