// Package clock is the one place Dandori reads the time (ADR-0014): every other package
// is given a Clock, so tests can set the time and step it.
package clock

import (
	"context"
	"sync"
	"time"
	_ "time/tzdata" // DefaultZone loads without a zone database, as on distroless
)

// DefaultZone is the zone a day starts and ends in unless DANDORI_TIMEZONE names another.
const DefaultZone = "Europe/Rome"

type Clock interface {
	Now() time.Time
	// Every returns at once. It beats at each multiple of `interval` the clock passes
	// (14:00, 14:05 for five minutes), until `ctx` ends; a clock passing several at once,
	// as a machine waking up does, beats once, with the latest.
	Every(ctx context.Context, interval time.Duration, beat func(at time.Time))
}

func Real(loc *time.Location) Clock { return real{loc} }

type real struct{ loc *time.Location }

func (r real) Now() time.Time { return time.Now().In(r.loc) }

func (r real) Every(ctx context.Context, interval time.Duration, beat func(at time.Time)) {
	go func() {
		for {
			timer := time.NewTimer(time.Until(r.Now().Truncate(interval).Add(interval)))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				beat(r.Now().Truncate(interval))
			}
		}
	}()
}

// Setting Manual past a multiple of a beat's interval beats before Set returns, so a test
// that sets it never waits for the beat.
type Manual struct {
	mu    sync.Mutex
	now   time.Time
	beats []manualBeat
}

type manualBeat struct {
	ctx      context.Context
	interval time.Duration
	beat     func(at time.Time)
}

func NewManual(now time.Time) *Manual { return &Manual{now: now} }

func (m *Manual) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.now
}

// Set beats each beat whose interval has a multiple since the time it stood at, up to
// `now`, with the latest.
func (m *Manual) Set(now time.Time) {
	m.mu.Lock()
	was := m.now
	m.now = now
	var due []func()
	for _, b := range m.beats {
		if at := now.Truncate(b.interval); b.ctx.Err() == nil && at.After(was) {
			due = append(due, func() { b.beat(at) })
		}
	}
	m.mu.Unlock()
	for _, beat := range due {
		beat()
	}
}

// SkipTo skips the multiples it passes.
func (m *Manual) SkipTo(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = now
}

func (m *Manual) Every(ctx context.Context, interval time.Duration, beat func(at time.Time)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.beats = append(m.beats, manualBeat{ctx, interval, beat})
}
