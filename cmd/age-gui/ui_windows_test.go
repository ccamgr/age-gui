package main

import (
	"context"
	"strings"
	"testing"

	"age-gui/internal/config"
	"age-gui/internal/job"
)

func TestRecipientLabelDistinguishesSameName(t *testing.T) {
	a := recipientLabel(config.Recipient{Name: "自分", Key: "key-one", Description: "自宅"})
	b := recipientLabel(config.Recipient{Name: "自分", Key: "key-two", Description: "自宅"})
	if a == b || !strings.Contains(a, "自宅") {
		t.Fatalf("recipient labels are ambiguous: %q, %q", a, b)
	}
}

func TestDeletionSummaryCountsUnverifiableSource(t *testing.T) {
	results := []job.Result{{Item: job.Item{Input: "file"}, Status: job.Succeeded}}
	messages, ok, failed := deleteSuccessful(context.Background(), results, job.Encrypt, true, false)
	if ok != 0 || failed != 1 || len(messages) != 1 {
		t.Fatalf("unexpected deletion summary: %d %d %v", ok, failed, messages)
	}
}

func TestMergeTargetsKeepsAndDeduplicates(t *testing.T) {
	first := `C:\Docs\one.txt`
	got := mergeTargetPaths([]string{first}, []string{`c:\docs\ONE.txt`, `C:\Docs\folder`})
	if len(got) != 2 || got[0] != first || got[1] != `C:\Docs\folder` {
		t.Fatalf("unexpected target list: %v", got)
	}
}
