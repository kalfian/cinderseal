package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"slices"
	"sync"

	"github.com/kalfian/cinderseal/internal/store"
)

// Download is a blob on its way to a visitor. The file stays readable after
// its deletion, so burning a seal has to stop its downloads as well.
type Download struct {
	*os.File
	Cut context.Context // done when the rest must not be sent any more

	stop func() // for Cut
	from *downloads
	id   string
}

// Close can be called on a download without a file.
func (d *Download) Close() error {
	d.from.mu.Lock()
	delete(d.from.open[d.id], d)
	if len(d.from.open[d.id]) == 0 {
		delete(d.from.open, d.id)
	}
	d.from.mu.Unlock()
	d.stop()
	if d.File == nil {
		return nil
	}
	return d.File.Close()
}

// downloads knows the running downloads of each seal.
type downloads struct {
	mu   sync.Mutex
	open map[string]map[*Download]bool // by seal ID
}

func (l *downloads) start(id string) *Download {
	d := &Download{from: l, id: id}
	d.Cut, d.stop = context.WithCancel(context.Background())
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open == nil {
		l.open = map[string]map[*Download]bool{}
	}
	if l.open[id] == nil {
		l.open[id] = map[*Download]bool{}
	}
	l.open[id][d] = true
	return d
}

func (l *downloads) cut(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for d := range l.open[id] {
		d.stop()
	}
}

func (l *downloads) ids() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Collect(maps.Keys(l.open))
}

// cutEndedDownloads stops the downloads of seals that are expired, deleted,
// burned by someone or owned by a disabled user. When only the views ran out, those who opened the seal may
// finish.
func (a *App) cutEndedDownloads(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx) // finish even if the client leaves
	var errs []error
	for _, id := range a.downloads.ids() {
		s, err := a.store.SealByID(ctx, id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			errs = append(errs, err)
			continue
		}
		if err != nil || expired(s, a.now()) || s.OwnerDisabled || s.BurnReason != nil && *s.BurnReason != store.BurnViews {
			a.downloads.cut(id)
		}
	}
	return errors.Join(errs...)
}
