// Package metrics is the synthetic data source of the live dashboard: a feed
// of metric cards, each updated at its own rate from a seeded random walk.
package metrics

import "time"

// historyLen is the most points a sparkline card keeps.
const historyLen = 30

// CardID names a card.
type CardID string

// Card is the latest reading of one metric.
type Card struct {
	// ID names the card.
	ID CardID `json:"id"`
	// Title is the card's heading.
	Title string `json:"title"`
	// Unit is the unit of Value, possibly empty.
	Unit string `json:"unit"`
	// Value is the latest reading, rounded to one decimal.
	Value float64 `json:"value"`
	// History holds the last readings of a sparkline card, newest last and
	// at most 30, ending with Value. It is empty for other cards.
	History []float64 `json:"history,omitempty"`
	// Updated is the time of the latest reading.
	Updated time.Time `json:"updated"`
}

// Spec describes one card and how its value moves.
type Spec struct {
	// ID names the card.
	ID CardID
	// Title is the card's heading.
	Title string
	// Unit is the unit of the card's value, possibly empty.
	Unit string
	// Every is the interval between updates.
	Every time.Duration
	// Min and Max bound the card's value.
	Min, Max float64
	// Spark makes the card keep a history of its recent values.
	Spark bool
}

// DefaultSpecs are the dashboard's six cards.
var DefaultSpecs = []Spec{
	{ID: "orders", Title: "Orders per minute", Unit: "/min", Every: time.Second, Min: 40, Max: 120},
	{ID: "queue", Title: "Queue depth", Unit: "jobs", Every: 500 * time.Millisecond, Min: 0, Max: 250},
	{ID: "errors", Title: "Error rate", Unit: "%", Every: 2 * time.Second, Min: 0, Max: 5},
	{ID: "p95", Title: "p95 latency", Unit: "ms", Every: time.Second, Min: 80, Max: 400},
	{ID: "users", Title: "Active users", Unit: "", Every: 3 * time.Second, Min: 200, Max: 900},
	{ID: "throughput", Title: "Throughput", Unit: "req/s", Every: time.Second, Min: 300, Max: 1500, Spark: true},
}
