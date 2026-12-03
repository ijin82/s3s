package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"s3s/internal/s3"
)

type listStorage struct {
	objects []s3.Object
	err     error
	folder  string
}

func (s *listStorage) EnsureFolder(context.Context, string) error { return nil }
func (s *listStorage) Upload(context.Context, string, io.Reader, int64, string) error {
	return nil
}
func (s *listStorage) List(_ context.Context, folder string) ([]s3.Object, error) {
	s.folder = folder
	return s.objects, s.err
}
func (s *listStorage) Delete(context.Context, string) error         { return nil }
func (s *listStorage) Exists(context.Context, string) (bool, error) { return false, nil }

func TestListEmpty(t *testing.T) {
	var out bytes.Buffer
	svc := &List{Config: uploadConfig(), Storage: &listStorage{}, Out: &out}
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.String() != "No files in s3s-share.\n" {
		t.Fatalf("output = %q", out.String())
	}
}

func TestListTable(t *testing.T) {
	modified := time.Date(2023, 11, 14, 22, 13, 0, 0, time.Local)
	storage := &listStorage{objects: []s3.Object{
		{Key: "s3s-share/a.txt", Size: 5, LastModified: modified},
		{Key: "s3s-share/long-name.bin", Size: 2048, LastModified: modified},
	}}
	var out bytes.Buffer
	svc := &List{Config: uploadConfig(), Storage: storage, Out: &out}
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if storage.folder != "s3s-share" {
		t.Fatalf("folder = %q", storage.folder)
	}
	text := out.String()
	for _, want := range []string{
		"#  NAME",
		"1  a.txt",
		"2  long-name.bin",
		"5 B",
		"2.0 KiB",
		"2023-11-14 22:13",
		"Total: 2 files, 2.0 KiB",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
}

func TestListFiltersMarkers(t *testing.T) {
	storage := &listStorage{objects: []s3.Object{
		{Key: "s3s-share/", Size: 0},
		{Key: "other/file.txt", Size: 1},
		{Key: "s3s-share/real.txt", Size: 1},
	}}
	var out bytes.Buffer
	svc := &List{Config: uploadConfig(), Storage: storage, Out: &out}
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Contains(out.String(), "other/file.txt") || !strings.Contains(out.String(), "real.txt") {
		t.Fatalf("output = %q", out.String())
	}
	if !strings.Contains(out.String(), "Total: 1 file") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestListErrors(t *testing.T) {
	svc := &List{Config: uploadConfig(), Storage: &listStorage{err: errors.New("list failed")}}
	if err := svc.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "list failed") {
		t.Fatalf("error = %v", err)
	}
	if err := (&List{}).Run(context.Background()); err == nil {
		t.Fatal("expected missing storage error")
	}
}

func TestListNilOutput(t *testing.T) {
	svc := &List{Config: uploadConfig(), Storage: &listStorage{}}
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
}
