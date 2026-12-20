// Package freshness keeps a Widget's last good information from its Source in
// memory and decides when to ask the Source again. Any Widget can use it.
package freshness

import (
	"context"
	"sync"
	"time"
)

// Interval is how long an attempt, successful or not, is served from memory
// before the Source is asked again. It also throttles a failing Source.
const Interval = 60 * time.Second

// Freshness holds one Widget's information from its Source.
type Freshness[T any] struct {
	fetch func(context.Context) (T, error)
	now   func() time.Time

	mu          sync.Mutex
	attempted   bool
	lastAttempt time.Time
	lastErr     error
	hasGood     bool
	good        T
	goodAt      time.Time
}

// New returns a Freshness that gets information with fetch and tells the time
// with now.
func New[T any](fetch func(context.Context) (T, error), now func() time.Time) *Freshness[T] {
	return &Freshness[T]{fetch: fetch, now: now}
}

// Result is what a Widget has to show.
type Result[T any] struct {
	// Value is the last good information, fetched at FetchedAt.
	Value     T
	FetchedAt time.Time
	// HasValue is false until the Source has answered once since startup.
	HasValue bool
	// Err is the last attempt's error, or nil when it succeeded.
	Err error
	// NextRetryAt is when the Source will be asked again after a failure.
	NextRetryAt time.Time
}

// Get returns the Widget's information, asking the Source only when the last
// attempt is at least Interval old.
func (f *Freshness[T]) Get(ctx context.Context) Result[T] {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	if !f.attempted || now.Sub(f.lastAttempt) >= Interval {
		f.attempted, f.lastAttempt = true, now
		v, err := f.fetch(ctx)
		f.lastErr = err
		if err == nil {
			f.good, f.goodAt, f.hasGood = v, now, true
		}
	}
	res := Result[T]{Value: f.good, FetchedAt: f.goodAt, HasValue: f.hasGood, Err: f.lastErr}
	if f.lastErr != nil {
		res.NextRetryAt = f.lastAttempt.Add(Interval)
	}
	return res
}
