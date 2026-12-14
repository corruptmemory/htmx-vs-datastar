// Package sales holds the lab's made-up sales figures: daily units and
// dollars for four channels, generated from a seed.
package sales

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// Channels are the sales channels, in the order a [Series] lists them.
var Channels = []string{"Web", "Store", "Phone", "Partner"}

const (
	// Days is the number of days of figures, ending on the day the book is made.
	Days = 180
	// DefaultSpan is the number of days a range covers at first.
	DefaultSpan = 60

	dateLayout = "2006-01-02"
)

// Series is the figures of a range of days.
type Series struct {
	Days     []string        `json:"days"` // "2006-01-02"
	Channels []ChannelSeries `json:"channels"`
}

// ChannelSeries is one channel's figures, one entry per day of its [Series].
type ChannelSeries struct {
	Name    string `json:"name"`
	Units   []int  `json:"units"`
	Dollars []int  `json:"dollars"`
}

// RangeError reports a range of days the user must change. Its Message is
// fit to show to the user.
type RangeError struct{ Message string }

// Error returns the message.
func (e *RangeError) Error() string { return e.Message }

// channelModel is how a channel's units and prices are made.
type channelModel struct {
	base     float64 // units on an ordinary day
	weekend  float64 // factor on Saturdays and Sundays
	trend    float64 // change in the base over the whole book, as a fraction
	price    int     // average dollars per unit
	wobbling int     // price wobble, in percent either way
}

var models = [...]channelModel{
	{base: 120, weekend: 1.3, trend: 0.25, price: 42, wobbling: 5},
	{base: 90, weekend: 0.6, trend: 0.05, price: 55, wobbling: 4},
	{base: 40, weekend: 0.8, trend: -0.2, price: 38, wobbling: 6},
	{base: 65, weekend: 0.9, trend: 0.15, price: 47, wobbling: 5},
}

// Book holds the figures. It never changes once made, so it needs no actor.
// Book implements lab.Observable; its state never changes, so its Watch
// never fires.
type Book struct {
	first    time.Time
	units    [][]int // by channel, then day
	dollars  [][]int
	closed   chan struct{}
	closeOne sync.Once
}

// NewBook makes the figures of [Days] days ending on the UTC date of clk.Now.
// The same seed and date give the same figures.
func NewBook(clk clock.Clock, seed uint64) *Book {
	y, m, d := clk.Now().UTC().Date()
	last := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	b := &Book{first: last.AddDate(0, 0, -(Days - 1)), closed: make(chan struct{})}
	for c, model := range models {
		rng := rand.New(rand.NewPCG(seed, uint64(c)+0x73616c65))
		units := make([]int, Days)
		dollars := make([]int, Days)
		for i := range units {
			day := b.first.AddDate(0, 0, i)
			f := 1 + model.trend*float64(i)/Days
			if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
				f *= model.weekend
			}
			f *= 0.9 + 0.2*rng.Float64()
			units[i] = max(0, int(model.base*f))
			wobble := rng.IntN(2*model.wobbling+1) - model.wobbling
			dollars[i] = units[i] * model.price * (100 + wobble) / 100
		}
		b.units = append(b.units, units)
		b.dollars = append(b.dollars, dollars)
	}
	return b
}

// First returns the first day of the book, at midnight UTC.
func (b *Book) First() time.Time { return b.first }

// Last returns the last day of the book, at midnight UTC.
func (b *Book) Last() time.Time { return b.first.AddDate(0, 0, Days-1) }

// DefaultRange returns the last [DefaultSpan] days of the book.
func (b *Book) DefaultRange() (from, to time.Time) {
	return b.Last().AddDate(0, 0, -(DefaultSpan - 1)), b.Last()
}

// ParseRange reads from and to as YYYY-MM-DD dates and checks that they are in
// order and inside the book. Its error is a [*RangeError].
func (b *Book) ParseRange(from, to string) (time.Time, time.Time, error) {
	f, err1 := time.Parse(dateLayout, from)
	t, err2 := time.Parse(dateLayout, to)
	if err1 != nil || err2 != nil {
		return time.Time{}, time.Time{}, &RangeError{"Enter dates as YYYY-MM-DD."}
	}
	if f.After(t) {
		return time.Time{}, time.Time{}, &RangeError{"The start date is after the end date."}
	}
	if f.Before(b.first) || t.After(b.Last()) {
		return time.Time{}, time.Time{}, &RangeError{fmt.Sprintf("Choose dates from %s to %s.",
			b.first.Format(dateLayout), b.Last().Format(dateLayout))}
	}
	return f, t, nil
}

// Range returns the figures of the days from through to, both included. It
// fails with a [*RangeError] when they are out of order or outside the book.
func (b *Book) Range(from, to time.Time) (Series, error) {
	// Truncate counts from the zero time, which is midnight UTC, so on a UTC
	// time it gives midnight UTC of the same date.
	from, to = from.UTC().Truncate(24*time.Hour), to.UTC().Truncate(24*time.Hour)
	f, t, err := b.ParseRange(from.Format(dateLayout), to.Format(dateLayout))
	if err != nil {
		return Series{}, err
	}
	lo := int(f.Sub(b.first) / (24 * time.Hour))
	hi := int(t.Sub(b.first)/(24*time.Hour)) + 1
	s := Series{Days: make([]string, 0, hi-lo)}
	for i := lo; i < hi; i++ {
		s.Days = append(s.Days, b.first.AddDate(0, 0, i).Format(dateLayout))
	}
	for c, name := range Channels {
		s.Channels = append(s.Channels, ChannelSeries{
			Name:    name,
			Units:   append([]int(nil), b.units[c][lo:hi]...),
			Dollars: append([]int(nil), b.dollars[c][lo:hi]...),
		})
	}
	return s, nil
}

// Snapshot returns the book's size and totals, the same for every session.
func (b *Book) Snapshot(sess session.ID) any {
	var units, dollars int
	for c := range Channels {
		for i := range b.units[c] {
			units += b.units[c][i]
			dollars += b.dollars[c][i]
		}
	}
	return map[string]any{
		"days":     Days,
		"first":    b.first.Format(dateLayout),
		"last":     b.Last().Format(dateLayout),
		"channels": slices.Clone(Channels),
		"units":    units,
		"dollars":  dollars,
	}
}

// Watch returns a channel that never receives a value, because the book never
// changes; Close closes it. The stop function does nothing.
func (b *Book) Watch(sess session.ID) (<-chan struct{}, func()) {
	return b.closed, func() {}
}

// Reset does nothing: there is nothing to reset.
func (b *Book) Reset(sess session.ID) {}

// Close closes the channels Watch returned. It is safe to call twice.
func (b *Book) Close() { b.closeOne.Do(func() { close(b.closed) }) }
