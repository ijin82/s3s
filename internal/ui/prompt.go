// Package ui provides terminal prompts and formatting helpers.
package ui

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// ErrCanceled indicates that the user ended input or cancelled a prompt.
var ErrCanceled = errors.New("canceled")

// Prompter abstracts interactive input so setup can be tested deterministically.
type Prompter interface {
	ReadLine(prompt string) (string, error)
	ReadSecret(prompt string) (string, error)
	Confirm(prompt string) (bool, error)
}

// Terminal implements Prompter on top of an input and output stream.
type Terminal struct {
	in           io.Reader
	out          io.Writer
	reader       *bufio.Reader
	tty          bool
	readPassword func(fd int) ([]byte, error)
}

// NewTerminal creates a terminal prompter. If in is an *os.File attached to a
// terminal, secrets are read without echo.
func NewTerminal(in io.Reader, out io.Writer) *Terminal {
	if in == nil {
		in = strings.NewReader("")
	}
	if out == nil {
		out = io.Discard
	}
	t := &Terminal{in: in, out: out, reader: bufio.NewReader(in)}
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		t.tty = true
		t.readPassword = term.ReadPassword
	}
	return t
}

// ReadLine prints prompt and returns one trimmed line.
func (t *Terminal) ReadLine(prompt string) (string, error) {
	fmt.Fprint(t.out, prompt)
	line, err := t.reader.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		if errors.Is(err, io.EOF) {
			return "", ErrCanceled
		}
		return "", fmt.Errorf("read input: %w", err)
	}
	return strings.TrimSpace(line), nil
}

// ReadSecret prints prompt and reads a value without echo on a real terminal.
func (t *Terminal) ReadSecret(prompt string) (string, error) {
	fmt.Fprint(t.out, prompt)
	if t.tty && t.readPassword != nil {
		data, err := t.readPassword(0)
		fmt.Fprintln(t.out)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", ErrCanceled
			}
			return "", fmt.Errorf("read secret: %w", err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	line, err := t.reader.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		if errors.Is(err, io.EOF) {
			return "", ErrCanceled
		}
		return "", fmt.Errorf("read secret: %w", err)
	}
	return strings.TrimSpace(line), nil
}

// Confirm asks a yes/no question. The default is no; any answer other than
// yes is treated as no.
func (t *Terminal) Confirm(prompt string) (bool, error) {
	answer, err := t.ReadLine(prompt + " [y/N] ")
	if err != nil {
		return false, err
	}
	switch strings.ToLower(answer) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}
