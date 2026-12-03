package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"s3s/internal/config"
	"s3s/internal/s3"
)

type fakeStorage struct {
	ensureFolder string
	ensureErr    error
	exists       bool
	existsErr    error
	uploadKey    string
	uploadData   []byte
	uploadSize   int64
	contentType  string
	uploadErr    error
	uploads      int
}

func (s *fakeStorage) EnsureFolder(_ context.Context, folder string) error {
	s.ensureFolder = folder
	return s.ensureErr
}

func (s *fakeStorage) Upload(_ context.Context, key string, r io.Reader, size int64, contentType string) error {
	if s.uploadErr != nil {
		return s.uploadErr
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.uploadKey = key
	s.uploadData = data
	s.uploadSize = size
	s.contentType = contentType
	s.uploads++
	return nil
}

func (s *fakeStorage) List(context.Context, string) ([]s3.Object, error) { return nil, nil }
func (s *fakeStorage) Delete(context.Context, string) error              { return nil }
func (s *fakeStorage) Exists(context.Context, string) (bool, error)      { return s.exists, s.existsErr }

type fakeClipboard struct {
	text string
	err  error
}

func (c *fakeClipboard) Copy(_ context.Context, text string) error {
	c.text = text
	return c.err
}

func uploadConfig() config.Config {
	return config.Config{
		Endpoint:        "https://s3.example.com",
		Bucket:          "bucket",
		AccessKey:       "ACCESS",
		SecretAccessKey: "super-secret-value",
		Region:          "ru-1",
		ShareFolder:     "s3s-share",
	}
}

func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newUpload(storage *fakeStorage, clip *fakeClipboard) (*Upload, *bytes.Buffer, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut, progressOut bytes.Buffer
	svc := &Upload{
		Config:      uploadConfig(),
		Storage:     storage,
		Out:         &out,
		ErrOut:      &errOut,
		ProgressOut: &progressOut,
	}
	if clip != nil {
		svc.Clipboard = clip
	}
	return svc, &out, &errOut, &progressOut
}

func TestUploadSuccess(t *testing.T) {
	path := writeTempFile(t, "hello world.txt", "hello")
	storage := &fakeStorage{}
	clip := &fakeClipboard{}
	svc, out, errOut, progressOut := newUpload(storage, clip)
	if err := svc.Run(context.Background(), path, false); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if storage.ensureFolder != "s3s-share" {
		t.Fatalf("ensure folder = %q", storage.ensureFolder)
	}
	if storage.uploadKey != "s3s-share/hello world.txt" || string(storage.uploadData) != "hello" {
		t.Fatalf("upload = %q %q", storage.uploadKey, storage.uploadData)
	}
	if storage.uploadSize != 5 || storage.contentType != "text/plain; charset=utf-8" {
		t.Fatalf("size=%d type=%q", storage.uploadSize, storage.contentType)
	}
	wantLink := "https://s3.example.com/bucket/s3s-share/hello%20world.txt"
	if strings.TrimSpace(out.String()) != wantLink {
		t.Fatalf("stdout = %q, want %q", out.String(), wantLink)
	}
	if clip.text != wantLink {
		t.Fatalf("clipboard = %q, want %q", clip.text, wantLink)
	}
	if !strings.Contains(progressOut.String(), "100%") {
		t.Fatalf("progress = %q, want 100%%", progressOut.String())
	}
	if errOut.String() != "" {
		t.Fatalf("stderr = %q", errOut.String())
	}
	if strings.Contains(out.String()+errOut.String()+progressOut.String(), "super-secret-value") {
		t.Fatal("secret leaked to output")
	}
}

func TestUploadCollision(t *testing.T) {
	path := writeTempFile(t, "a.txt", "hello")
	storage := &fakeStorage{exists: true}
	svc, _, _, _ := newUpload(storage, &fakeClipboard{})
	err := svc.Run(context.Background(), path, false)
	if err == nil || !strings.Contains(err.Error(), "--overwrite") {
		t.Fatalf("error = %v", err)
	}
	if storage.uploads != 0 {
		t.Fatalf("uploads = %d, want 0", storage.uploads)
	}
}

func TestUploadOverwrite(t *testing.T) {
	path := writeTempFile(t, "a.txt", "hello")
	storage := &fakeStorage{exists: true}
	svc, _, _, _ := newUpload(storage, &fakeClipboard{})
	if err := svc.Run(context.Background(), path, true); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if storage.uploads != 1 {
		t.Fatalf("uploads = %d, want 1", storage.uploads)
	}
}

func TestUploadErrors(t *testing.T) {
	path := writeTempFile(t, "a.txt", "hello")
	tests := []struct {
		name    string
		storage *fakeStorage
		path    string
		want    string
	}{
		{name: "ensure", storage: &fakeStorage{ensureErr: errors.New("ensure failed")}, path: path, want: "prepare share folder"},
		{name: "exists", storage: &fakeStorage{existsErr: errors.New("head failed")}, path: path, want: "check remote object"},
		{name: "upload", storage: &fakeStorage{uploadErr: errors.New("put failed")}, path: path, want: "upload"},
		{name: "missing", storage: &fakeStorage{}, path: filepath.Join(t.TempDir(), "missing"), want: "stat"},
		{name: "directory", storage: &fakeStorage{}, path: t.TempDir(), want: "directory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, _, _ := newUpload(tt.storage, &fakeClipboard{})
			err := svc.Run(context.Background(), tt.path, false)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestUploadClipboardFailureIsWarning(t *testing.T) {
	path := writeTempFile(t, "a.txt", "hello")
	clip := &fakeClipboard{err: errors.New("no clipboard")}
	svc, out, errOut, _ := newUpload(&fakeStorage{}, clip)
	if err := svc.Run(context.Background(), path, false); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.Len() == 0 {
		t.Fatal("link was not printed")
	}
	if !strings.Contains(errOut.String(), "warning: could not copy the link to the clipboard") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestUploadNilClipboardWarns(t *testing.T) {
	path := writeTempFile(t, "a.txt", "hello")
	svc, _, errOut, _ := newUpload(&fakeStorage{}, nil)
	if err := svc.Run(context.Background(), path, false); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(errOut.String(), "warning: could not copy the link to the clipboard") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestUploadNoStorage(t *testing.T) {
	svc := &Upload{}
	if err := svc.Run(context.Background(), "x", false); err == nil {
		t.Fatal("expected error")
	}
}
