//go:build !windows

package job

import "os"

func privateTempDir() (string, error) { return os.MkdirTemp("", "age-gui-*") }
