package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"s3s/internal/s3"
)

type deleteStorage struct {
	objects   []s3.Object
	listErr   error
	deleteErr error
	deleted   []string
}

func (s *deleteStorage) EnsureFolder(context.Context, string) error { return nil }
func (s *deleteStorage) Upload(context.Context, string, io.Reader, int64, string) error {
	return nil
}
func (s *deleteStorage) List(context.Context, string) ([]s3.Object, error) {
	return s.objects, s.listErr
}
func (s *deleteStorage) Delete(_ context.Context, key string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.deleted = append(s.deleted, key)
	return nil
}
func (s *deleteStorage) Exists(context.Context, string) (bool, error) { return false, nil }

func deleteFiles() []s3.Object {
	return []s3.Object{
		{Key: "s3s-share/a.txt", Size: 5},
		{Key: "s3s-share/b.txt", Size: 10},
	}
}

func TestDeleteByNumberConfirmed(t *testing.T) {
	storage := &deleteStorage{objects: deleteFiles()}
	p := &scriptPrompter{confirms: []bool{true}}
	var out bytes.Buffer
	svc := &Delete{Config: uploadConfig(), Storage: storage, Prompter: p, Out: &out}
	if err := svc.Run(context.Background(), "2", false); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(storage.deleted) != 1 || storage.deleted[0] != "s3s-share/b.txt" {
		t.Fatalf("deleted = %#v", storage.deleted)
	}
	if !strings.Contains(out.String(), "Deleted \"b.txt\"") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestDeleteByNameYes(t *testing.T) {
	storage := &deleteStorage{objects: deleteFiles()}
	p := &scriptPrompter{}
	svc := &Delete{Config: uploadConfig(), Storage: storage, Prompter: p}
	if err := svc.Run(context.Background(), "a.txt", true); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(storage.deleted) != 1 || storage.deleted[0] != "s3s-share/a.txt" {
		t.Fatalf("deleted = %#v", storage.deleted)
	}
	if len(p.prompts) != 0 {
		t.Fatalf("prompts = %#v, --yes should skip confirmation", p.prompts)
	}
}

func TestDeleteInteractiveSelection(t *testing.T) {
	storage := &deleteStorage{objects: deleteFiles()}
	p := &scriptPrompter{lines: []string{"1"}, confirms: []bool{true}}
	var out bytes.Buffer
	svc := &Delete{Config: uploadConfig(), Storage: storage, Prompter: p, Out: &out}
	if err := svc.Run(context.Background(), "", false); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(storage.deleted) != 1 || storage.deleted[0] != "s3s-share/a.txt" {
		t.Fatalf("deleted = %#v", storage.deleted)
	}
	if len(p.prompts) == 0 || !strings.Contains(p.prompts[0], "Enter number or name") {
		t.Fatalf("prompts = %#v", p.prompts)
	}
	if !strings.Contains(out.String(), "a.txt") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestDeleteCancellation(t *testing.T) {
	tests := []struct {
		name     string
		selector string
		prompt   *scriptPrompter
	}{
		{name: "empty selection", prompt: &scriptPrompter{lines: []string{""}}},
		{name: "declined confirmation", selector: "1", prompt: &scriptPrompter{confirms: []bool{false}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := &deleteStorage{objects: deleteFiles()}
			var out bytes.Buffer
			svc := &Delete{Config: uploadConfig(), Storage: storage, Prompter: tt.prompt, Out: &out}
			if err := svc.Run(context.Background(), tt.selector, false); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if len(storage.deleted) != 0 {
				t.Fatalf("deleted = %#v, want none", storage.deleted)
			}
			if !strings.Contains(out.String(), "Delete canceled") {
				t.Fatalf("output = %q", out.String())
			}
		})
	}
}

func TestDeleteSelectionErrors(t *testing.T) {
	storage := &deleteStorage{objects: deleteFiles()}
	p := &scriptPrompter{}
	svc := &Delete{Config: uploadConfig(), Storage: storage, Prompter: p}
	for _, selector := range []string{"0", "3", "missing.txt", "../a.txt"} {
		err := svc.Run(context.Background(), selector, true)
		if err == nil {
			t.Errorf("selector %q: expected error", selector)
		}
	}
	if len(storage.deleted) != 0 {
		t.Fatalf("deleted = %#v", storage.deleted)
	}
}

func TestDeleteEmptyFolder(t *testing.T) {
	storage := &deleteStorage{}
	var out bytes.Buffer
	svc := &Delete{Config: uploadConfig(), Storage: storage, Prompter: &scriptPrompter{}, Out: &out}
	if err := svc.Run(context.Background(), "", true); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "No files") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestDeleteErrors(t *testing.T) {
	if err := (&Delete{}).Run(context.Background(), "1", true); err == nil {
		t.Fatal("expected missing storage error")
	}
	if err := (&Delete{Storage: &deleteStorage{}}).Run(context.Background(), "1", true); err == nil {
		t.Fatal("expected missing prompter error")
	}

	storage := &deleteStorage{objects: deleteFiles(), deleteErr: errors.New("delete failed")}
	svc := &Delete{Config: uploadConfig(), Storage: storage, Prompter: &scriptPrompter{}, Out: io.Discard}
	if err := svc.Run(context.Background(), "1", true); err == nil || !strings.Contains(err.Error(), "delete failed") {
		t.Fatalf("error = %v", err)
	}

	storage = &deleteStorage{listErr: errors.New("list failed")}
	svc = &Delete{Config: uploadConfig(), Storage: storage, Prompter: &scriptPrompter{}}
	if err := svc.Run(context.Background(), "1", true); err == nil || !strings.Contains(err.Error(), "list failed") {
		t.Fatalf("error = %v", err)
	}
}
