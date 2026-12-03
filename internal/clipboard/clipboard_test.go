package clipboard

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	available map[string]bool
	fail      map[string]bool
	calls     []string
	inputs    []string
}

func (r *fakeRunner) lookPath(name string) (string, error) {
	if r.available[name] {
		return "/usr/bin/" + name, nil
	}
	return "", errors.New("not found")
}

func (r *fakeRunner) Run(_ context.Context, name string, args []string, stdin io.Reader) error {
	data, _ := io.ReadAll(stdin)
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	r.inputs = append(r.inputs, string(data))
	if r.fail[name] {
		return errors.New(name + " failed")
	}
	return nil
}

func TestCopyPrefersWayland(t *testing.T) {
	runner := &fakeRunner{available: map[string]bool{"wl-copy": true, "xclip": true}}
	c := &Copier{Runner: runner, LookPath: runner.lookPath}
	if err := c.Copy(context.Background(), "https://example.com/a"); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if len(runner.calls) != 1 || runner.calls[0] != "wl-copy " {
		t.Fatalf("calls = %#v", runner.calls)
	}
	if runner.inputs[0] != "https://example.com/a" {
		t.Fatalf("input = %q", runner.inputs[0])
	}
}

func TestCopyFallsBack(t *testing.T) {
	runner := &fakeRunner{
		available: map[string]bool{"wl-copy": true, "xclip": true, "xsel": true},
		fail:      map[string]bool{"wl-copy": true, "xclip": true},
	}
	c := &Copier{Runner: runner, LookPath: runner.lookPath}
	if err := c.Copy(context.Background(), "text"); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	want := []string{"wl-copy ", "xclip -selection clipboard", "xsel --clipboard --input"}
	if strings.Join(runner.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %#v, want %#v", runner.calls, want)
	}
}

func TestCopyUnavailable(t *testing.T) {
	runner := &fakeRunner{available: map[string]bool{}}
	c := &Copier{Runner: runner, LookPath: runner.lookPath}
	if err := c.Copy(context.Background(), "text"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
}

func TestCopyAllFail(t *testing.T) {
	runner := &fakeRunner{
		available: map[string]bool{"xclip": true},
		fail:      map[string]bool{"xclip": true},
	}
	c := &Copier{Runner: runner, LookPath: runner.lookPath}
	if err := c.Copy(context.Background(), "text"); err == nil || !strings.Contains(err.Error(), "xclip failed") {
		t.Fatalf("error = %v", err)
	}
}

func TestCopyNoRunner(t *testing.T) {
	if err := (&Copier{}).Copy(context.Background(), "x"); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecRunner(t *testing.T) {
	err := (ExecRunner{}).Run(context.Background(), "sh", []string{"-c", "cat >/dev/null"}, strings.NewReader("data"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	err = (ExecRunner{}).Run(context.Background(), "sh", []string{"-c", "echo boom >&2; exit 3"}, strings.NewReader(""))
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("stderr error = %v", err)
	}
	err = (ExecRunner{}).Run(context.Background(), "s3s-command-that-does-not-exist", nil, strings.NewReader(""))
	if err == nil {
		t.Fatal("expected missing command error")
	}
}

func TestExecRunnerDoesNotWaitForBackgroundChild(t *testing.T) {
	start := time.Now()
	err := (ExecRunner{}).Run(context.Background(), "sh", []string{"-c", "sleep 5 &"}, strings.NewReader("data"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Run waited for the background child: %s", elapsed)
	}
}
