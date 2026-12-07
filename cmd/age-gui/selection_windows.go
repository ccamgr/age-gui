package main

import (
	"path/filepath"
	"strings"
)

// mergeTargetPaths keeps existing targets and avoids duplicate Windows paths.
func mergeTargetPaths(existing, added []string) []string {
	combined := append([]string(nil), existing...)
	seen := make(map[string]bool, len(combined))
	for _, path := range combined {
		if absolute, err := filepath.Abs(path); err == nil {
			seen[strings.ToLower(filepath.Clean(absolute))] = true
		}
	}
	for _, path := range added {
		absolute, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		key := strings.ToLower(filepath.Clean(absolute))
		if !seen[key] {
			seen[key] = true
			combined = append(combined, absolute)
		}
	}
	return combined
}
