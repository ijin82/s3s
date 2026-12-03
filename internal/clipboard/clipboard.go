// Package clipboard copies text to the desktop clipboard using a native tool.
package clipboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// ErrUnavailable indicates that no supported clipboard utility is installed.
var ErrUnavailable = errors.New("no clipboard utility is available")

// Runner executes an external command. Tests inject a fake runner.
type Runner interface {
	Run(ctx context.Context, name string, args []string, stdin io.Reader) error
}

// ExecRunner runs commands from PATH.
type ExecRunner struct{}

// Run executes name with args and feeds stdin.
//
// Clipboard utilities often fork a background process that keeps inherited
// descriptors open. Using an io.Writer or io.Reader would make os/exec create a
// pipe and wait for that child, hanging the caller. Temporary files keep the
// descriptors detached from the parent's wait path.
func (ExecRunner) Run(ctx context.Context, name string, args []string, stdin io.Reader) error {
	stdinFile, err := os.CreateTemp("", "s3s-clipboard-in-*")
	if err != nil {
		return fmt.Errorf("create clipboard input: %w", err)
	}
	defer os.Remove(stdinFile.Name())
	defer stdinFile.Close()
	if _, err := io.Copy(stdinFile, stdin); err != nil {
		return fmt.Errorf("prepare clipboard input: %w", err)
	}
	if _, err := stdinFile.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind clipboard input: %w", err)
	}

	stderrFile, err := os.CreateTemp("", "s3s-clipboard-err-*")
	if err != nil {
		return fmt.Errorf("create clipboard error capture: %w", err)
	}
	defer os.Remove(stderrFile.Name())
	defer stderrFile.Close()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = stdinFile
	cmd.Stderr = stderrFile
	if err := cmd.Run(); err != nil {
		msg := ""
		if _, seekErr := stderrFile.Seek(0, io.SeekStart); seekErr == nil {
			if data, readErr := io.ReadAll(stderrFile); readErr == nil {
				msg = strings.TrimSpace(string(data))
			}
		}
		if msg != "" {
			return fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

type candidate struct {
	name string
	args []string
}

var candidates = []candidate{
	{name: "wl-copy"},
	{name: "xclip", args: []string{"-selection", "clipboard"}},
	{name: "xsel", args: []string{"--clipboard", "--input"}},
}

// Copier tries available clipboard utilities in preference order.
type Copier struct {
	Runner   Runner
	LookPath func(string) (string, error)
}

// New returns a Copier using real commands.
func New() *Copier {
	return &Copier{Runner: ExecRunner{}, LookPath: exec.LookPath}
}

// Copy places text on the clipboard. It returns ErrUnavailable when no
// utility exists and the last command error when all available tools fail.
func (c *Copier) Copy(ctx context.Context, text string) error {
	if c.Runner == nil {
		return errors.New("clipboard runner is not available")
	}
	lookPath := c.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}

	var lastErr error
	found := false
	for _, cand := range candidates {
		if _, err := lookPath(cand.name); err != nil {
			continue
		}
		found = true
		if err := c.Runner.Run(ctx, cand.name, cand.args, strings.NewReader(text)); err != nil {
			lastErr = err
			continue
		}
		return nil
	}
	if !found {
		return ErrUnavailable
	}
	return fmt.Errorf("copy to clipboard: %w", lastErr)
}
