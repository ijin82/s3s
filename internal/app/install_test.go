package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"s3s/internal/config"
	"s3s/internal/ui"
)

func installerHome(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	source := filepath.Join(home, "source-s3s")
	if err := os.WriteFile(source, []byte("fake binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return home, source
}

func envFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	content := strings.Join([]string{
		"S3_URL=https://s3.example.com",
		"S3_BUCKET=bucket",
		"S3_ACCESS_KEY=ACCESS1234",
		"S3_SECRET_ACCESS_KEY=very-secret-value",
		"S3_REGION=ru-1",
		"S3_SHARE_FOLDER=s3s-share",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newInstaller(home, source string, store config.Store, p ui.Prompter) (*Installer, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return &Installer{
		Store:          store,
		Prompter:       p,
		Out:            &out,
		ErrOut:         &errOut,
		HomeDir:        home,
		ExecutablePath: source,
		PathEnv:        "/usr/bin",
	}, &out, &errOut
}

func TestInstallFromEnv(t *testing.T) {
	home, source := installerHome(t)
	store := &memoryStore{}
	installer, out, _ := newInstaller(home, source, store, &scriptPrompter{})
	if err := installer.Install(context.Background(), envFile(t)); err != nil {
		t.Fatalf("Install: %v", err)
	}
	target := filepath.Join(home, ".local", "bin", "s3s")
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read installed binary: %v", err)
	}
	if string(data) != "fake binary" {
		t.Fatalf("installed content = %q", data)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %o, want 755", info.Mode().Perm())
	}
	if !store.has || store.cfg.AccessKey != "ACCESS1234" {
		t.Fatalf("stored config = %#v", store.cfg)
	}
	if strings.Contains(out.String(), "very-secret-value") {
		t.Fatal("secret leaked to install output")
	}
	if !strings.Contains(out.String(), "Installed s3s") || !strings.Contains(out.String(), "PATH") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestInstallExistingEnvWarnsAndCancels(t *testing.T) {
	home, source := installerHome(t)
	old := oldConfig()
	store := &memoryStore{cfg: old, has: true}
	p := &scriptPrompter{confirms: []bool{false}}
	installer, out, _ := newInstaller(home, source, store, p)
	if err := installer.Install(context.Background(), envFile(t)); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !strings.Contains(out.String(), "WARNING") || !strings.Contains(out.String(), "Install canceled") {
		t.Fatalf("output = %q", out.String())
	}
	if store.cfg != old || store.saves != 0 {
		t.Fatalf("configuration changed: %#v", store.cfg)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "s3s")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("binary was installed after cancel: %v", err)
	}
}

func TestInstallExistingEnvReplaces(t *testing.T) {
	home, source := installerHome(t)
	old := oldConfig()
	store := &memoryStore{cfg: old, has: true}
	p := &scriptPrompter{confirms: []bool{true}}
	installer, _, _ := newInstaller(home, source, store, p)
	if err := installer.Install(context.Background(), envFile(t)); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if store.cfg.AccessKey != "ACCESS1234" {
		t.Fatalf("config = %#v", store.cfg)
	}
}

func TestInstallSetupWhenNoConfig(t *testing.T) {
	home, source := installerHome(t)
	store := &memoryStore{}
	p := &scriptPrompter{
		lines:    []string{"https://s3.example.com", "bucket", "ACCESS1234", "ru-1", ""},
		secrets:  []string{"very-secret-value"},
		confirms: []bool{true},
	}
	installer, _, _ := newInstaller(home, source, store, p)
	if err := installer.Install(context.Background(), ""); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !store.has || store.cfg.ShareFolder != config.DefaultShareFolder {
		t.Fatalf("stored = %#v", store.cfg)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "s3s")); err != nil {
		t.Fatalf("binary not installed: %v", err)
	}
}

func TestInstallSetupCanceled(t *testing.T) {
	home, source := installerHome(t)
	store := &memoryStore{}
	installer, _, _ := newInstaller(home, source, store, &scriptPrompter{})
	err := installer.Install(context.Background(), "")
	if !errors.Is(err, ui.ErrCanceled) {
		t.Fatalf("error = %v, want ErrCanceled", err)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".local", "bin", "s3s")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("binary exists after canceled setup: %v", statErr)
	}
}

func TestInstallCopyFailureRollsBackNewConfig(t *testing.T) {
	home, _ := installerHome(t)
	store := &memoryStore{}
	installer, _, _ := newInstaller(home, "/does/not/exist", store, &scriptPrompter{})
	if err := installer.Install(context.Background(), envFile(t)); err == nil {
		t.Fatal("expected copy error")
	}
	if store.has {
		t.Fatalf("partial configuration left behind: %#v", store.cfg)
	}
}

func TestInstallCopyFailureRestoresOldConfig(t *testing.T) {
	home, _ := installerHome(t)
	old := oldConfig()
	store := &memoryStore{cfg: old, has: true}
	installer, _, _ := newInstaller(home, "/does/not/exist", store, &scriptPrompter{confirms: []bool{true}})
	if err := installer.Install(context.Background(), envFile(t)); err == nil {
		t.Fatal("expected copy error")
	}
	if store.cfg != old {
		t.Fatalf("old config not restored: %#v", store.cfg)
	}
}

func TestInstallSaveFailureLeavesNoBinary(t *testing.T) {
	home, source := installerHome(t)
	store := &memoryStore{saveErr: errors.New("keyring locked")}
	installer, _, _ := newInstaller(home, source, store, &scriptPrompter{})
	err := installer.Install(context.Background(), envFile(t))
	if err == nil || !strings.Contains(err.Error(), "keyring locked") {
		t.Fatalf("error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".local", "bin", "s3s")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("binary exists after save failure: %v", statErr)
	}
}

func TestInstallWhenAlreadyTarget(t *testing.T) {
	home, _ := installerHome(t)
	target := filepath.Join(home, ".local", "bin", "s3s")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("installed binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{cfg: oldConfig(), has: true}
	installer, out, _ := newInstaller(home, target, store, &scriptPrompter{})
	if err := installer.Install(context.Background(), ""); err != nil {
		t.Fatalf("Install: %v", err)
	}
	data, _ := os.ReadFile(target)
	if string(data) != "installed binary" {
		t.Fatalf("target was overwritten: %q", data)
	}
	if !strings.Contains(out.String(), "Existing S3 credentials were kept") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestInstallPathHintSuppressedWhenInPath(t *testing.T) {
	home, source := installerHome(t)
	store := &memoryStore{cfg: oldConfig(), has: true}
	installer, out, _ := newInstaller(home, source, store, &scriptPrompter{})
	installer.PathEnv = filepath.Join(home, ".local", "bin") + ":/usr/bin"
	if err := installer.Install(context.Background(), ""); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if strings.Contains(out.String(), "Add ~/.local/bin") {
		t.Fatalf("unexpected PATH hint: %q", out.String())
	}
}

func TestUninstall(t *testing.T) {
	home, source := installerHome(t)
	target := filepath.Join(home, ".local", "bin", "s3s")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(home, ".local", "bin", "other")
	if err := os.WriteFile(other, []byte("keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{cfg: oldConfig(), has: true}
	installer, _, _ := newInstaller(home, source, store, &scriptPrompter{confirms: []bool{true}})
	if err := installer.Uninstall(context.Background(), false); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("target still exists: %v", err)
	}
	if store.has {
		t.Fatal("configuration was not deleted")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("unrelated file was removed: %v", err)
	}
}

func TestUninstallCancelAndIdempotent(t *testing.T) {
	home, source := installerHome(t)
	target := filepath.Join(home, ".local", "bin", "s3s")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{cfg: oldConfig(), has: true}
	installer, out, _ := newInstaller(home, source, store, &scriptPrompter{confirms: []bool{false}})
	if err := installer.Uninstall(context.Background(), false); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("target removed after cancel: %v", err)
	}
	if !store.has || !strings.Contains(out.String(), "Uninstall canceled") {
		t.Fatalf("store=%v output=%q", store.has, out.String())
	}

	installer.Prompter = &scriptPrompter{}
	if err := installer.Uninstall(context.Background(), true); err != nil {
		t.Fatalf("second Uninstall: %v", err)
	}
	if err := installer.Uninstall(context.Background(), true); err != nil {
		t.Fatalf("idempotent Uninstall: %v", err)
	}
}

func TestUninstallRefusesDirectory(t *testing.T) {
	home, source := installerHome(t)
	target := filepath.Join(home, ".local", "bin", "s3s")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{cfg: oldConfig(), has: true}
	installer, _, _ := newInstaller(home, source, store, &scriptPrompter{})
	if err := installer.Uninstall(context.Background(), true); err == nil {
		t.Fatal("expected directory refusal")
	}
	if !store.has {
		t.Fatal("credentials should not be deleted when file removal is refused")
	}
}

func TestUninstallRefusesSymlink(t *testing.T) {
	home, source := installerHome(t)
	target := filepath.Join(home, ".local", "bin", "s3s")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/tmp", target); err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{cfg: oldConfig(), has: true}
	installer, _, _ := newInstaller(home, source, store, &scriptPrompter{})
	if err := installer.Uninstall(context.Background(), true); err == nil {
		t.Fatal("expected symlink refusal")
	}
}

func TestInstallerMissingDependencies(t *testing.T) {
	if err := (&Installer{}).Install(context.Background(), ""); err == nil {
		t.Fatal("expected missing store error")
	}
	if err := (&Installer{Store: &memoryStore{}}).Install(context.Background(), ""); err == nil {
		t.Fatal("expected missing prompter error")
	}
	if err := (&Installer{}).Uninstall(context.Background(), true); err == nil {
		t.Fatal("expected missing store error")
	}
	if err := (&Installer{Store: &memoryStore{}}).Uninstall(context.Background(), true); err == nil {
		t.Fatal("expected missing prompter error")
	}
}
