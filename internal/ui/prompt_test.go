package ui

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestTerminalReadLineAndConfirm(t *testing.T) {
	var out bytes.Buffer
	p := NewTerminal(strings.NewReader("hello\n\ny\nn\nmaybe\n"), &out)
	if got, err := p.ReadLine("name: "); err != nil || got != "hello" {
		t.Fatalf("ReadLine = %q, %v", got, err)
	}
	if ok, err := p.Confirm("empty"); err != nil || ok {
		t.Fatalf("empty Confirm = %v, %v", ok, err)
	}
	if ok, err := p.Confirm("yes"); err != nil || !ok {
		t.Fatalf("yes Confirm = %v, %v", ok, err)
	}
	if ok, err := p.Confirm("no"); err != nil || ok {
		t.Fatalf("no Confirm = %v, %v", ok, err)
	}
	if ok, err := p.Confirm("maybe"); err != nil || ok {
		t.Fatalf("maybe Confirm = %v, %v", ok, err)
	}
	if !strings.Contains(out.String(), "[y/N]") {
		t.Fatalf("output = %q, want confirmation prompts", out.String())
	}
}

func TestTerminalReadSecretWithoutEcho(t *testing.T) {
	var out bytes.Buffer
	p := NewTerminal(strings.NewReader("topsecret\n"), &out)
	got, err := p.ReadSecret("secret: ")
	if err != nil {
		t.Fatalf("ReadSecret: %v", err)
	}
	if got != "topsecret" {
		t.Fatalf("value = %q", got)
	}
	if strings.Contains(out.String(), "topsecret") {
		t.Fatalf("secret leaked to prompt output: %q", out.String())
	}
}

func TestTerminalEOF(t *testing.T) {
	p := NewTerminal(strings.NewReader(""), io.Discard)
	if _, err := p.ReadLine("x: "); !errors.Is(err, ErrCanceled) {
		t.Fatalf("ReadLine error = %v, want ErrCanceled", err)
	}
	p = NewTerminal(strings.NewReader(""), io.Discard)
	if _, err := p.ReadSecret("x: "); !errors.Is(err, ErrCanceled) {
		t.Fatalf("ReadSecret error = %v, want ErrCanceled", err)
	}
	p = NewTerminal(strings.NewReader(""), io.Discard)
	if _, err := p.Confirm("x"); !errors.Is(err, ErrCanceled) {
		t.Fatalf("Confirm error = %v, want ErrCanceled", err)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestTerminalReadSecretOnTTY(t *testing.T) {
	var out bytes.Buffer
	p := NewTerminal(strings.NewReader(""), &out)
	p.tty = true
	p.readPassword = func(int) ([]byte, error) { return []byte("hidden-value"), nil }
	got, err := p.ReadSecret("secret: ")
	if err != nil {
		t.Fatalf("ReadSecret: %v", err)
	}
	if got != "hidden-value" {
		t.Fatalf("value = %q", got)
	}
	if strings.Contains(out.String(), "hidden-value") {
		t.Fatalf("secret leaked: %q", out.String())
	}
}

func TestTerminalReadSecretOnTTYError(t *testing.T) {
	p := NewTerminal(strings.NewReader(""), io.Discard)
	p.tty = true
	p.readPassword = func(int) ([]byte, error) { return nil, errors.New("no tty") }
	if _, err := p.ReadSecret("secret: "); err == nil {
		t.Fatal("expected error")
	}

	p = NewTerminal(strings.NewReader(""), io.Discard)
	p.tty = true
	p.readPassword = func(int) ([]byte, error) { return nil, io.EOF }
	if _, err := p.ReadSecret("secret: "); !errors.Is(err, ErrCanceled) {
		t.Fatalf("error = %v, want ErrCanceled", err)
	}
}

func TestTerminalReadErrors(t *testing.T) {
	sentinel := errors.New("read failed")
	p := NewTerminal(failingReader{err: sentinel}, io.Discard)
	if _, err := p.ReadLine("x: "); err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("ReadLine error = %v", err)
	}
	p = NewTerminal(failingReader{err: sentinel}, io.Discard)
	if _, err := p.ReadSecret("x: "); err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("ReadSecret error = %v", err)
	}
}

func TestNewTerminalWithNilStreams(t *testing.T) {
	p := NewTerminal(nil, nil)
	if _, err := p.ReadLine("x: "); !errors.Is(err, ErrCanceled) {
		t.Fatalf("error = %v, want ErrCanceled", err)
	}
}
