package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"s3s/internal/config"
	"s3s/internal/ui"
)

type memoryStore struct {
	cfg     config.Config
	has     bool
	loadErr error
	saveErr error
	saves   int
}

func (s *memoryStore) Load(context.Context) (config.Config, error) {
	if s.loadErr != nil {
		return config.Config{}, s.loadErr
	}
	if !s.has {
		return config.Config{}, config.ErrNotFound
	}
	return s.cfg, nil
}

func (s *memoryStore) Save(_ context.Context, cfg config.Config) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.cfg = cfg
	s.has = true
	s.saves++
	return nil
}

func (s *memoryStore) Delete(context.Context) error {
	s.has = false
	return nil
}

type scriptPrompter struct {
	lines    []string
	secrets  []string
	confirms []bool
	prompts  []string
}

func (p *scriptPrompter) ReadLine(prompt string) (string, error) {
	p.prompts = append(p.prompts, prompt)
	if len(p.lines) == 0 {
		return "", ui.ErrCanceled
	}
	v := p.lines[0]
	p.lines = p.lines[1:]
	return v, nil
}

func (p *scriptPrompter) ReadSecret(prompt string) (string, error) {
	p.prompts = append(p.prompts, prompt)
	if len(p.secrets) == 0 {
		return "", ui.ErrCanceled
	}
	v := p.secrets[0]
	p.secrets = p.secrets[1:]
	return v, nil
}

func (p *scriptPrompter) Confirm(prompt string) (bool, error) {
	p.prompts = append(p.prompts, prompt)
	if len(p.confirms) == 0 {
		return false, ui.ErrCanceled
	}
	v := p.confirms[0]
	p.confirms = p.confirms[1:]
	return v, nil
}

func oldConfig() config.Config {
	return config.Config{
		Endpoint:        "https://old.example.com",
		Bucket:          "old-bucket",
		AccessKey:       "OLDACCESS1234",
		SecretAccessKey: "old-secret-value",
		Region:          "old-region",
		ShareFolder:     "old-folder",
	}
}

func newSetupSvc(store config.Store, p ui.Prompter) (*Setup, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return &Setup{Store: store, Prompter: p, Out: &out, ErrOut: &errOut}, &out, &errOut
}

func TestSetupFirstRun(t *testing.T) {
	store := &memoryStore{}
	p := &scriptPrompter{
		lines:    []string{"https://s3.example.com", "bucket", "ACCESS1234", "ru-1", "s3s-share"},
		secrets:  []string{"top-secret"},
		confirms: []bool{true},
	}
	svc, out, errOut := newSetupSvc(store, p)
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if store.saves != 1 {
		t.Fatalf("saves = %d, want 1", store.saves)
	}
	if store.cfg.SecretAccessKey != "top-secret" || store.cfg.AccessKey != "ACCESS1234" {
		t.Fatalf("saved config = %#v", store.cfg)
	}
	all := out.String() + errOut.String()
	if strings.Contains(all, "top-secret") {
		t.Fatalf("secret leaked to output: %q", all)
	}
	if !strings.Contains(out.String(), "****1234") {
		t.Fatalf("summary does not mask access key: %q", out.String())
	}
	if !strings.Contains(out.String(), "Configuration saved") {
		t.Fatalf("missing success message: %q", out.String())
	}
}

func TestSetupExistingCancel(t *testing.T) {
	old := oldConfig()
	store := &memoryStore{cfg: old, has: true}
	p := &scriptPrompter{confirms: []bool{false}}
	svc, out, _ := newSetupSvc(store, p)
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if store.saves != 0 || store.cfg != old {
		t.Fatalf("configuration changed: %#v", store.cfg)
	}
	if !strings.Contains(out.String(), "WARNING") || !strings.Contains(out.String(), "not changed") {
		t.Fatalf("missing replacement warning or cancel message: %q", out.String())
	}
}

func TestSetupExistingFinalDeclineKeepsOld(t *testing.T) {
	old := oldConfig()
	store := &memoryStore{cfg: old, has: true}
	p := &scriptPrompter{
		lines:    []string{"", "", "", "", ""},
		secrets:  []string{""},
		confirms: []bool{true, false},
	}
	svc, out, _ := newSetupSvc(store, p)
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if store.saves != 0 || store.cfg != old {
		t.Fatalf("configuration changed: %#v", store.cfg)
	}
	if !strings.Contains(out.String(), "No changes were made") {
		t.Fatalf("missing cancel message: %q", out.String())
	}
}

func TestSetupRepromptsInvalidValues(t *testing.T) {
	store := &memoryStore{}
	p := &scriptPrompter{
		lines: []string{
			"not-a-url", "https://s3.example.com",
			"bucket", "ACCESS1234", "ru-1",
			"a//b", "shared",
		},
		secrets:  []string{"top-secret"},
		confirms: []bool{true},
	}
	svc, _, errOut := newSetupSvc(store, p)
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if store.cfg.ShareFolder != "shared" {
		t.Fatalf("folder = %q", store.cfg.ShareFolder)
	}
	if !strings.Contains(errOut.String(), "Invalid S3_URL") || !strings.Contains(errOut.String(), "Invalid S3_SHARE_FOLDER") {
		t.Fatalf("missing validation diagnostics: %q", errOut.String())
	}
}

func TestSetupRequiresNewSecretWhenAccessKeyChanges(t *testing.T) {
	old := oldConfig()
	store := &memoryStore{cfg: old, has: true}
	p := &scriptPrompter{
		lines:    []string{"", "", "NEWACCESS", "", ""},
		secrets:  []string{"", "new-secret"},
		confirms: []bool{true, true},
	}
	svc, _, errOut := newSetupSvc(store, p)
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if store.cfg.AccessKey != "NEWACCESS" || store.cfg.SecretAccessKey != "new-secret" {
		t.Fatalf("saved config = %#v", store.cfg)
	}
	if !strings.Contains(errOut.String(), "required") {
		t.Fatalf("expected secret requirement diagnostic, got %q", errOut.String())
	}
}

func TestSetupSaveFailureKeepsOld(t *testing.T) {
	old := oldConfig()
	store := &memoryStore{cfg: old, has: true, saveErr: errors.New("keyring locked")}
	p := &scriptPrompter{
		lines:    []string{"", "", "", "", ""},
		secrets:  []string{""},
		confirms: []bool{true, true},
	}
	svc, _, _ := newSetupSvc(store, p)
	err := svc.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "keyring locked") {
		t.Fatalf("Run error = %v, want save error", err)
	}
	if store.cfg != old {
		t.Fatalf("old configuration changed: %#v", store.cfg)
	}
}

func TestSetupFirstRunRequiresSecret(t *testing.T) {
	store := &memoryStore{}
	p := &scriptPrompter{
		lines:    []string{"https://s3.example.com", "bucket", "ACCESS1234", "ru-1", "s3s-share"},
		secrets:  []string{"", "top-secret"},
		confirms: []bool{true},
	}
	svc, _, errOut := newSetupSvc(store, p)
	if err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if store.cfg.SecretAccessKey != "top-secret" {
		t.Fatalf("secret = %q", store.cfg.SecretAccessKey)
	}
	if !strings.Contains(errOut.String(), "required") {
		t.Fatalf("missing required diagnostic: %q", errOut.String())
	}
}

func TestSetupEOFLeavesOld(t *testing.T) {
	old := oldConfig()
	store := &memoryStore{cfg: old, has: true}
	p := &scriptPrompter{confirms: []bool{true}}
	svc, _, _ := newSetupSvc(store, p)
	if err := svc.Run(context.Background()); !errors.Is(err, ui.ErrCanceled) {
		t.Fatalf("Run error = %v, want ErrCanceled", err)
	}
	if store.cfg != old || store.saves != 0 {
		t.Fatalf("configuration changed: %#v", store.cfg)
	}
}

func TestSetupNilDependencies(t *testing.T) {
	if err := (&Setup{}).Run(context.Background()); err == nil {
		t.Fatal("expected error for missing store")
	}
	svc := &Setup{Store: &memoryStore{}, Out: io.Discard}
	if err := svc.Run(context.Background()); err == nil {
		t.Fatal("expected error for missing prompter")
	}
}
