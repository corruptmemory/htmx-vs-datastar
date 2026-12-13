package dashboard

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/metrics"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/ds"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/dashboard/hx"
)

// TestCardMarkupMatches checks that both libraries draw a card with the same
// markup: the page's cards are identical, and htmx's streamed card differs
// only by the attribute that swaps it out of band.
func TestCardMarkupMatches(t *testing.T) {
	at := time.Date(2026, 12, 13, 9, 30, 5, 0, time.UTC)
	tests := []struct {
		name string
		card metrics.Card
	}{
		{"plain", metrics.Card{ID: "orders", Title: "Orders", Unit: "/min", Value: 42.5, Updated: at}},
		{"sparkline", metrics.Card{ID: "throughput", Title: "Throughput", Unit: "req/s", Value: 812.3, History: []float64{790, 801.5, 812.3}, Updated: at}},
	}
	const oob = ` hx-swap-oob="outerMorph"`
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := renderCard(t, ds.Card(tt.card))
			if !strings.Contains(want, `id="card-`+string(tt.card.ID)+`"`) || !strings.Contains(want, tt.card.Title) {
				t.Fatalf("ds.Card rendered %q", want)
			}
			if got := renderCard(t, hx.Card(tt.card)); got != want {
				t.Errorf("hx.Card differs from ds.Card:\nhx %s\nds %s", got, want)
			}
			update := renderCard(t, hx.Update(tt.card))
			if strings.Count(update, oob) != 1 {
				t.Errorf("hx.Update %q lacks %q", update, oob)
			}
			if got := strings.Replace(update, oob, "", 1); got != want {
				t.Errorf("hx.Update differs from ds.Card beyond %q:\nhx %s\nds %s", oob, got, want)
			}
		})
	}
}

// renderCard returns the HTML of c.
func renderCard(t *testing.T, c templ.Component) string {
	t.Helper()
	var b strings.Builder
	if err := c.Render(context.Background(), &b); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return b.String()
}
