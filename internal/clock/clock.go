// Package clock abstracts the time source so that domain code can run on a
// fake clock in tests.
package clock

import "time"

// Clock is the source of the current time, tickers and timers.
type Clock interface {
	// Now returns the current time.
	Now() time.Time
	// NewTicker returns a ticker that fires every d.
	NewTicker(d time.Duration) *time.Ticker
	// NewTimer returns a timer that fires once after d.
	NewTimer(d time.Duration) *time.Timer
}

// System is the Clock backed by package time. Inside a testing/synctest
// bubble it runs on the bubble's fake clock.
type System struct{}

// Now returns time.Now().
func (System) Now() time.Time { return time.Now() }

// NewTicker returns time.NewTicker(d).
func (System) NewTicker(d time.Duration) *time.Ticker { return time.NewTicker(d) }

// NewTimer returns time.NewTimer(d).
func (System) NewTimer(d time.Duration) *time.Timer { return time.NewTimer(d) }
