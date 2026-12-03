package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"s3s/internal/config"
)

type capturedRequest struct {
	method      string
	path        string
	query       string
	body        []byte
	contentType string
	auth        string
}

type requestLog struct {
	mu   sync.Mutex
	reqs []capturedRequest
}

func (l *requestLog) add(r *http.Request) capturedRequest {
	body, _ := io.ReadAll(r.Body)
	req := capturedRequest{
		method:      r.Method,
		path:        r.URL.Path,
		query:       r.URL.RawQuery,
		body:        body,
		contentType: r.Header.Get("Content-Type"),
		auth:        r.Header.Get("Authorization"),
	}
	l.mu.Lock()
	l.reqs = append(l.reqs, req)
	l.mu.Unlock()
	return req
}

func (l *requestLog) all() []capturedRequest {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]capturedRequest(nil), l.reqs...)
}

func testConfig(endpoint string) config.Config {
	return config.Config{
		Endpoint:        endpoint,
		Bucket:          "bucket",
		AccessKey:       "ACCESS",
		SecretAccessKey: "SECRET",
		Region:          "ru-1",
		ShareFolder:     "s3s-share",
	}
}

func newTestClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client, err := New(testConfig(srv.URL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return client
}

func writeList(w http.ResponseWriter, prefix string, objects []testObject, truncated bool, next string) {
	w.Header().Set("Content-Type", "application/xml")
	fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprint(w, `<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">`)
	fmt.Fprintf(w, `<Name>bucket</Name><Prefix>%s</Prefix><KeyCount>%d</KeyCount><MaxKeys>1000</MaxKeys>`, prefix, len(objects))
	fmt.Fprintf(w, `<IsTruncated>%t</IsTruncated>`, truncated)
	if next != "" {
		fmt.Fprintf(w, `<NextContinuationToken>%s</NextContinuationToken>`, next)
	}
	for _, obj := range objects {
		fmt.Fprintf(w, `<Contents><Key>%s</Key><LastModified>%s</LastModified><ETag>&quot;etag&quot;</ETag><Size>%d</Size><StorageClass>STANDARD</StorageClass></Contents>`,
			obj.key, obj.modified.Format(time.RFC3339), obj.size)
	}
	fmt.Fprint(w, `</ListBucketResult>`)
}

type testObject struct {
	key      string
	size     int64
	modified time.Time
}

func TestEnsureFolderCreatesMarker(t *testing.T) {
	log := &requestLog{}
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := log.add(r)
		switch {
		case r.Method == http.MethodGet:
			writeList(w, "s3s-share/", nil, false, "")
		case r.Method == http.MethodPut:
			if req.path != "/bucket/s3s-share/" {
				t.Errorf("PUT path = %q", req.path)
			}
			if len(req.body) != 0 {
				t.Errorf("marker body = %q, want empty", req.body)
			}
			w.Header().Set("ETag", `"marker"`)
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected method %s", r.Method)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))

	if err := client.EnsureFolder(context.Background(), "s3s-share"); err != nil {
		t.Fatalf("EnsureFolder: %v", err)
	}
	reqs := log.all()
	if len(reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(reqs))
	}
	if reqs[0].method != http.MethodGet || !strings.Contains(reqs[0].query, "list-type=2") {
		t.Fatalf("first request = %#v", reqs[0])
	}
	if !strings.Contains(reqs[0].query, "prefix=s3s-share%2F") {
		t.Fatalf("list query = %q", reqs[0].query)
	}
	if reqs[1].method != http.MethodPut {
		t.Fatalf("second request = %#v", reqs[1])
	}
	if !strings.HasPrefix(reqs[1].auth, "AWS4-HMAC-SHA256") {
		t.Fatalf("missing SigV4 authorization: %q", reqs[1].auth)
	}
}

func TestEnsureFolderSkipsWhenNonEmpty(t *testing.T) {
	log := &requestLog{}
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		writeList(w, "s3s-share/", []testObject{{key: "s3s-share/existing.txt", size: 1, modified: time.Now()}}, false, "")
	}))
	if err := client.EnsureFolder(context.Background(), "s3s-share"); err != nil {
		t.Fatalf("EnsureFolder: %v", err)
	}
	for _, req := range log.all() {
		if req.method == http.MethodPut {
			t.Fatal("unexpected marker PUT")
		}
	}
}

func TestUpload(t *testing.T) {
	log := &requestLog{}
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		w.Header().Set("ETag", `"etag"`)
		w.WriteHeader(http.StatusOK)
	}))

	body := []byte("hello")
	if err := client.Upload(context.Background(), "s3s-share/a.txt", bytes.NewReader(body), int64(len(body)), "text/plain"); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	reqs := log.all()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.path != "/bucket/s3s-share/a.txt" {
		t.Fatalf("path = %q", req.path)
	}
	if !bytes.Equal(req.body, body) {
		t.Fatalf("body = %q, want %q", req.body, body)
	}
	if req.contentType != "text/plain" {
		t.Fatalf("content type = %q", req.contentType)
	}
	if !strings.HasPrefix(req.auth, "AWS4-HMAC-SHA256") {
		t.Fatalf("missing auth header")
	}
}

func TestUploadRejectsUnsafeKey(t *testing.T) {
	client := newTestClient(t, http.NotFoundHandler())
	for _, key := range []string{"", "/absolute", "a//b", "a/../b", "a/./b"} {
		if err := client.Upload(context.Background(), key, strings.NewReader("x"), 1, ""); err == nil {
			t.Errorf("Upload(%q) expected error", key)
		}
	}
}

func TestListFollowsPaginationAndSorts(t *testing.T) {
	log := &requestLog{}
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		if r.URL.Query().Get("continuation-token") == "next" {
			writeList(w, "s3s-share/", []testObject{
				{key: "s3s-share/a.txt", size: 2, modified: time.Unix(1700000000, 0).UTC()},
			}, false, "")
			return
		}
		writeList(w, "s3s-share/", []testObject{
			{key: "s3s-share/", size: 0, modified: time.Unix(1700000000, 0).UTC()},
			{key: "s3s-share/b.txt", size: 3, modified: time.Unix(1700000100, 0).UTC()},
		}, true, "next")
	}))

	objects, err := client.List(context.Background(), "s3s-share")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(objects) != 2 {
		t.Fatalf("objects = %#v, want 2", objects)
	}
	if objects[0].Key != "s3s-share/a.txt" || objects[1].Key != "s3s-share/b.txt" {
		t.Fatalf("objects not sorted or marker leaked: %#v", objects)
	}
	if objects[1].Size != 3 {
		t.Fatalf("size = %d", objects[1].Size)
	}
	if len(log.all()) != 2 {
		t.Fatalf("requests = %d, want 2 pages", len(log.all()))
	}
}

func TestDelete(t *testing.T) {
	log := &requestLog{}
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	if err := client.Delete(context.Background(), "s3s-share/a.txt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	reqs := log.all()
	if len(reqs) != 1 || reqs[0].path != "/bucket/s3s-share/a.txt" {
		t.Fatalf("requests = %#v", reqs)
	}
}

func TestExists(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/missing.txt") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", "5")
		w.Header().Set("Last-Modified", time.Unix(1700000000, 0).UTC().Format(http.TimeFormat))
		w.WriteHeader(http.StatusOK)
	}))

	ok, err := client.Exists(context.Background(), "s3s-share/present.txt")
	if err != nil || !ok {
		t.Fatalf("Exists present = %v, %v", ok, err)
	}
	ok, err = client.Exists(context.Background(), "s3s-share/missing.txt")
	if err != nil || ok {
		t.Fatalf("Exists missing = %v, %v", ok, err)
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	if _, err := New(config.Config{}); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestContextCancellation(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("request should not be sent")
	}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.List(ctx, "s3s-share"); !errors.Is(err, context.Canceled) {
		t.Fatalf("List error = %v, want context.Canceled", err)
	}
}
