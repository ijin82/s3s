// Package secrets stores the S3 configuration in the Linux Secret Service
// through GNOME Keyring. No plaintext fallback is provided.
package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"

	"s3s/internal/config"
)

const (
	// Service is the Secret Service collection label used by this application.
	Service = "s3s"
	// Item is the single entry that contains the configuration.
	Item = "default"
)

// Store implements config.Store on top of Secret Service.
type Store struct{}

// NewStore returns a Secret Service-backed configuration store.
func NewStore() *Store {
	return &Store{}
}

// Load reads and validates the stored configuration.
func (s *Store) Load(ctx context.Context) (config.Config, error) {
	if err := ctx.Err(); err != nil {
		return config.Config{}, err
	}
	payload, err := keyring.Get(Service, Item)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return config.Config{}, fmt.Errorf("%w: run 's3s setup' or 's3s install --from-env .env'", config.ErrNotFound)
		}
		return config.Config{}, fmt.Errorf("read configuration from Secret Service: %w", err)
	}

	var cfg config.Config
	if err := json.Unmarshal([]byte(payload), &cfg); err != nil {
		return config.Config{}, fmt.Errorf("stored configuration is corrupt: %w", err)
	}
	normalized, err := cfg.Normalize()
	if err != nil {
		return config.Config{}, fmt.Errorf("stored configuration is invalid: %w", err)
	}
	return normalized, nil
}

// Save validates and writes the configuration as one Secret Service entry.
func (s *Store) Save(ctx context.Context, cfg config.Config) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	normalized, err := cfg.Normalize()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	payload, err := json.Marshal(normalized)
	if err != nil {
		return fmt.Errorf("encode configuration: %w", err)
	}
	if err := keyring.Set(Service, Item, string(payload)); err != nil {
		return fmt.Errorf("save configuration to Secret Service: %w", err)
	}
	return nil
}

// Delete removes the stored configuration. It is idempotent.
func (s *Store) Delete(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := keyring.Delete(Service, Item); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("delete configuration from Secret Service: %w", err)
	}
	return nil
}
