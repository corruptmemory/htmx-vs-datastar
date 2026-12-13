package dsraw

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

type testSignals struct {
	Q      string `json:"q"`
	FailAt int    `json:"failAt"`
}

func TestReadSignals(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		target  string
		body    string
		want    testSignals
		wantErr bool
	}{
		{name: "get query", method: "GET", target: `/?datastar={"q":"jo"}`, want: testSignals{Q: "jo"}},
		{name: "delete query", method: "DELETE", target: `/?datastar={"q":"x"}`, want: testSignals{Q: "x"}},
		{name: "get absent leaves v untouched", method: "GET", target: "/", want: testSignals{}},
		{name: "post body", method: "POST", target: "/", body: `{"failAt":12}`, want: testSignals{FailAt: 12}},
		{name: "post bad body", method: "POST", target: "/", body: `{failAt:`, wantErr: true},
		{name: "get bad query", method: "GET", target: "/?datastar=%7Bbad", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, tt.target, strings.NewReader(tt.body))
			var got testSignals
			err := ReadSignals(r, &got)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// stream runs f against a fresh Stream and returns the response body.
func stream(t *testing.T, f func(*Stream) error) string {
	t.Helper()
	rec := httptest.NewRecorder()
	s, err := NewStream(rec, httptest.NewRequest("GET", "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := f(s); err != nil {
		t.Fatal(err)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	return rec.Body.String()
}

func TestPatchElementsFraming(t *testing.T) {
	const el = `<div id="a">x</div>`
	tests := []struct {
		name string
		html string
		p    Patch
		want string
	}{
		{"plain", el, Patch{}, "event: datastar-patch-elements\ndata: elements <div id=\"a\">x</div>\n\n"},
		{"selector and mode", el, Patch{Selector: "#job", Mode: "inner"},
			"event: datastar-patch-elements\ndata: selector #job\ndata: mode inner\ndata: elements <div id=\"a\">x</div>\n\n"},
		{"outer mode omitted", el, Patch{Mode: "outer"}, "event: datastar-patch-elements\ndata: elements <div id=\"a\">x</div>\n\n"},
		{"multi-line", "<p>1</p>\n<p>2</p>", Patch{},
			"event: datastar-patch-elements\ndata: elements <p>1</p>\ndata: elements <p>2</p>\n\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stream(t, func(s *Stream) error { return s.PatchElements(tt.html, tt.p) })
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if _, err := sse.ParseAll([]byte(got)); err != nil {
				t.Errorf("ParseAll: %v", err)
			}
		})
	}
}

func TestPatchSignalsFraming(t *testing.T) {
	got := stream(t, func(s *Stream) error { return s.PatchSignals(map[string]int{"n": 1}) })
	want := "event: datastar-patch-signals\ndata: signals {\"n\":1}\n\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPatchSignalsUnmarshalable(t *testing.T) {
	rec := httptest.NewRecorder()
	s, err := NewStream(rec, httptest.NewRequest("GET", "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PatchSignals(make(chan int)); err == nil {
		t.Error("want error for unmarshalable value")
	}
	if rec.Body.Len() != 0 {
		t.Errorf("wrote %q on error", rec.Body.String())
	}
}

func TestPatchAfterRequestDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	s, err := NewStream(httptest.NewRecorder(), r)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := s.PatchElements("<p></p>", Patch{}); err == nil {
		t.Error("want error after cancel")
	}
}

func TestRenderString(t *testing.T) {
	type key struct{}
	c := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		_, err := w.Write([]byte("<b>" + ctx.Value(key{}).(string) + "</b>"))
		return err
	})
	ctx := context.WithValue(context.Background(), key{}, "hi")
	got, err := RenderString(ctx, c)
	if err != nil || got != "<b>hi</b>" {
		t.Errorf("got %q, %v", got, err)
	}
}
