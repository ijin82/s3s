package config_test

import (
	"errors"
	"strings"
	"testing"

	"s3s/internal/config"
)

func validConfig() config.Config {
	return config.Config{
		Endpoint:        "https://s3.example.com",
		Bucket:          "bucket",
		AccessKey:       "access",
		SecretAccessKey: "secret",
		Region:          "ru-1",
		ShareFolder:     "s3s-share",
	}
}

func TestParseEnv(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    map[string]string
		wantErr bool
	}{
		{
			name:  "basic and comments",
			input: "# comment\nA=1\n\nB = two \n",
			want:  map[string]string{"A": "1", "B": "two"},
		},
		{
			name:  "quotes and hash inside value",
			input: "A=\"hello world\"\nB='single'\nC=value#not-comment\n",
			want:  map[string]string{"A": "hello world", "B": "single", "C": "value#not-comment"},
		},
		{
			name:  "crlf and duplicate last wins",
			input: "A=1\r\nA=2\r\n",
			want:  map[string]string{"A": "2"},
		},
		{
			name:  "empty value",
			input: "A=\n",
			want:  map[string]string{"A": ""},
		},
		{
			name:    "missing equals",
			input:   "A\n",
			wantErr: true,
		},
		{
			name:    "unterminated quote",
			input:   "A=\"value\n",
			wantErr: true,
		},
		{
			name:    "empty key",
			input:   "=value\n",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.ParseEnv(strings.NewReader(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %#v, want %#v", got, tt.want)
			}
			for k, v := range tt.want {
				if got[k] != v {
					t.Fatalf("got[%q] = %q, want %q", k, got[k], v)
				}
			}
		})
	}
}

func TestConfigFromMapDefaultsFolder(t *testing.T) {
	cfg, err := config.ConfigFromMap(map[string]string{
		config.EnvEndpoint:  "https://s3.example.com/",
		config.EnvBucket:    "bucket",
		config.EnvAccessKey: "access",
		config.EnvSecretKey: "secret",
		config.EnvRegion:    "ru-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ShareFolder != config.DefaultShareFolder {
		t.Fatalf("ShareFolder = %q, want %q", cfg.ShareFolder, config.DefaultShareFolder)
	}
	if cfg.Endpoint != "https://s3.example.com" {
		t.Fatalf("Endpoint = %q, want trailing slash trimmed", cfg.Endpoint)
	}
}

func TestNormalizeFolder(t *testing.T) {
	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{input: "", want: "s3s-share"},
		{input: "  s3s  ", want: "s3s"},
		{input: "folder/", want: "folder"},
		{input: "/folder", wantErr: true},
		{input: `folder\sub`, wantErr: true},
		{input: "a//b", wantErr: true},
		{input: "a/./b", wantErr: true},
		{input: "a/../b", wantErr: true},
		{input: "a\x00b", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := config.NormalizeFolder(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*config.Config)
		wantErr bool
	}{
		{name: "valid"},
		{name: "empty endpoint", mutate: func(c *config.Config) { c.Endpoint = "" }, wantErr: true},
		{name: "ftp endpoint", mutate: func(c *config.Config) { c.Endpoint = "ftp://example.com" }, wantErr: true},
		{name: "missing host", mutate: func(c *config.Config) { c.Endpoint = "https:///path" }, wantErr: true},
		{name: "query endpoint", mutate: func(c *config.Config) { c.Endpoint = "https://example.com/?x=1" }, wantErr: true},
		{name: "missing bucket", mutate: func(c *config.Config) { c.Bucket = "" }, wantErr: true},
		{name: "bucket slash", mutate: func(c *config.Config) { c.Bucket = "a/b" }, wantErr: true},
		{name: "missing access key", mutate: func(c *config.Config) { c.AccessKey = "" }, wantErr: true},
		{name: "missing secret", mutate: func(c *config.Config) { c.SecretAccessKey = "" }, wantErr: true},
		{name: "missing region", mutate: func(c *config.Config) { c.Region = "" }, wantErr: true},
		{name: "control in bucket", mutate: func(c *config.Config) { c.Bucket = "a\x01b" }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			if tt.mutate != nil {
				tt.mutate(&cfg)
			}
			_, err := cfg.Normalize()
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestMaskAccessKey(t *testing.T) {
	tests := map[string]string{
		"":             "(not set)",
		"abcd":         "****",
		"abcdefgh":     "****efgh",
		"verylongkey9": "****key9",
	}
	for input, want := range tests {
		if got := config.MaskAccessKey(input); got != want {
			t.Errorf("MaskAccessKey(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestJoinObjectKey(t *testing.T) {
	key, err := config.JoinObjectKey("s3s-share", "photo.jpg")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "s3s-share/photo.jpg" {
		t.Fatalf("key = %q", key)
	}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`, "a\x00b"} {
		if _, err := config.JoinObjectKey("s3s-share", name); err == nil {
			t.Errorf("JoinObjectKey(%q) expected error", name)
		}
	}
}

func TestPublicURL(t *testing.T) {
	cfg := validConfig()
	tests := []struct {
		key  string
		want string
	}{
		{"s3s-share/hello world.txt", "https://s3.example.com/bucket/s3s-share/hello%20world.txt"},
		{"s3s-share/файл.txt", "https://s3.example.com/bucket/s3s-share/%D1%84%D0%B0%D0%B9%D0%BB.txt"},
		{"s3s-share/a#b?.txt", "https://s3.example.com/bucket/s3s-share/a%23b%3F.txt"},
		{"s3s-share/100%.txt", "https://s3.example.com/bucket/s3s-share/100%25.txt"},
		{"nested/dir/file.txt", "https://s3.example.com/bucket/nested/dir/file.txt"},
	}
	for _, tt := range tests {
		got, err := config.PublicURL(cfg, tt.key)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != tt.want {
			t.Errorf("PublicURL(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
}

func TestStoreNotFoundSentinel(t *testing.T) {
	if !errors.Is(config.ErrNotFound, config.ErrNotFound) {
		t.Fatal("sentinel must match itself")
	}
}
