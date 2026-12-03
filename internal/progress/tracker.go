// Package progress renders upload progress on a writer, normally stderr.
package progress

import (
	"fmt"
	"io"
	"sync"
	"time"

	"s3s/internal/ui"
)

const renderInterval = 100 * time.Millisecond

// Tracker counts bytes read from an upload reader and renders progress.
type Tracker struct {
	out io.Writer
	tty bool

	mu       sync.Mutex
	total    int64
	read     int64
	last     time.Time
	lastPct  int
	rendered bool
	now      func() time.Time
}

// New returns a tracker for an upload of total bytes.
func New(out io.Writer, total int64, tty bool) *Tracker {
	if total < 0 {
		total = 0
	}
	return &Tracker{out: out, total: total, tty: tty, now: time.Now}
}

// Reader wraps r and reports bytes as they are read.
func (t *Tracker) Reader(r io.Reader) io.Reader {
	return &trackedReader{tracker: t, reader: r}
}

// Add records n bytes and may render an update.
func (t *Tracker) Add(n int64) {
	if n <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.read += n
	t.renderLocked(false)
}

// Finish renders the final 100 percent line.
func (t *Tracker) Finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.total > 0 {
		t.read = t.total
	}
	if !t.tty && t.total > 0 && t.lastPct == 100 {
		return
	}
	t.renderLocked(true)
}

// Abort terminates a partially rendered line without claiming success.
func (t *Tracker) Abort() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tty && t.rendered {
		fmt.Fprintln(t.out)
		t.rendered = false
	}
}

func (t *Tracker) renderLocked(force bool) {
	if t.tty && t.rendered && !force && t.now().Sub(t.last) < renderInterval {
		return
	}

	pct := 0
	if t.total > 0 {
		pct = int(float64(t.read) / float64(t.total) * 100)
		if pct > 100 {
			pct = 100
		}
	}
	if !force && pct == t.lastPct {
		return
	}

	line := fmt.Sprintf("Uploading %3d%%  %s / %s", pct, ui.HumanBytes(t.read), ui.HumanBytes(t.total))
	if t.tty {
		fmt.Fprintf(t.out, "\r%s", line)
		if force {
			fmt.Fprintln(t.out)
		}
		t.rendered = true
	} else {
		fmt.Fprintln(t.out, line)
	}
	t.last = t.now()
	t.lastPct = pct
}

type trackedReader struct {
	tracker *Tracker
	reader  io.Reader
}

func (r *trackedReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.tracker.Add(int64(n))
	}
	return n, err
}
