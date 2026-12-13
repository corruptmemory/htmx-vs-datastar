package sse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestEventBytes(t *testing.T) {
	tests := []struct {
		name string
		e    Event
		want string
	}{
		{"multi-line data", Event{Name: "datastar-patch-elements", Data: "elements <p>a</p>\nelements <p>b</p>"},
			"event: datastar-patch-elements\ndata: elements <p>a</p>\ndata: elements <p>b</p>\n\n"},
		{"data only", Event{Data: "<p>x</p>"}, "data: <p>x</p>\n\n"},
		{"all fields", Event{Name: "tick", ID: "7", Retry: 2500 * time.Millisecond, Data: "1"},
			"event: tick\nid: 7\nretry: 2500\ndata: 1\n\n"},
		{"empty data", Event{Name: "ping"}, "event: ping\n\n"},
		{"trailing newline", Event{Data: "a\n"}, "data: a\ndata: \n\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.e.Bytes()); got != tt.want {
				t.Errorf("Bytes() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSplitterAtEveryBoundary(t *testing.T) {
	want := []Event{
		{Name: "datastar-patch-elements", Data: "elements <p>a</p>\nelements <p>b</p>"},
		{ID: "7", Retry: 2500 * time.Millisecond, Data: "1"},
		{Name: "tick", Data: "x"},
	}
	var b []byte
	for _, e := range want {
		b = append(b, e.Bytes()...)
	}
	for i := 0; i <= len(b); i++ {
		var s Splitter
		got := append(s.Feed(b[:i]), s.Feed(b[i:])...)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("split at %d: got %+v, want %+v", i, got, want)
		}
	}
}

func TestParseAll(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    []Event
		wantErr bool
	}{
		{"partial", "data: x\n", nil, true},
		{"partial line", "data: x", nil, true},
		{"crlf and comments", ": hi\r\ndata: x\r\n\r\n", []Event{{Data: "x"}}, false},
		{"comment-only block", ": hi\n\ndata: y\n\n", []Event{{Data: "y"}}, false},
		{"unknown field and no space", "foo: bar\ndata:z\n\n", []Event{{Data: "z"}}, false},
		{"only one space stripped", "data:  z\n\n", []Event{{Data: " z"}}, false},
		{"empty", "", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseAll([]byte(tt.in))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestWriter(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	w, err := NewWriter(rec, req)
	if err != nil {
		t.Fatal(err)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q", got)
	}
	rec.Flushed = false
	if err := w.Send(Event{Data: "hi"}); err != nil {
		t.Fatal(err)
	}
	if !rec.Flushed {
		t.Error("Send did not flush")
	}
	if got := rec.Body.String(); got != "data: hi\n\n" {
		t.Errorf("body = %q", got)
	}
	cancel()
	if err := w.Send(Event{Data: "late"}); err != context.Canceled {
		t.Errorf("Send after cancel = %v, want context.Canceled", err)
	}
}

type noFlush struct{ http.ResponseWriter }

func TestNewWriterWithoutFlusher(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if _, err := NewWriter(noFlush{httptest.NewRecorder()}, req); err == nil {
		t.Error("expected an error when flushing is unsupported")
	}
}
