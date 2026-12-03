package cli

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
	"s3s/internal/ui"
)

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), args, Deps{
		Stdout: &stdout,
		Stderr: &stderr,
	})
	return code, stdout.String(), stderr.String()
}

func TestVersion(t *testing.T) {
	for _, command := range []string{"version", "v"} {
		t.Run(command, func(t *testing.T) {
			code, stdout, stderr := run(t, command)
			if code != 0 {
				t.Fatalf("exit code = %d, want 0", code)
			}
			if !strings.HasPrefix(stdout, "s3s ") || !strings.HasSuffix(stdout, "\n") {
				t.Fatalf("stdout = %q, want version line", stdout)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty", stderr)
			}
		})
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"h"}, {"-h"}, {"--help"}, {}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			code, stdout, stderr := run(t, args...)
			if code != 0 {
				t.Fatalf("exit code = %d, want 0", code)
			}
			if !strings.Contains(stdout, "Usage: s3s") {
				t.Fatalf("stdout = %q, want usage", stdout)
			}
			for _, alias := range []string{"upload, up", "list, ls", "delete, rm", "link, ln", "version, v", "help, h"} {
				if !strings.Contains(stdout, alias) {
					t.Errorf("usage missing alias %q", alias)
				}
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty", stderr)
			}
		})
	}
}

func TestUnknownCommand(t *testing.T) {
	code, stdout, stderr := run(t, "nope")
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "unknown command") || !strings.Contains(stderr, "Usage: s3s") {
		t.Fatalf("stderr = %q, want diagnostic and usage", stderr)
	}
}

type fakeStore struct {
	cfg config.Config
	err error
}

func (f *fakeStore) Load(context.Context) (config.Config, error) {
	return f.cfg, f.err
}

func (f *fakeStore) Save(context.Context, config.Config) error { return nil }
func (f *fakeStore) Delete(context.Context) error              { return nil }

func TestConfigShowMasksSecrets(t *testing.T) {
	store := &fakeStore{cfg: config.Config{
		Endpoint:        "https://s3.example.com",
		Bucket:          "bucket",
		AccessKey:       "AKIA12345678",
		SecretAccessKey: "super-secret-value",
		Region:          "ru-1",
		ShareFolder:     "s3s-share",
	}}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"config", "show"}, Deps{
		Stdout: &stdout, Stderr: &stderr, Store: store,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	out := stdout.String()
	if strings.Contains(out, "super-secret-value") || strings.Contains(out, "AKIA12345678") {
		t.Fatalf("output leaks a credential: %q", out)
	}
	for _, want := range []string{"****5678", "S3_SECRET_ACCESS_KEY: ********", "s3s-share"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q: %q", want, out)
		}
	}
}

func TestConfigCheckNotFound(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"config", "check"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store: &fakeStore{err: config.ErrNotFound},
	})
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "s3s setup") {
		t.Fatalf("stderr = %q, want setup hint", stderr.String())
	}
}

func TestConfigCheckOK(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"config", "check"}, Deps{
		Stdout: &stdout, Stderr: &stderr, Store: &fakeStore{cfg: config.Config{}},
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Configuration is valid") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestConfigRequiresSubcommand(t *testing.T) {
	code, stdout, stderr := run(t, "config")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "subcommand") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

type setupStore struct {
	cfg   config.Config
	saved bool
}

func (s *setupStore) Load(context.Context) (config.Config, error) {
	if !s.saved {
		return config.Config{}, config.ErrNotFound
	}
	return s.cfg, nil
}

func (s *setupStore) Save(_ context.Context, cfg config.Config) error {
	s.cfg = cfg
	s.saved = true
	return nil
}

func (s *setupStore) Delete(context.Context) error { s.saved = false; return nil }

type setupPrompter struct {
	lines    []string
	secrets  []string
	confirms []bool
}

func (p *setupPrompter) ReadLine(string) (string, error) {
	if len(p.lines) == 0 {
		return "", ui.ErrCanceled
	}
	v := p.lines[0]
	p.lines = p.lines[1:]
	return v, nil
}

func (p *setupPrompter) ReadSecret(string) (string, error) {
	if len(p.secrets) == 0 {
		return "", ui.ErrCanceled
	}
	v := p.secrets[0]
	p.secrets = p.secrets[1:]
	return v, nil
}

func (p *setupPrompter) Confirm(string) (bool, error) {
	if len(p.confirms) == 0 {
		return false, ui.ErrCanceled
	}
	v := p.confirms[0]
	p.confirms = p.confirms[1:]
	return v, nil
}

func TestSetupCommand(t *testing.T) {
	store := &setupStore{}
	p := &setupPrompter{
		lines:    []string{"https://s3.example.com", "bucket", "ACCESS1234", "ru-1", ""},
		secrets:  []string{"top-secret"},
		confirms: []bool{true},
	}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"setup"}, Deps{
		Stdout: &stdout, Stderr: &stderr, Store: store, Prompter: p,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !store.saved || store.cfg.ShareFolder != config.DefaultShareFolder {
		t.Fatalf("saved = %v, config = %#v", store.saved, store.cfg)
	}
	if strings.Contains(stdout.String(), "top-secret") || strings.Contains(stderr.String(), "top-secret") {
		t.Fatal("secret leaked to output")
	}
}

func TestSetupCommandCanceled(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"setup"}, Deps{
		Stdout: &stdout, Stderr: &stderr, Store: &setupStore{}, Prompter: &setupPrompter{},
	})
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "setup canceled") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestConfigShowNotFound(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"config", "show"}, Deps{
		Stdout: &stdout, Stderr: &stderr, Store: &fakeStore{err: config.ErrNotFound},
	})
	if code != 1 || stdout.String() != "" || !strings.Contains(stderr.String(), "s3s setup") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestConfigShowStoreError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"config", "show"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store: &fakeStore{err: errors.New("dbus unavailable")},
	})
	if code != 1 || !strings.Contains(stderr.String(), "dbus unavailable") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestConfigUnknownSubcommand(t *testing.T) {
	code, stdout, stderr := run(t, "config", "rm")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "unknown config subcommand") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestConfigStoreUnavailable(t *testing.T) {
	code, stdout, stderr := run(t, "config", "show")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "store is not available") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestSetupStoreUnavailable(t *testing.T) {
	code, stdout, stderr := run(t, "setup")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "store is not available") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

type cliStorage struct {
	data      []byte
	key       string
	exists    bool
	uploads   int
	fail      error
	ensureErr error
	listErr   error
	objects   []s3.Object
	deleted   []string
	deleteErr error
}

func (s *cliStorage) EnsureFolder(context.Context, string) error { return s.ensureErr }
func (s *cliStorage) Upload(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	if s.fail != nil {
		return s.fail
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.key = key
	s.data = data
	s.uploads++
	return nil
}
func (s *cliStorage) List(context.Context, string) ([]s3.Object, error) {
	return s.objects, s.listErr
}
func (s *cliStorage) Delete(_ context.Context, key string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.deleted = append(s.deleted, key)
	return nil
}
func (s *cliStorage) Exists(context.Context, string) (bool, error) { return s.exists, nil }

type cliClipboard struct {
	text string
	err  error
}

func (c *cliClipboard) Copy(_ context.Context, text string) error {
	c.text = text
	return c.err
}

func uploadStore() *setupStore {
	return &setupStore{cfg: config.Config{
		Endpoint:        "https://s3.example.com",
		Bucket:          "bucket",
		AccessKey:       "ACCESS",
		SecretAccessKey: "SECRET",
		Region:          "ru-1",
		ShareFolder:     "s3s-share",
	}, saved: true}
}

func writeUploadFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestUploadCommand(t *testing.T) {
	path := writeUploadFile(t)
	storage := &cliStorage{}
	clip := &cliClipboard{}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"upload", path}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
		Clipboard:  clip,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	want := "https://s3.example.com/bucket/s3s-share/a.txt"
	if strings.TrimSpace(stdout.String()) != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}
	if storage.key != "s3s-share/a.txt" || string(storage.data) != "hello" {
		t.Fatalf("stored %q = %q", storage.key, storage.data)
	}
	if clip.text != want {
		t.Fatalf("clipboard = %q", clip.text)
	}
	if !strings.Contains(stderr.String(), "100%") {
		t.Fatalf("stderr = %q, want progress", stderr.String())
	}
}

func TestUploadCommandCollisionAndOverwrite(t *testing.T) {
	path := writeUploadFile(t)
	storage := &cliStorage{exists: true}
	deps := Deps{
		Stdout: io.Discard, Stderr: io.Discard,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
	}
	if code := Run(context.Background(), []string{"upload", path}, deps); code != 1 {
		t.Fatalf("collision exit code = %d, want 1", code)
	}
	if code := Run(context.Background(), []string{"upload", "--overwrite", path}, deps); code != 0 {
		t.Fatalf("overwrite exit code = %d, want 0", code)
	}
	if storage.uploads != 1 {
		t.Fatalf("uploads = %d, want 1", storage.uploads)
	}
}

func TestUploadCommandUsage(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"upload"}, 2},
		{[]string{"upload", "--bad"}, 2},
		{[]string{"upload", "-h"}, 0},
		{[]string{"upload", "a", "b"}, 2},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), tc.args, Deps{Stdout: &stdout, Stderr: &stderr})
		if code != tc.code {
			t.Errorf("args %v: code = %d, want %d (stderr=%q)", tc.args, code, tc.code, stderr.String())
		}
	}
}

func TestUploadCommandConfigAndStorageErrors(t *testing.T) {
	path := writeUploadFile(t)
	notFound := &setupStore{}
	var stderr bytes.Buffer
	code := Run(context.Background(), []string{"upload", path}, Deps{
		Stdout: io.Discard, Stderr: &stderr, Store: notFound,
	})
	if code != 1 || !strings.Contains(stderr.String(), "no S3 configuration") {
		t.Fatalf("not found: code=%d stderr=%q", code, stderr.String())
	}

	stderr.Reset()
	code = Run(context.Background(), []string{"upload", path}, Deps{
		Stdout: io.Discard, Stderr: &stderr, Store: uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return nil, errors.New("client failed") },
	})
	if code != 1 || !strings.Contains(stderr.String(), "client failed") {
		t.Fatalf("factory: code=%d stderr=%q", code, stderr.String())
	}

	stderr.Reset()
	code = Run(context.Background(), []string{"upload", path}, Deps{
		Stdout: io.Discard, Stderr: &stderr, Store: uploadStore(),
	})
	if code != 1 || !strings.Contains(stderr.String(), "storage is not available") {
		t.Fatalf("nil storage: code=%d stderr=%q", code, stderr.String())
	}
}

func TestListCommand(t *testing.T) {
	storage := &cliStorage{objects: []s3.Object{
		{Key: "s3s-share/a.txt", Size: 5},
	}}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"list"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "a.txt") || !strings.Contains(stdout.String(), "Total: 1 file") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestListCommandErrors(t *testing.T) {
	var stderr bytes.Buffer
	deps := Deps{Stdout: io.Discard, Stderr: &stderr, Store: uploadStore()}
	if code := Run(context.Background(), []string{"list", "extra"}, deps); code != 2 {
		t.Fatalf("extra arg code = %d, want 2", code)
	}
	stderr.Reset()
	if code := Run(context.Background(), []string{"list"}, deps); code != 1 || !strings.Contains(stderr.String(), "storage is not available") {
		t.Fatalf("nil storage: code=%d stderr=%q", code, stderr.String())
	}
	stderr.Reset()
	deps.NewStorage = func(config.Config) (s3.Storage, error) { return &cliStorage{listErr: errors.New("list broke")}, nil }
	if code := Run(context.Background(), []string{"list"}, deps); code != 1 || !strings.Contains(stderr.String(), "list broke") {
		t.Fatalf("list error: code=%d stderr=%q", code, stderr.String())
	}
}

func deleteStorage() *cliStorage {
	return &cliStorage{objects: []s3.Object{
		{Key: "s3s-share/a.txt", Size: 5},
		{Key: "s3s-share/b.txt", Size: 10},
	}}
}

func TestDeleteCommandYes(t *testing.T) {
	storage := deleteStorage()
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"delete", "--yes", "1"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if len(storage.deleted) != 1 || storage.deleted[0] != "s3s-share/a.txt" {
		t.Fatalf("deleted = %#v", storage.deleted)
	}
	if !strings.Contains(stdout.String(), "Deleted") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestDeleteCommandInteractive(t *testing.T) {
	storage := deleteStorage()
	p := &setupPrompter{lines: []string{"b.txt"}, confirms: []bool{true}}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"delete"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
		Prompter:   p,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if len(storage.deleted) != 1 || storage.deleted[0] != "s3s-share/b.txt" {
		t.Fatalf("deleted = %#v", storage.deleted)
	}
}

func TestDeleteCommandCancellation(t *testing.T) {
	storage := deleteStorage()
	p := &setupPrompter{lines: []string{"1"}, confirms: []bool{false}}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"delete"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
		Prompter:   p,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if len(storage.deleted) != 0 {
		t.Fatalf("deleted = %#v", storage.deleted)
	}
	if !strings.Contains(stdout.String(), "Delete canceled") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestDeleteCommandUsageAndErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"delete", "1", "2"}, 2},
		{[]string{"delete", "--bad"}, 2},
		{[]string{"delete", "-h"}, 0},
	} {
		var stderr bytes.Buffer
		code := Run(context.Background(), tc.args, Deps{Stdout: io.Discard, Stderr: &stderr})
		if code != tc.code {
			t.Errorf("args %v: code = %d, want %d (stderr=%q)", tc.args, code, tc.code, stderr.String())
		}
	}
	var stderr bytes.Buffer
	code := Run(context.Background(), []string{"delete", "--yes", "1"}, Deps{
		Stdout: io.Discard, Stderr: &stderr,
		Store: uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) {
			s := deleteStorage()
			s.deleteErr = errors.New("delete broke")
			return s, nil
		},
	})
	if code != 1 || !strings.Contains(stderr.String(), "delete broke") {
		t.Fatalf("delete error: code=%d stderr=%q", code, stderr.String())
	}
}

func writeCLIEnv(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	content := "S3_URL=https://s3.example.com\nS3_BUCKET=bucket\nS3_ACCESS_KEY=ACCESS1234\nS3_SECRET_ACCESS_KEY=SECRET\nS3_REGION=ru-1\nS3_SHARE_FOLDER=s3s-share\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func installFixture(t *testing.T) (string, string, *setupStore) {
	t.Helper()
	home := t.TempDir()
	source := filepath.Join(home, "source")
	if err := os.WriteFile(source, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return home, source, &setupStore{}
}

func TestInstallCommandFromEnv(t *testing.T) {
	home, source, store := installFixture(t)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"install", "--from-env", writeCLIEnv(t)}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:          store,
		HomeDir:        home,
		ExecutablePath: source,
		PathEnv:        "/usr/bin",
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	target := filepath.Join(home, ".local", "bin", "s3s")
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("target not installed: %v", err)
	}
	if !store.saved {
		t.Fatal("credentials were not stored")
	}
	if !strings.Contains(stdout.String(), "Installed s3s") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestInstallCommandSetup(t *testing.T) {
	home, source, store := installFixture(t)
	p := &setupPrompter{
		lines:    []string{"https://s3.example.com", "bucket", "ACCESS1234", "ru-1", ""},
		secrets:  []string{"SECRET"},
		confirms: []bool{true},
	}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"install"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:          store,
		HomeDir:        home,
		ExecutablePath: source,
		PathEnv:        "/usr/bin",
		Prompter:       p,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !store.saved {
		t.Fatal("credentials were not stored")
	}
}

func TestUninstallCommand(t *testing.T) {
	home, source, store := installFixture(t)
	target := filepath.Join(home, ".local", "bin", "s3s")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	store.cfg = config.Config{
		Endpoint: "https://s3.example.com", Bucket: "bucket", AccessKey: "A",
		SecretAccessKey: "S", Region: "ru-1", ShareFolder: "s3s-share",
	}
	store.saved = true
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"uninstall", "--yes"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:          store,
		HomeDir:        home,
		ExecutablePath: source,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("target still exists: %v", err)
	}
	if store.saved {
		t.Fatal("credentials were not removed")
	}
}

func TestInstallUninstallUsageAndErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"install", "extra"}, 2},
		{[]string{"install", "-h"}, 0},
		{[]string{"uninstall", "extra"}, 2},
		{[]string{"uninstall", "-h"}, 0},
	} {
		var stderr bytes.Buffer
		code := Run(context.Background(), tc.args, Deps{Stdout: io.Discard, Stderr: &stderr})
		if code != tc.code {
			t.Errorf("args %v: code = %d, want %d (stderr=%q)", tc.args, code, tc.code, stderr.String())
		}
	}

	home, source, store := installFixture(t)
	var stderr bytes.Buffer
	code := Run(context.Background(), []string{"install", "--from-env", filepath.Join(home, "missing")}, Deps{
		Stdout: io.Discard, Stderr: &stderr,
		Store: store, HomeDir: home, ExecutablePath: source,
	})
	if code != 1 || !strings.Contains(stderr.String(), "load") {
		t.Fatalf("missing env: code=%d stderr=%q", code, stderr.String())
	}
}

func TestUploadShortcuts(t *testing.T) {
	for _, args := range [][]string{
		{"up"},
		{},
	} {
		t.Run(strings.Join(args, "-"), func(t *testing.T) {
			path := writeUploadFile(t)
			storage := &cliStorage{}
			clip := &cliClipboard{}
			deps := Deps{
				Stdout: io.Discard, Stderr: io.Discard,
				Store:      uploadStore(),
				NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
				Clipboard:  clip,
			}
			runArgs := args
			if len(runArgs) == 0 {
				runArgs = []string{path}
			} else {
				runArgs = append(runArgs, path)
			}
			if code := Run(context.Background(), runArgs, deps); code != 0 {
				t.Fatalf("exit code = %d", code)
			}
			if storage.key != "s3s-share/"+filepath.Base(path) || string(storage.data) != "hello" {
				t.Fatalf("stored %q = %q", storage.key, storage.data)
			}
			if clip.text == "" {
				t.Fatal("clipboard was not called")
			}
		})
	}
}

func TestBareDirectoryIsTreatedAsUpload(t *testing.T) {
	var stderr bytes.Buffer
	code := Run(context.Background(), []string{t.TempDir()}, Deps{
		Stdout: io.Discard, Stderr: &stderr, Store: uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return &cliStorage{}, nil },
	})
	if code != 1 || !strings.Contains(stderr.String(), "directory") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestListAndDeleteAliases(t *testing.T) {
	storage := &cliStorage{objects: []s3.Object{{Key: "s3s-share/a.txt", Size: 5}}}
	var stdout, stderr bytes.Buffer
	deps := Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
	}
	if code := Run(context.Background(), []string{"ls"}, deps); code != 0 {
		t.Fatalf("ls exit code = %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "a.txt") {
		t.Fatalf("ls output = %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run(context.Background(), []string{"rm", "--yes", "1"}, deps); code != 0 {
		t.Fatalf("rm exit code = %d, stderr=%q", code, stderr.String())
	}
	if len(storage.deleted) != 1 || storage.deleted[0] != "s3s-share/a.txt" {
		t.Fatalf("deleted = %#v", storage.deleted)
	}
}

func TestLinkCommand(t *testing.T) {
	storage := deleteStorage()
	clip := &cliClipboard{}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"link", "1"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
		Clipboard:  clip,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	want := "https://s3.example.com/bucket/s3s-share/a.txt"
	if strings.TrimSpace(stdout.String()) != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}
	if clip.text != want {
		t.Fatalf("clipboard = %q, want %q", clip.text, want)
	}
}

func TestLinkCommandInteractiveAndAlias(t *testing.T) {
	storage := deleteStorage()
	p := &setupPrompter{lines: []string{"b.txt"}}
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"ln"}, Deps{
		Stdout: &stdout, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return storage, nil },
		Clipboard:  &cliClipboard{},
		Prompter:   p,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "b.txt") || !strings.Contains(stdout.String(), "/b.txt") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestLinkCommandUsageAndErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"link", "1", "2"}, 2},
		{[]string{"link", "--bad"}, 2},
		{[]string{"link", "-h"}, 0},
	} {
		var stderr bytes.Buffer
		code := Run(context.Background(), tc.args, Deps{Stdout: io.Discard, Stderr: &stderr})
		if code != tc.code {
			t.Errorf("args %v: code = %d, want %d (stderr=%q)", tc.args, code, tc.code, stderr.String())
		}
	}
	var stderr bytes.Buffer
	code := Run(context.Background(), []string{"link", "1"}, Deps{
		Stdout: io.Discard, Stderr: &stderr,
		Store:      uploadStore(),
		NewStorage: func(config.Config) (s3.Storage, error) { return &cliStorage{listErr: errors.New("list broke")}, nil },
	})
	if code != 1 || !strings.Contains(stderr.String(), "list broke") {
		t.Fatalf("link error: code=%d stderr=%q", code, stderr.String())
	}
}
