package job

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"age-gui/internal/archive"
)

// DecryptDirectory stages extracted plaintext until the complete age stream
// has been consumed and the CLI exits successfully. The source is never deleted.
func DecryptDirectory(ctx context.Context, executable, input, destination string, identity []byte, identityFile string) (err error) {
	if executable == "" || input == "" || destination == "" || (len(identity) == 0) == (identityFile == "") {
		return errors.New("invalid decryption request")
	}
	input, err = filepath.Abs(input)
	if err != nil {
		return err
	}
	destination, err = filepath.Abs(destination)
	if err != nil {
		return err
	}
	guard, err := guardInput(input)
	if err != nil {
		return err
	}
	defer guard.Close()
	stage, err := os.MkdirTemp(filepath.Dir(destination), ".age-gui-extract-*")
	if err != nil {
		return err
	}
	defer func() {
		if e := os.RemoveAll(stage); e != nil {
			err = errors.Join(err, &CleanupError{Path: stage, Err: e})
		}
	}()
	key := identityFile
	if len(identity) != 0 {
		key = "-"
	}
	cmd := exec.CommandContext(ctx, executable, "-d", "-i", key, "--", input)
	identityConsole(cmd, identityFile)
	if len(identity) != 0 {
		cmd.Stdin = bytes.NewReader(identity)
	}
	cmd.Stderr = io.Discard
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	extracted := filepath.Join(stage, "contents")
	extractErr := archive.ExtractTar(ctx, stdout, extracted)
	if extractErr == nil {
		// tar may finish before age authenticates the final chunk. Drain to EOF
		// and wait for the child before any plaintext is made final.
		_, extractErr = io.Copy(io.Discard, stdout)
	}
	if extractErr != nil {
		_ = cmd.Process.Kill()
	}
	_ = stdout.Close()
	runErr := cmd.Wait()
	if extractErr != nil {
		return fmt.Errorf("archive extraction failed: %w", extractErr)
	}
	if runErr != nil {
		return fmt.Errorf("age process failed: %w", runErr)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := guard.verify(); err != nil {
		return err
	}
	if err := publishDirectory(extracted, destination); err != nil {
		return fmt.Errorf("output publication failed: %w", err)
	}
	return nil
}
