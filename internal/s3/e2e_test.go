package s3

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"s3s/internal/config"
)

// TestE2E exercises the real S3 endpoint. It is skipped unless S3S_E2E=1 and
// reads credentials only from a local .env file. It never uses the configured
// share folder, and it removes every object it creates.
func TestE2E(t *testing.T) {
	if os.Getenv("S3S_E2E") != "1" {
		t.Skip("set S3S_E2E=1 to run the real S3 test")
	}
	envPath := os.Getenv("S3S_E2E_ENV_FILE")
	if envPath == "" {
		envPath = filepath.Join("..", "..", ".env")
	}
	cfg, err := config.LoadConfigFile(envPath)
	if err != nil {
		t.Fatalf("load E2E configuration: %v", err)
	}

	prefix := fmt.Sprintf("s3s-e2e-%d", time.Now().UnixNano())
	cfg.ShareFolder = prefix
	client, err := New(cfg)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		objects, err := client.List(cleanupCtx, prefix)
		if err != nil {
			t.Errorf("cleanup list: %v", err)
			return
		}
		for _, obj := range objects {
			if err := client.Delete(cleanupCtx, obj.Key); err != nil {
				t.Errorf("cleanup delete %q: %v", obj.Key, err)
			}
		}
		if _, err := client.api.DeleteObject(cleanupCtx, &awss3.DeleteObjectInput{
			Bucket: aws.String(cfg.Bucket),
			Key:    aws.String(prefix + "/"),
		}); err != nil {
			t.Errorf("cleanup folder marker: %v", err)
		}
	})

	if err := client.EnsureFolder(ctx, prefix); err != nil {
		t.Fatalf("EnsureFolder: %v", err)
	}

	key, err := config.JoinObjectKey(prefix, "e2e.txt")
	if err != nil {
		t.Fatalf("JoinObjectKey: %v", err)
	}
	payload := []byte("s3s end-to-end test\n")
	if err := client.Upload(ctx, key, bytes.NewReader(payload), int64(len(payload)), "text/plain"); err != nil {
		t.Fatalf("Upload: %v", err)
	}

	exists, err := client.Exists(ctx, key)
	if err != nil || !exists {
		t.Fatalf("Exists after upload = %v, %v", exists, err)
	}
	objects, err := client.List(ctx, prefix)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(objects) != 1 || objects[0].Key != key || objects[0].Size != int64(len(payload)) {
		t.Fatalf("List returned unexpected objects: %#v", objects)
	}
	if _, err := config.PublicURL(cfg, key); err != nil {
		t.Fatalf("PublicURL: %v", err)
	}

	if err := client.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	exists, err = client.Exists(ctx, key)
	if err != nil {
		t.Fatalf("Exists after delete: %v", err)
	}
	if exists {
		t.Fatal("object still exists after Delete")
	}
}
