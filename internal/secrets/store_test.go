package secrets

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"s3s/internal/config"
)

func testConfig() config.Config {
	return config.Config{
		Endpoint:        "https://s3.example.com",
		Bucket:          "bucket",
		AccessKey:       "access-key",
		SecretAccessKey: "super-secret-value",
		Region:          "ru-1",
		ShareFolder:     "s3s-share",
	}
}

func TestStoreRoundTrip(t *testing.T) {
	keyring.MockInit()
	store := NewStore()
	ctx := context.Background()

	if _, err := store.Load(ctx); !errors.Is(err, config.ErrNotFound) {
		t.Fatalf("Load before Save error = %v, want ErrNotFound", err)
	}

	want := testConfig()
	if err := store.Save(ctx, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != want {
		t.Fatalf("Load = %#v, want %#v", got, want)
	}

	raw, err := keyring.Get(Service, Item)
	if err != nil {
		t.Fatalf("raw Get: %v", err)
	}
	if !strings.Contains(raw, `"secret_access_key"`) {
		t.Fatalf("payload missing secret field: %s", raw)
	}
}

func TestStoreDeleteIsIdempotent(t *testing.T) {
	keyring.MockInit()
	store := NewStore()
	ctx := context.Background()
	if err := store.Save(ctx, testConfig()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Delete(ctx); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Delete(ctx); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
	if _, err := store.Load(ctx); !errors.Is(err, config.ErrNotFound) {
		t.Fatalf("Load after Delete error = %v, want ErrNotFound", err)
	}
}

func TestStoreKeyringError(t *testing.T) {
	sentinel := errors.New("keyring unavailable")
	keyring.MockInitWithError(sentinel)
	store := NewStore()
	ctx := context.Background()

	if _, err := store.Load(ctx); err == nil || !errors.Is(err, sentinel) {
		t.Fatalf("Load error = %v, want wrapped sentinel", err)
	}
	if err := store.Save(ctx, testConfig()); err == nil || !errors.Is(err, sentinel) {
		t.Fatalf("Save error = %v, want wrapped sentinel", err)
	}
	if err := store.Delete(ctx); err == nil || !errors.Is(err, sentinel) {
		t.Fatalf("Delete error = %v, want wrapped sentinel", err)
	}
}

func TestStoreRejectsInvalidConfig(t *testing.T) {
	keyring.MockInit()
	store := NewStore()
	cfg := testConfig()
	cfg.Bucket = ""
	if err := store.Save(context.Background(), cfg); err == nil {
		t.Fatal("expected Save to reject invalid config")
	}
}

func TestStoreCorruptPayload(t *testing.T) {
	keyring.MockInit()
	if err := keyring.Set(Service, Item, "{not-json"); err != nil {
		t.Fatalf("seed keyring: %v", err)
	}
	if _, err := NewStore().Load(context.Background()); err == nil {
		t.Fatal("expected corrupt payload error")
	}
}

func TestStoreContextCanceled(t *testing.T) {
	keyring.MockInit()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewStore().Load(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Load error = %v, want context.Canceled", err)
	}
}
