package httpapi

import (
	"sync"
	"time"

	"github.com/kalfian/cinderseal/internal/app"
)

const maxLimiterKeys = 20_000

// limiter allows max attempts per key in a fixed window. Take counts an
// attempt before its outcome is known, so parallel requests cannot slip past;
// give the attempt back with Refund when it should not count.
type limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu        sync.Mutex
	keys      map[string]*bucket
	nextSweep time.Time
}

type bucket struct {
	count int
	reset time.Time
}

func newLimiter(max int, window time.Duration, now func() time.Time) *limiter {
	return &limiter{max: max, window: window, now: now, keys: map[string]*bucket{}}
}

// Take counts an attempt, or returns a rate_limited error.
func (l *limiter) Take(key string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.keys[key]
	if b == nil || !now.Before(b.reset) {
		if b == nil {
			l.makeRoom(now)
		}
		b = &bucket{reset: now.Add(l.window)}
		l.keys[key] = b
	}
	if b.count >= l.max {
		return app.RateLimited(b.reset.Sub(now))
	}
	b.count++
	return nil
}

func (l *limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b := l.keys[key]; b != nil && b.count > 0 {
		b.count--
	}
}

func (l *limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.keys, key)
}

// attempt is one key in one limiter.
type attempt struct {
	l   *limiter
	key string
}

// takeAll counts all of the attempts or, when one is refused, none.
func takeAll(list []attempt) error {
	for i, a := range list {
		if err := a.l.Take(a.key); err != nil {
			refundAll(list[:i])
			return err
		}
	}
	return nil
}

func refundAll(list []attempt) {
	for _, a := range list {
		a.l.Refund(a.key)
	}
}

// makeRoom keeps the map bounded. It drops expired keys at most once a minute,
// and otherwise a random one: refusing new keys instead would let an attacker
// with many addresses lock everyone out.
func (l *limiter) makeRoom(now time.Time) {
	if len(l.keys) < maxLimiterKeys {
		return
	}
	if !now.Before(l.nextSweep) {
		l.nextSweep = now.Add(time.Minute)
		for k, b := range l.keys {
			if !now.Before(b.reset) {
				delete(l.keys, k)
			}
		}
	}
	for k := range l.keys {
		if len(l.keys) < maxLimiterKeys {
			return
		}
		delete(l.keys, k)
	}
}
