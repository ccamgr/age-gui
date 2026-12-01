// Package job prepares file operations without modifying the input tree.
package job

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Operation uint8

const (
	Encrypt Operation = iota + 1
	Decrypt
)

type Item struct {
	Input   string
	Output  string
	Archive bool
	Skip    bool
}

// PlanArchives maps selected directories to sibling .tar.age files. Mixed
// selections remain supported: ordinary files are encrypted individually.
func PlanArchives(paths []string) ([]Item, error) {
	return PlanArchivesContext(context.Background(), paths)
}

func PlanArchivesContext(ctx context.Context, paths []string) ([]Item, error) {
	var items []Item
	var problems []error
	seen := make(map[string]bool)
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return items, err
		}
		absolute, err := filepath.Abs(p)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		info, err := os.Lstat(absolute)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		key := filepath.Clean(absolute)
		if os.PathSeparator == '\\' {
			key = strings.ToLower(key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		if info.IsDir() {
			items = append(items, Item{Input: absolute, Output: absolute + ".tar.age", Archive: true})
		} else if info.Mode().IsRegular() {
			items = append(items, Item{Input: absolute, Output: absolute + ".age"})
		} else {
			problems = append(problems, fmt.Errorf("unsupported entry: %s", absolute))
		}
	}
	// A selected directory already includes all its descendants. Keeping a
	// separately selected descendant can also cause an output created earlier
	// in the batch to be unintentionally included in the directory archive.
	archiveRoots := make(map[string]bool)
	pathKey := func(path string) string {
		path = filepath.Clean(path)
		if os.PathSeparator == '\\' {
			path = strings.ToLower(path)
		}
		return path
	}
	for _, item := range items {
		if item.Archive {
			archiveRoots[pathKey(item.Input)] = true
		}
	}
	filtered := make([]Item, 0, len(items))
	for _, item := range items {
		covered := false
		for path := filepath.Dir(item.Input); ; path = filepath.Dir(path) {
			if archiveRoots[pathKey(path)] {
				covered = true
				break
			}
			if filepath.Dir(path) == path {
				break
			}
		}
		if !covered {
			filtered = append(filtered, item)
		}
	}
	return filtered, errors.Join(problems...)
}

// RemapOutputs preserves selected directory names and relative structure under
// a user-selected destination. Files selected directly use their output name.
func RemapOutputs(items []Item, roots []string, destination string) error {
	dest, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("destination is not a directory")
	}
	type rootDir struct{ path string }
	var directories []rootDir
	for _, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		info, err := os.Lstat(abs)
		if err != nil {
			// Missing roots have already been reported by the planner.
			continue
		}
		if info.IsDir() {
			directories = append(directories, rootDir{abs})
		}
	}
	for i := range items {
		var chosen string
		for _, root := range directories {
			rel, err := filepath.Rel(root.path, items[i].Input)
			if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && len(root.path) > len(chosen) {
				chosen = root.path
			}
		}
		if chosen == "" {
			items[i].Output = filepath.Join(dest, filepath.Base(items[i].Output))
			continue
		}
		rel, err := filepath.Rel(chosen, items[i].Output)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return errors.New("invalid relative output")
		}
		items[i].Output = filepath.Join(dest, filepath.Base(chosen), rel)
	}
	return nil
}

// Plan snapshots regular files before processing begins. Links and other
// non-regular entries are reported, never followed.
func Plan(paths []string, op Operation) ([]Item, error) {
	return PlanContext(context.Background(), paths, op)
}

// PlanContext stops enumerating promptly when the caller cancels.
func PlanContext(ctx context.Context, paths []string, op Operation) ([]Item, error) {
	if op != Encrypt && op != Decrypt {
		return nil, errors.New("invalid operation")
	}
	inputs := make(map[string]string)
	var problems []error
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		root, err := filepath.Abs(path)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				problems = append(problems, fmt.Errorf("%s: %w", path, walkErr))
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				problems = append(problems, fmt.Errorf("%s: %w", path, err))
				return nil
			}
			if !info.Mode().IsRegular() {
				problems = append(problems, fmt.Errorf("unsupported entry: %s", path))
				return nil
			}
			if op == Decrypt && !strings.HasSuffix(strings.ToLower(path), ".age") {
				return nil
			}
			key := filepath.Clean(path)
			// Windows paths are case-insensitive in the usual configuration.
			if os.PathSeparator == '\\' {
				key = strings.ToLower(key)
			}
			inputs[key] = path
			return nil
		})
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			problems = append(problems, err)
		}
	}
	items := make([]Item, 0, len(inputs))
	for _, input := range inputs {
		output := input + ".age"
		if op == Decrypt {
			output = input[:len(input)-len(".age")]
		}
		items = append(items, Item{Input: input, Output: output})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Input < items[j].Input })
	return items, errors.Join(problems...)
}
