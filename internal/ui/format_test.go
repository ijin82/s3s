package ui

import (
	"bytes"
	"testing"
)

func TestHumanBytes(t *testing.T) {
	tests := map[int64]string{
		-1:          "0 B",
		0:           "0 B",
		1023:        "1023 B",
		1024:        "1.0 KiB",
		1536:        "1.5 KiB",
		1024 * 1024: "1.0 MiB",
		5 << 30:     "5.0 GiB",
	}
	for input, want := range tests {
		if got := HumanBytes(input); got != want {
			t.Errorf("HumanBytes(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestIsTerminalOnBuffer(t *testing.T) {
	if IsTerminal(&bytes.Buffer{}) {
		t.Fatal("bytes.Buffer must not be a terminal")
	}
}
