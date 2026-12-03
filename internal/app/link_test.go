package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestLinkByName(t *testing.T) {
	storage := &deleteStorage{objects: deleteFiles()}
	clip := &fakeClipboard{}
	var out, errOut bytes.Buffer
	svc := &Link{
		Config: uploadConfig(), Storage: storage, Clipboard: clip,
		Prompter: &scriptPrompter{}, Out: &out, ErrOut: &errOut,
	}
	if err := svc.Run(context.Background(), "a.txt"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := "https://s3.example.com/bucket/s3s-share/a.txt"
	if strings.TrimSpace(out.String()) != want {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
	if clip.text != want {
		t.Fatalf("clipboard = %q, want %q", clip.text, want)
	}
	if errOut.String() != "" {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestLinkInteractiveByNumber(t *testing.T) {
	storage := &deleteStorage{objects: deleteFiles()}
	clip := &fakeClipboard{}
	p := &scriptPrompter{lines: []string{"2"}}
	var out bytes.Buffer
	svc := &Link{
		Config: uploadConfig(), Storage: storage, Clipboard: clip,
		Prompter: p, Out: &out,
	}
	if err := svc.Run(context.Background(), ""); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "a.txt") || !strings.Contains(out.String(), "b.txt") {
		t.Fatalf("output missing file table: %q", out.String())
	}
	if !strings.Contains(out.String(), "https://s3.example.com/bucket/s3s-share/b.txt") {
		t.Fatalf("output missing URL: %q", out.String())
	}
	if len(p.prompts) == 0 || !strings.Contains(p.prompts[0], "number or name") {
		t.Fatalf("prompts = %#v", p.prompts)
	}
}

func TestLinkCancellation(t *testing.T) {
	storage := &deleteStorage{objects: deleteFiles()}
	clip := &fakeClipboard{}
	var out bytes.Buffer
	svc := &Link{
		Config: uploadConfig(), Storage: storage, Clipboard: clip,
		Prompter: &scriptPrompter{lines: []string{""}}, Out: &out,
	}
	if err := svc.Run(context.Background(), ""); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if clip.text != "" {
		t.Fatalf("clipboard was called with %q", clip.text)
	}
	if !strings.Contains(out.String(), "Link canceled") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestLinkEmptyFolder(t *testing.T) {
	var out bytes.Buffer
	svc := &Link{
		Config: uploadConfig(), Storage: &deleteStorage{},
		Prompter: &scriptPrompter{}, Out: &out,
	}
	if err := svc.Run(context.Background(), ""); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "No files") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestLinkSelectionError(t *testing.T) {
	svc := &Link{
		Config: uploadConfig(), Storage: &deleteStorage{objects: deleteFiles()},
		Prompter: &scriptPrompter{}, Out: io.Discard,
	}
	for _, selector := range []string{"0", "3", "missing.txt"} {
		if err := svc.Run(context.Background(), selector); err == nil {
			t.Errorf("selector %q: expected error", selector)
		}
	}
}

func TestLinkClipboardFailureIsWarning(t *testing.T) {
	clip := &fakeClipboard{err: errors.New("no clipboard")}
	var out, errOut bytes.Buffer
	svc := &Link{
		Config: uploadConfig(), Storage: &deleteStorage{objects: deleteFiles()}, Clipboard: clip,
		Prompter: &scriptPrompter{}, Out: &out, ErrOut: &errOut,
	}
	if err := svc.Run(context.Background(), "a.txt"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(errOut.String(), "warning: could not copy the link") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestLinkNilClipboardWarns(t *testing.T) {
	var errOut bytes.Buffer
	svc := &Link{
		Config: uploadConfig(), Storage: &deleteStorage{objects: deleteFiles()},
		Prompter: &scriptPrompter{}, Out: io.Discard, ErrOut: &errOut,
	}
	if err := svc.Run(context.Background(), "a.txt"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(errOut.String(), "warning: could not copy the link") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestLinkErrors(t *testing.T) {
	if err := (&Link{}).Run(context.Background(), "1"); err == nil {
		t.Fatal("expected missing storage error")
	}
	if err := (&Link{Storage: &deleteStorage{}}).Run(context.Background(), "1"); err == nil {
		t.Fatal("expected missing prompter error")
	}
	svc := &Link{
		Config: uploadConfig(), Storage: &deleteStorage{listErr: errors.New("list failed")},
		Prompter: &scriptPrompter{},
	}
	if err := svc.Run(context.Background(), "1"); err == nil || !strings.Contains(err.Error(), "list failed") {
		t.Fatalf("error = %v", err)
	}
}
