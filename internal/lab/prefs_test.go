package lab

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	latencyMsg = "latency_ms must be one of 0, 50, 200, 500"
	gzipMsg    = "gzip must be on or off"
)

func TestPrefsEndpoint(t *testing.T) {
	defaults := Prefs{LatencyMS: 200, Gzip: true}
	tests := []struct {
		name       string
		form       string
		wantStatus int
		wantBody   string // trimmed; checked when the status is 400
		want       Prefs  // what GET /lab/prefs answers afterwards
	}{
		{"both fields", "latency_ms=50&gzip=off", 204, "", Prefs{50, false}},
		{"latency only keeps gzip", "latency_ms=500", 204, "", Prefs{500, true}},
		{"gzip only keeps latency", "gzip=off", 204, "", Prefs{200, false}},
		{"zero latency", "latency_ms=0&gzip=on", 204, "", Prefs{0, true}},
		{"no fields", "", 204, "", defaults},
		{"latency not a choice", "latency_ms=75", 400, latencyMsg, defaults},
		{"latency not a number", "latency_ms=abc", 400, latencyMsg, defaults},
		{"latency empty", "latency_ms=", 400, latencyMsg, defaults},
		{"bad latency stores no gzip", "latency_ms=75&gzip=off", 400, latencyMsg, defaults},
		{"gzip not on or off", "gzip=maybe", 400, gzipMsg, defaults},
		{"bad gzip stores no latency", "latency_ms=50&gzip=yes", 400, gzipMsg, defaults},
		{"malformed form", "latency_ms=%zz", 400, `bad form: invalid URL escape "%zz"`, defaults},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tl := newTestLab(t, Config{DefaultLatencyMS: defaults.LatencyMS, Gzip: defaults.Gzip}, nil)
			rec := tl.serve(formRequest(t.Context(), "/lab/prefs", tt.form, sess1))
			if rec.Code != tt.wantStatus {
				t.Fatalf("POST /lab/prefs %q = %d, want %d (body %q)", tt.form, rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantStatus == http.StatusBadRequest {
				if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
					t.Errorf("body = %q, want %q", got, tt.wantBody)
				}
			}
			rec = tl.serve(newRequest(t.Context(), http.MethodGet, "/lab/prefs", nil, sess1))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /lab/prefs = %d, want 200", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("GET /lab/prefs Content-Type = %q, want application/json", ct)
			}
			var got Prefs
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("GET /lab/prefs body %q: %v", rec.Body, err)
			}
			if got != tt.want {
				t.Errorf("GET /lab/prefs = %+v, want %+v", got, tt.want)
			}
			if got := tl.lab.Prefs(sess1); got != tt.want {
				t.Errorf("Lab.Prefs = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPrefsJSON(t *testing.T) {
	tl := newTestLab(t, Config{DefaultLatencyMS: 50}, nil)
	rec := tl.serve(newRequest(t.Context(), http.MethodGet, "/lab/prefs", nil, sess1))
	if got := strings.TrimSpace(rec.Body.String()); got != `{"latencyMs":50,"gzip":false}` {
		t.Errorf("GET /lab/prefs = %s, want {\"latencyMs\":50,\"gzip\":false}", got)
	}
}

func TestPrefsPerSession(t *testing.T) {
	tl := newTestLab(t, Config{DefaultLatencyMS: 0, Gzip: true}, nil)
	if rec := tl.serve(formRequest(t.Context(), "/lab/prefs", "latency_ms=500&gzip=off", sess1)); rec.Code != http.StatusNoContent {
		t.Fatalf("POST /lab/prefs = %d, want 204", rec.Code)
	}
	if got, want := tl.lab.Prefs(sess1), (Prefs{500, false}); got != want {
		t.Errorf("Prefs(s1) = %+v, want %+v", got, want)
	}
	if got, want := tl.lab.Prefs(sess2), (Prefs{0, true}); got != want {
		t.Errorf("Prefs(s2) = %+v, want the defaults %+v", got, want)
	}
}

func TestPrefsMultipartForm(t *testing.T) {
	tl := newTestLab(t, Config{}, nil)
	body := "--b\r\nContent-Disposition: form-data; name=\"latency_ms\"\r\n\r\n200\r\n--b--\r\n"
	req := newRequest(t.Context(), http.MethodPost, "/lab/prefs", strings.NewReader(body), sess1)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	if rec := tl.serve(req); rec.Code != http.StatusNoContent {
		t.Fatalf("POST /lab/prefs = %d, want 204 (body %q)", rec.Code, rec.Body)
	}
	if got := tl.lab.Prefs(sess1).LatencyMS; got != 200 {
		t.Errorf("latency = %d, want 200", got)
	}
}
