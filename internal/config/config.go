// Package config defines the S3 settings, their validation, the local .env
// importer, and helpers for building object keys and public links.
package config

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// DefaultShareFolder is used when S3_SHARE_FOLDER is empty.
const DefaultShareFolder = "s3s-share"

// Environment variable names understood by the importer.
const (
	EnvEndpoint  = "S3_URL"
	EnvBucket    = "S3_BUCKET"
	EnvAccessKey = "S3_ACCESS_KEY"
	EnvSecretKey = "S3_SECRET_ACCESS_KEY"
	EnvRegion    = "S3_REGION"
	EnvFolder    = "S3_SHARE_FOLDER"
)

// ErrNotFound is returned by a Store when no configuration has been saved yet.
var ErrNotFound = errors.New("configuration not found")

// Config contains all settings required to use the S3 bucket.
type Config struct {
	Endpoint        string `json:"endpoint"`
	Bucket          string `json:"bucket"`
	AccessKey       string `json:"access_key"`
	SecretAccessKey string `json:"secret_access_key"`
	Region          string `json:"region"`
	ShareFolder     string `json:"share_folder"`
}

// Store persists and retrieves the configuration. Production uses the OS
// secret store; tests inject in-memory implementations.
type Store interface {
	Load(ctx context.Context) (Config, error)
	Save(ctx context.Context, cfg Config) error
	Delete(ctx context.Context) error
}

// Normalize trims user input, applies defaults, and validates the result.
func (c Config) Normalize() (Config, error) {
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	c.Endpoint = strings.TrimRight(c.Endpoint, "/")
	c.Bucket = strings.TrimSpace(c.Bucket)
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	c.SecretAccessKey = strings.TrimSpace(c.SecretAccessKey)
	c.Region = strings.TrimSpace(c.Region)

	folder, err := NormalizeFolder(c.ShareFolder)
	if err != nil {
		return Config{}, err
	}
	c.ShareFolder = folder

	if err := ValidateEndpoint(c.Endpoint); err != nil {
		return Config{}, err
	}
	if err := ValidateBucket(c.Bucket); err != nil {
		return Config{}, err
	}
	if err := ValidateAccessKey(c.AccessKey); err != nil {
		return Config{}, err
	}
	if err := ValidateSecretAccessKey(c.SecretAccessKey); err != nil {
		return Config{}, err
	}
	if err := ValidateRegion(c.Region); err != nil {
		return Config{}, err
	}

	return c, nil
}

// ValidateEndpoint checks that the endpoint is an absolute HTTP(S) URL without
// credentials, query, or fragment.
func ValidateEndpoint(endpoint string) error {
	if endpoint == "" {
		return errors.New("S3_URL is required")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return errors.New("S3_URL must be a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("S3_URL must use http or https")
	}
	if u.Host == "" {
		return errors.New("S3_URL must include a host")
	}
	if u.User != nil {
		return errors.New("S3_URL must not contain credentials")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return errors.New("S3_URL must not contain a query or fragment")
	}
	return nil
}

// NormalizeFolder normalizes S3_SHARE_FOLDER and rejects unsafe prefixes.
func NormalizeFolder(raw string) (string, error) {
	folder := strings.TrimSpace(raw)
	if folder == "" {
		return DefaultShareFolder, nil
	}
	if strings.HasPrefix(folder, "/") || strings.HasPrefix(folder, "\\") {
		return "", errors.New("S3_SHARE_FOLDER must be a relative prefix")
	}
	folder = strings.TrimRight(folder, "/")
	if folder == "" {
		return "", errors.New("S3_SHARE_FOLDER must not be empty")
	}
	for _, r := range folder {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("S3_SHARE_FOLDER must not contain control characters")
		}
	}
	if strings.Contains(folder, "\\") {
		return "", errors.New("S3_SHARE_FOLDER must not contain backslashes")
	}
	for _, part := range strings.Split(folder, "/") {
		switch part {
		case "":
			return "", errors.New("S3_SHARE_FOLDER must not contain empty path segments")
		case ".", "..":
			return "", errors.New("S3_SHARE_FOLDER must not contain '.' or '..' segments")
		}
	}
	return folder, nil
}

// ValidateBucket checks the required bucket name.
func ValidateBucket(bucket string) error {
	if err := validateSingleValue("S3_BUCKET", bucket); err != nil {
		return err
	}
	if strings.Contains(bucket, "/") {
		return errors.New("S3_BUCKET must not contain '/'")
	}
	return nil
}

// ValidateAccessKey checks the required access key.
func ValidateAccessKey(key string) error {
	return validateSingleValue("S3_ACCESS_KEY", key)
}

// ValidateSecretAccessKey checks the required secret access key.
func ValidateSecretAccessKey(key string) error {
	return validateSingleValue("S3_SECRET_ACCESS_KEY", key)
}

// ValidateRegion checks the required region.
func ValidateRegion(region string) error {
	return validateSingleValue("S3_REGION", region)
}

func validateSingleValue(name, value string) error {
	if value == "" {
		return errors.New(name + " is required")
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return errors.New(name + " must not contain control characters")
		}
	}
	return nil
}

// MaskAccessKey returns a safe representation of the access key.
func MaskAccessKey(key string) string {
	if key == "" {
		return "(not set)"
	}
	if len(key) <= 4 {
		return "****"
	}
	return "****" + key[len(key)-4:]
}

// JoinObjectKey builds a key inside the configured share folder. name must be a
// single path segment so callers cannot escape the folder.
func JoinObjectKey(folder, name string) (string, error) {
	folder, err := NormalizeFolder(folder)
	if err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("file name must not be empty")
	}
	if name == "." || name == ".." {
		return "", errors.New("invalid file name")
	}
	if strings.ContainsAny(name, "/\\") {
		return "", errors.New("file name must not contain path separators")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("file name must not contain control characters")
		}
	}
	return folder + "/" + name, nil
}

// PublicURL builds the public path-style link for an object.
func PublicURL(cfg Config, key string) (string, error) {
	if cfg.Bucket == "" {
		return "", errors.New("bucket is required")
	}
	if key == "" {
		return "", errors.New("object key is required")
	}
	escapedKey := escapeObjectKey(key)
	return strings.TrimRight(cfg.Endpoint, "/") + "/" + url.PathEscape(cfg.Bucket) + "/" + escapedKey, nil
}

func escapeObjectKey(key string) string {
	parts := strings.Split(key, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
