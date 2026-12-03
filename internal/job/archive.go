package job

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"age-gui/internal/archive"
)

// EncryptDirectory streams a tar archive into age. Failed or cancelled
// operations never publish an output and never remove input files.
func EncryptDirectory(ctx context.Context, executable, input, output string, recipients []string) (err error) {
	return encryptDirectory(ctx, executable, input, output, recipients, nil)
}

func encryptDirectory(ctx context.Context, executable, input, output string, recipients []string, record func(string, os.FileInfo)) (err error) {
	if executable == "" || len(recipients) == 0 {
		return errors.New("missing executable or recipients")
	}
	root, err := filepath.Abs(input)
	if err != nil {
		return err
	}
	output, err = filepath.Abs(output)
	if err != nil {
		return err
	}
	// An output inside the input tree would be included while it is written.
	inside, err := pathInside(root, output)
	if err != nil {
		return err
	}
	if inside {
		return errors.New("archive output is inside input directory")
	}
	args := make([]string, 0, len(recipients)*2)
	for _, recipient := range recipients {
		if recipient == "" {
			return errors.New("empty recipient")
		}
		args = append(args, "-r", recipient)
	}
	stage, err := privateTempDir()
	if err != nil {
		return err
	}
	defer func() {
		if e := os.RemoveAll(stage); e != nil {
			err = errors.Join(err, &CleanupError{Path: stage, Err: e})
		}
	}()
	tmp, err := os.CreateTemp(stage, "output-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if e := os.Remove(tmp.Name()); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, &CleanupError{Path: tmp.Name(), Err: e})
		}
	}()
	reader, writer := io.Pipe()
	archiveResult := make(chan error, 1)
	go func() {
		e := archive.WriteTarWithSnapshots(ctx, writer, root, record)
		_ = writer.CloseWithError(e)
		archiveResult <- e
	}()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = reader, tmp, io.Discard
	runErr := cmd.Run()
	_ = reader.Close()
	archiveErr := <-archiveResult
	closeErr := tmp.Close()
	if archiveErr != nil {
		return fmt.Errorf("archive creation failed: %w", archiveErr)
	}
	if runErr != nil {
		return fmt.Errorf("age process failed: %w", runErr)
	}
	if closeErr != nil {
		return closeErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := copyOutput(ctx, tmp.Name(), output); err != nil {
		return fmt.Errorf("output publication failed: %w", err)
	}
	return nil
}

func pathInside(root, output string) (bool, error) {
	if !strings.EqualFold(filepath.VolumeName(root), filepath.VolumeName(output)) {
		return false, nil
	}
	rel, err := filepath.Rel(root, output)
	if err != nil {
		return false, err
	}
	return rel == "." || (rel != ".." && !startsWithParent(rel)), nil
}

func startsWithParent(rel string) bool {
	return len(rel) > 3 && rel[:3] == ".."+string(filepath.Separator)
}
