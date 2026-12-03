package progress

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

func TestTrackerNonTTY(t *testing.T) {
	var out bytes.Buffer
	tr := New(&out, 10, false)
	data, err := io.ReadAll(tr.Reader(strings.NewReader("0123456789")))
	if err != nil || string(data) != "0123456789" {
		t.Fatalf("read = %q, %v", data, err)
	}
	tr.Finish()
	text := out.String()
	if !strings.Contains(text, "100%") || !strings.Contains(text, "10 B") {
		t.Fatalf("output = %q", text)
	}
	if !strings.HasSuffix(text, "\n") {
		t.Fatalf("output does not end with newline: %q", text)
	}
}

func TestTrackerTTY(t *testing.T) {
	var out bytes.Buffer
	tr := New(&out, 4, true)
	tr.now = func() time.Time { return time.Unix(0, 0) }
	if _, err := io.Copy(io.Discard, tr.Reader(strings.NewReader("abcd"))); err != nil {
		t.Fatal(err)
	}
	tr.Finish()
	text := out.String()
	if !strings.HasPrefix(text, "\r") || !strings.Contains(text, "100%") {
		t.Fatalf("output = %q", text)
	}
	if !strings.HasSuffix(text, "\n") {
		t.Fatalf("output does not end with newline: %q", text)
	}
	tr.Abort() // no panic after completion
}

func TestTrackerAbort(t *testing.T) {
	var out bytes.Buffer
	tr := New(&out, 100, true)
	tr.Add(10)
	tr.Abort()
	if !strings.HasSuffix(out.String(), "\n") {
		t.Fatalf("output = %q, want newline", out.String())
	}
}

func TestTrackerUnknownTotal(t *testing.T) {
	var out bytes.Buffer
	tr := New(&out, 0, false)
	tr.Add(5)
	tr.Finish()
	if !strings.Contains(out.String(), "5 B") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestTrackerThrottle(t *testing.T) {
	var out bytes.Buffer
	now := time.Unix(0, 0)
	tr := New(&out, 100, true)
	tr.now = func() time.Time { return now }
	tr.Add(1)
	tr.Add(2)
	if strings.Count(out.String(), "\r") != 1 {
		t.Fatalf("expected one render, got %q", out.String())
	}
	now = now.Add(time.Second)
	tr.Add(3)
	if strings.Count(out.String(), "\r") != 2 {
		t.Fatalf("expected second render, got %q", out.String())
	}
}

func TestTrackerFinishDoesNotDuplicateFinalLine(t *testing.T) {
	var out bytes.Buffer
	tr := New(&out, 10, false)
	tr.Add(10)
	tr.Finish()
	if got := strings.Count(out.String(), "100%"); got != 1 {
		t.Fatalf("100%% rendered %d times: %q", got, out.String())
	}
}
