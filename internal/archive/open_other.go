//go:build !windows

package archive

import "os"

func openInput(path string) (*os.File, error) { return os.Open(path) }
