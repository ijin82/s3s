// Package s3 wraps the AWS SDK for Go v2 S3 client used by s3s.
package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"s3s/internal/config"
)

// Object describes one file in the shared folder.
type Object struct {
	Key          string
	Size         int64
	LastModified time.Time
}

// Storage is the file-storage contract used by the application layer.
type Storage interface {
	EnsureFolder(ctx context.Context, folder string) error
	Upload(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	List(ctx context.Context, folder string) ([]Object, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

const defaultRequestTimeout = 30 * time.Minute

// Client implements Storage with an S3-compatible endpoint.
type Client struct {
	bucket   string
	api      *awss3.Client
	uploader *manager.Uploader
}

// New creates a path-style S3 client from validated configuration.
func New(cfg config.Config) (*Client, error) {
	normalized, err := cfg.Normalize()
	if err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	awsCfg := aws.Config{
		Region:     normalized.Region,
		HTTPClient: &http.Client{Timeout: defaultRequestTimeout},
		Credentials: credentials.NewStaticCredentialsProvider(
			normalized.AccessKey,
			normalized.SecretAccessKey,
			"",
		),
		// Many S3-compatible providers do not implement the newer default
		// checksum headers, so only send them when explicitly requested.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	client := awss3.NewFromConfig(awsCfg, func(o *awss3.Options) {
		o.BaseEndpoint = aws.String(normalized.Endpoint)
		o.UsePathStyle = true
	})

	return &Client{
		bucket:   normalized.Bucket,
		api:      client,
		uploader: manager.NewUploader(client),
	}, nil
}

// EnsureFolder creates the zero-byte folder marker when the prefix is empty.
func (c *Client) EnsureFolder(ctx context.Context, folder string) error {
	folder, err := config.NormalizeFolder(folder)
	if err != nil {
		return err
	}
	prefix := folder + "/"

	out, err := c.api.ListObjectsV2(ctx, &awss3.ListObjectsV2Input{
		Bucket:  aws.String(c.bucket),
		Prefix:  aws.String(prefix),
		MaxKeys: aws.Int32(1),
	})
	if err != nil {
		return fmt.Errorf("check folder %q: %w", folder, err)
	}
	if len(out.Contents) > 0 {
		return nil
	}

	if _, err := c.api.PutObject(ctx, &awss3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(prefix),
		Body:          bytes.NewReader(nil),
		ContentLength: aws.Int64(0),
	}); err != nil {
		return fmt.Errorf("create folder %q: %w", folder, err)
	}
	return nil
}

// Upload sends one object using the multipart-capable uploader.
func (c *Client) Upload(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	if r == nil {
		return errors.New("upload body is required")
	}
	input := &awss3.PutObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
		Body:   r,
	}
	if size >= 0 {
		input.ContentLength = aws.Int64(size)
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	if _, err := c.uploader.Upload(ctx, input); err != nil {
		return fmt.Errorf("upload %q: %w", key, err)
	}
	return nil
}

// List returns every object under folder, excluding directory markers.
func (c *Client) List(ctx context.Context, folder string) ([]Object, error) {
	folder, err := config.NormalizeFolder(folder)
	if err != nil {
		return nil, err
	}
	prefix := folder + "/"

	var objects []Object
	paginator := awss3.NewListObjectsV2Paginator(c.api, &awss3.ListObjectsV2Input{
		Bucket: aws.String(c.bucket),
		Prefix: aws.String(prefix),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list folder %q: %w", folder, err)
		}
		for _, item := range page.Contents {
			key := aws.ToString(item.Key)
			if key == prefix || strings.HasSuffix(key, "/") {
				continue
			}
			objects = append(objects, Object{
				Key:          key,
				Size:         aws.ToInt64(item.Size),
				LastModified: aws.ToTime(item.LastModified),
			})
		}
	}

	sort.Slice(objects, func(i, j int) bool { return objects[i].Key < objects[j].Key })
	return objects, nil
}

// Delete removes one object by exact key.
func (c *Client) Delete(ctx context.Context, key string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	if _, err := c.api.DeleteObject(ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}); err != nil {
		return fmt.Errorf("delete %q: %w", key, err)
	}
	return nil
}

// Exists reports whether the object exists.
func (c *Client) Exists(ctx context.Context, key string) (bool, error) {
	if err := validateKey(key); err != nil {
		return false, err
	}
	_, err := c.api.HeadObject(ctx, &awss3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err == nil {
		return true, nil
	}

	var notFound *types.NotFound
	if errors.As(err, &notFound) {
		return false, nil
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NotFound", "NoSuchKey", "404":
			return false, nil
		}
	}
	return false, fmt.Errorf("check object %q: %w", key, err)
}

func validateKey(key string) error {
	if key == "" {
		return errors.New("object key must not be empty")
	}
	if strings.HasPrefix(key, "/") {
		return errors.New("object key must not be absolute")
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("object key contains an unsafe path segment")
		}
	}
	return nil
}
