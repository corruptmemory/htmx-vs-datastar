package sse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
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

// heldBytes returns the bytes s holds of its current line and of its current
// event's data.
func (s *Splitter) heldBytes() int { return len(s.line.b) + len(s.data.b) }

func TestSplitterLimit(t *testing.T) {
	const limit = 1024
	big := strings.Repeat("x", 100_000)
	threeLines := strings.Repeat("y", 500) + "\n" + strings.Repeat("y", 500) + "\n" + strings.Repeat("y", 500)
	mega := strings.Repeat("z", 1<<20)
	// "€" is three bytes; these put it across byte 1,024 of the data.
	euroAt1022 := strings.Repeat("a", 1022) + "€" + strings.Repeat("b", 100)
	euroAt1023 := strings.Repeat("a", 1023) + "€" + strings.Repeat("b", 100)
	tests := []struct {
		name     string
		limit    int
		in       string // the stream up to the blank line that ends its one event
		piece    int    // bytes per Feed; 0 for one Feed
		wantData string
		wantSize int
	}{
		{"one long data line", limit, "data: " + big, 0, big[:limit], len(big)},
		{"three data lines", limit, "data: " + strings.ReplaceAll(threeLines, "\n", "\ndata: "), 0,
			threeLines[:limit], len(threeLines)},
		{"a 1 MB line in 4 KB pieces", limit, "data: " + mega, 4096, mega[:limit], len(mega)},
		{"a long comment line", limit, ": " + big + "\ndata: x", 4096, "x", 0},
		{"a long event name", limit, "event: " + big + "\ndata: x", 4096, "x", 0},
		{"a character across the limit at 1,022", limit, "data: " + euroAt1022, 0,
			euroAt1022[:1022], len(euroAt1022)},
		{"a character across the limit at 1,023", limit, "data: " + euroAt1023, 0,
			euroAt1023[:1023], len(euroAt1023)},
		{"no limit", 0, "data: " + big, 4096, big, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Splitter{Limit: tt.limit}
			var got []Event
			feed := func(p string) {
				got = append(got, s.Feed([]byte(p))...)
				if tt.limit > 0 && s.heldBytes() > tt.limit {
					t.Fatalf("the splitter holds %d bytes of line and data, want at most %d", s.heldBytes(), tt.limit)
				}
			}
			for p := tt.in; p != ""; {
				n := len(p)
				if tt.piece > 0 {
					n = min(n, tt.piece)
				}
				feed(p[:n])
				p = p[n:]
			}
			feed("\n\n")
			if len(got) != 1 {
				t.Fatalf("got %d events, want 1", len(got))
			}
			e := got[0]
			if e.Data != tt.wantData || e.Size != tt.wantSize {
				t.Errorf("Data has %d bytes, Size %d; want %d bytes, Size %d", len(e.Data), e.Size, len(tt.wantData), tt.wantSize)
			}
			if !utf8.ValidString(e.Data) {
				t.Errorf("Data is not valid UTF-8: it ends in %q", e.Data[max(0, len(e.Data)-4):])
			}
			if tt.limit > 0 && len(e.Name) > tt.limit {
				t.Errorf("Name has %d bytes, more than the limit", len(e.Name))
			}
		})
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
		{"fields with no colon", "data\r\ndata: x\r\nevent\r\n\r\n", []Event{{Data: "\nx"}}, false},
		{"every field in crlf", "event: tick\r\nid: 7\r\nretry: 25\r\ndata:\r\n\r\n",
			[]Event{{Name: "tick", ID: "7", Retry: 25 * time.Millisecond}}, false},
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
