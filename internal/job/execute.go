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
)

// Request describes one operation. Identity is consumed only through stdin;
// callers retain responsibility for clearing their copy after the job.
type Request struct {
	Executable   string
	Operation    Operation
	Item         Item
	Recipients   []string
	Identity     []byte
	IdentityFile string
}

// Execute writes to a private temporary file and copies the verified result to
// an exclusively created output. It never removes or replaces an input.
func Execute(ctx context.Context, req Request) (err error) {
	if req.Executable == "" || req.Item.Input == "" || req.Item.Output == "" {
		return errors.New("missing executable or path")
	}
	args := []string{}
	switch req.Operation {
	case Encrypt:
		if len(req.Recipients) == 0 {
			return errors.New("no recipients")
		}
		for _, recipient := range req.Recipients {
			if recipient == "" {
				return errors.New("empty recipient")
			}
			args = append(args, "-r", recipient)
		}
	case Decrypt:
		if (len(req.Identity) == 0) == (req.IdentityFile == "") {
			return errors.New("specify exactly one identity")
		}
		identity := req.IdentityFile
		if len(req.Identity) != 0 {
			identity = "-"
		}
		args = append(args, "-d", "-i", identity)
	default:
		return errors.New("invalid operation")
	}
	// The option terminator prevents a filename from being interpreted as an
	// option. Absolute paths also make the child independent of its directory.
	input, err := filepath.Abs(req.Item.Input)
	if err != nil {
		return err
	}
	output, err := filepath.Abs(req.Item.Output)
	if err != nil {
		return err
	}
	if input == output {
		return errors.New("input and output are identical")
	}
	guard, err := guardInput(input)
	if err != nil {
		return err
	}
	defer guard.Close()
	args = append(args, "--", input)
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
		if removeErr := os.Remove(tmp.Name()); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, &CleanupError{Path: tmp.Name(), Err: removeErr})
		}
	}()
	cmd := exec.CommandContext(ctx, req.Executable, args...)
	identityConsole(cmd, req.IdentityFile)
	cmd.Stdout = tmp
	// CLI diagnostics can contain user data; do not persist or return them.
	cmd.Stderr = io.Discard
	if len(req.Identity) != 0 {
		cmd.Stdin = bytes.NewReader(req.Identity)
	}
	runErr := cmd.Run()
	closeErr := tmp.Close()
	if runErr != nil {
		return fmt.Errorf("age process failed: %w", runErr)
	}
	if closeErr != nil {
		return fmt.Errorf("output close failed: %w", closeErr)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := guard.verify(); err != nil {
		return err
	}
	if err := copyOutput(ctx, tmp.Name(), output); err != nil {
		return fmt.Errorf("output publication failed: %w", err)
	}
	return nil
}
