package ssetest

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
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

// TestFailAfter sends three events through package sse's writer on a
// FailAfter: the first Writes reach the recorder and the rest fail.
func TestFailAfter(t *testing.T) {
	for _, writes := range []int{0, 1, 2} {
		t.Run(strconv.Itoa(writes), func(t *testing.T) {
			rec := httptest.NewRecorder()
			stream, err := sse.NewWriter(&FailAfter{ResponseWriter: rec, Writes: writes}, httptest.NewRequest("GET", "/watch", nil))
			if err != nil {
				t.Fatalf("NewWriter: %v", err)
			}
			for i := range 3 {
				err := stream.Send(sse.Event{Data: "x"})
				if broken := i >= writes; broken != errors.Is(err, ErrBroken) || (!broken && err != nil) {
					t.Errorf("event %d: Send = %v, want ErrBroken %t", i+1, err, broken)
				}
			}
			if got := len(Parse(t, rec.Body.Bytes())); got != writes {
				t.Errorf("%d events reached the recorder, want %d", got, writes)
			}
		})
	}
}
