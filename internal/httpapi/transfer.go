package httpapi

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

const (
	// A transfer without any progress for this long is cut.
	stallTimeout = 30 * time.Second
	// Uploads hold one of few slots, so apart from stallTimeout they must be at
	// least this fast on average. About 0.25 Mbit/s.
	minUploadRate = 32 << 10 // bytes per second
	// maxTransfer lets 100 MiB through at about 0.5 Mbit/s.
	maxTransfer = 30 * time.Minute

	maxUploadsPerClient   = 4
	maxDownloadsPerClient = 32 // an office may share one address
)

// transfer replaces the deadlines for small requests with ones that move with
// the progress. Start it only after authorization, so strangers cannot hold
// connections open.
type transfer struct {
	c     *http.ResponseController
	stall time.Duration
	start time.Time
	end   time.Time
}

func (s *Server) startTransfer(w http.ResponseWriter) *transfer {
	now := time.Now()
	return &transfer{http.NewResponseController(w), s.stall, now, now.Add(maxTransfer)}
}

func (t *transfer) deadline() time.Time {
	if d := time.Now().Add(t.stall); d.Before(t.end) {
		return d
	}
	return t.end
}

// uploadBody is a request body. Once t is set, reads must make progress.
type uploadBody struct {
	io.ReadCloser
	t    *transfer
	read int64
	// blob is set once the blob begins. All before it is kept in memory, and
	// the multipart package alone would accept 10 MiB of headers.
	blob bool
}

const maxBeforeBlob = multipartOverhead + 4<<10 // the reader looks ahead by 4 KiB

func (b *uploadBody) start(t *transfer) error {
	b.t = t
	return t.c.SetWriteDeadline(t.end.Add(time.Minute)) // for the response
}

func (b *uploadBody) Read(p []byte) (int, error) {
	if !b.blob && b.read > maxBeforeBlob {
		return 0, app.ErrTooLarge
	}
	if b.t == nil {
		n, err := b.ReadCloser.Read(p)
		b.read += int64(n)
		return n, err
	}
	// What has arrived pays for the time until the next byte must.
	paid := b.t.start.Add(b.t.stall + time.Duration(b.read)*time.Second/minUploadRate)
	if d := b.t.deadline(); d.Before(paid) {
		paid = d
	}
	if err := b.t.c.SetReadDeadline(paid); err != nil {
		return 0, err
	}
	n, err := b.ReadCloser.Read(p)
	b.read += int64(n)
	if err == io.EOF {
		// The server goes on reading to notice a lost client. Running into the
		// deadline there would cancel the request while the seal is stored.
		b.t.c.SetReadDeadline(b.t.end)
	}
	return n, err
}

// send copies a blob to the client until cut is done.
func (t *transfer) send(w io.Writer, blob io.Reader, cut context.Context) error {
	if err := t.c.SetReadDeadline(t.end); err != nil { // see uploadBody.Read
		return err
	}
	// Fails a write that is waiting for the client.
	done := make(chan struct{})
	stop := context.AfterFunc(cut, func() { defer close(done); t.c.SetWriteDeadline(time.Unix(1, 0)) })
	defer func() {
		if !stop() {
			<-done // the connection must not be touched after the request
		}
	}()
	_, err := io.Copy(downloadWriter{w, t, cut}, blob)
	return err
}

type downloadWriter struct {
	w   io.Writer
	t   *transfer
	cut context.Context
}

func (d downloadWriter) Write(p []byte) (int, error) {
	if err := d.t.c.SetWriteDeadline(d.t.deadline()); err != nil {
		return 0, err
	}
	// After setting the deadline, which could have replaced that of send.
	if err := d.cut.Err(); err != nil {
		return 0, err
	}
	return d.w.Write(p)
}

// gate bounds how many transfers of each client run at once.
type gate struct {
	max int

	mu      sync.Mutex
	running map[string]int
}

func newGate(max int) *gate { return &gate{max: max, running: map[string]int{}} }

// enter returns a rate_limited error when the client has too many. Otherwise
// call leave when done.
func (g *gate) enter(key string) (leave func(), err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running[key] >= g.max {
		return nil, app.RateLimited(10 * time.Second)
	}
	g.running[key]++
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.running[key]--; g.running[key] == 0 {
			delete(g.running, key)
		}
	}, nil
}
