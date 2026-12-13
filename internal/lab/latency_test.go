package lab

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

func TestLatency(t *testing.T) {
	tests := []struct {
		name      string
		latencyMS int
		endAfter  time.Duration // when the request ends, if before the handler runs; 0 for never
		wantRanAt time.Duration // when the handler runs; -1 for never
		wantDone  time.Duration // when the chain returns
	}{
		{"none", 0, 0, 0, 0},
		{"50ms", 50, 0, 50 * time.Millisecond, 50 * time.Millisecond},
		{"200ms", 200, 0, 200 * time.Millisecond, 200 * time.Millisecond},
		{"request ends first", 500, 100 * time.Millisecond, -1, 100 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ran := make(chan time.Time, 1)
				tl := newTestLab(t, Config{}, func(Column) http.Handler {
					return http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ran <- time.Now() })
				})
				form := fmt.Sprintf("latency_ms=%d", tt.latencyMS)
				if rec := tl.serve(formRequest(t.Context(), "/lab/prefs", form, sess1)); rec.Code != http.StatusNoContent {
					t.Fatalf("POST /lab/prefs = %d, want 204", rec.Code)
				}

				start := time.Now()
				ctx, end := context.WithCancel(t.Context())
				defer end()
				done := make(chan time.Time, 1)
				go func() {
					tl.serve(newRequest(ctx, http.MethodGet, "/x/demo/ds-sdk/", nil, sess1))
					done <- time.Now()
				}()

				rec := tl.serve(newRequest(t.Context(), http.MethodGet, "/lab/prefs", nil, sess1))
				if rec.Code != http.StatusOK || time.Since(start) != 0 {
					t.Errorf("GET /lab/prefs = %d at +%v, want 200 at +0", rec.Code, time.Since(start))
				}

				if tt.endAfter > 0 {
					time.Sleep(tt.endAfter)
					end()
				}
				if got := (<-done).Sub(start); got != tt.wantDone {
					t.Errorf("chain returned at +%v, want +%v", got, tt.wantDone)
				}
				select {
				case at := <-ran:
					if tt.wantRanAt < 0 {
						t.Errorf("handler ran at +%v, want never", at.Sub(start))
					} else if got := at.Sub(start); got != tt.wantRanAt {
						t.Errorf("handler ran at +%v, want +%v", got, tt.wantRanAt)
					}
				default:
					if tt.wantRanAt >= 0 {
						t.Errorf("handler never ran, want it at +%v", tt.wantRanAt)
					}
				}
			})
		})
	}
}
