package ssetest

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

func TestStream(t *testing.T) {
	// ticks sends one event a second until the request ends, or n events
	// when n is above zero.
	ticks := func(n int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			stream, err := sse.NewWriter(w, r)
			if err != nil {
				t.Errorf("NewWriter: %v", err)
				return
			}
			for i := 1; n <= 0 || i <= n; i++ {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(time.Second):
				}
				if err := stream.Send(sse.Event{Name: r.Method, Data: r.URL.Path}); err != nil {
					return
				}
			}
		}
	}
	tests := []struct {
		name string
		h    http.HandlerFunc
		d    time.Duration
		want int
	}{
		{"ended after d", ticks(0), 3500 * time.Millisecond, 3},
		{"ends by itself first", ticks(2), time.Hour, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				got := Stream(t, tt.h, "GET", "/watch", tt.d)
				want := make([]sse.Event, tt.want)
				for i := range want {
					want[i] = sse.Event{Name: "GET", Data: "/watch"}
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("events %+v, want %+v", got, want)
				}
				if took := time.Since(start); took > tt.d {
					t.Errorf("Stream took %v, more than %v", took, tt.d)
				}
			})
		})
	}
}

func TestNoFlush(t *testing.T) {
	err := http.NewResponseController(NoFlush{httptest.NewRecorder()}).Flush()
	if err == nil {
		t.Error("a NoFlush flushed")
	}
}
