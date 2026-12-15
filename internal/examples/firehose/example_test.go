package firehose

import (
	"encoding/json"
	"html"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	domain "github.com/corruptmemory/htmx-vs-datastar/internal/domain/firehose"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/firehose/firehosetest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

var _ lab.Observable = (*domain.Hose)(nil)

// columns says how each column's page talks to its handler, which New
// serves at /x/firehose/<column>.
var columns = map[lab.Column]firehosetest.Column{
	lab.DSSDK: firehosetest.Datastar("ds-sdk", "/x/firehose/ds-sdk", nil),
	lab.DSRaw: firehosetest.Datastar("ds-raw", "/x/firehose/ds-raw", nil),
	lab.HTMX:  firehosetest.HTMX("/x/firehose/htmx", nil),
}

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/firehose/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
		start      string   // what the page's Start button sends to
	}{
		{lab.DSSDK, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dssdk/handlers.go"}, nil,
			`@post('/x/firehose/ds-sdk/start')`},
		{lab.DSRaw, []string{dir + "ds/signals.go", dir + "ds/views.templ", dir + "dsraw/handlers.go"}, []string{"internal/dsraw", "internal/sse"},
			`@post('/x/firehose/ds-raw/start')`},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, []string{"internal/sse"},
			`hx-post="/x/firehose/htmx/start"`},
	}
	synctest.Test(t, func(t *testing.T) {
		ex := New(clock.System{}, firehosetest.Seed)
		defer ex.Close()

		if ex.Slug != "firehose" || ex.Number != "12" || ex.Title != "Fire hose" || ex.Group != lab.Probes {
			t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
		}
		if ex.Timing != lab.CountFrames || ex.OpenAsUser {
			t.Errorf("timing %q and open as user %v, want %q and false", ex.Timing, ex.OpenAsUser, lab.CountFrames)
		}
		if ex.Lede == "" {
			t.Error("no lede")
		}
		if !strings.Contains(ex.Notes, "## Configuration") {
			t.Errorf("notes without a Configuration section: %.200q", ex.Notes)
		}
		if ex.Close == nil {
			t.Error("no Close; the columns' hoses run actors")
		}
		if len(ex.Impls) != len(lab.Columns) {
			t.Errorf("%d columns, want %d", len(ex.Impls), len(lab.Columns))
		}
		states := map[lab.Observable]lab.Column{}
		var tables []domain.Table
		for _, tt := range tests {
			impl, ok := ex.Impls[tt.col]
			if !ok || impl.Handler == nil {
				t.Errorf("%s: missing, or without a handler", tt.col)
				continue
			}
			if _, ok := impl.State.(*domain.Hose); !ok {
				t.Errorf("%s: state %T, want a *firehose.Hose", tt.col, impl.State)
			}
			if other, dup := states[impl.State]; dup {
				t.Errorf("%s shares its state with %s", tt.col, other)
			}
			states[impl.State] = tt.col
			if !slices.Equal(impl.Domain, []string{"internal/domain/firehose"}) {
				t.Errorf("%s: domain %q", tt.col, impl.Domain)
			}
			rec := httptest.NewRecorder()
			impl.Handler.ServeHTTP(rec, firehosetest.In(firehosetest.SessA, httptest.NewRequest("GET", "/", nil)))
			body := rec.Body.String()
			if !strings.Contains(html.UnescapeString(body), tt.start) {
				t.Errorf("%s: page does not start with %s", tt.col, tt.start)
			}
			tables = append(tables, firehosetest.FindTable(t, body))

			var own, sharedDirs []string
			for _, s := range impl.Sources {
				if !s.Shared {
					own = append(own, s.Path)
					continue
				}
				d := s.Path[:strings.LastIndex(s.Path, "/")]
				if !slices.Contains(sharedDirs, d) {
					sharedDirs = append(sharedDirs, d)
				}
			}
			if !slices.Equal(own, tt.own) {
				t.Errorf("%s: own sources %q, want %q", tt.col, own, tt.own)
			}
			if !slices.Equal(sharedDirs, tt.sharedDirs) {
				t.Errorf("%s: shared sources from %q, want %q", tt.col, sharedDirs, tt.sharedDirs)
			}
		}
		for i := 1; i < len(tables); i++ {
			if tables[i] != tables[0] {
				t.Errorf("%s's page starts from another table than %s's", tests[i].col, tests[0].col)
			}
		}
	})
}

// running reads whether snap, a hose's snapshot, says the session runs, and
// at what rate.
func running(t *testing.T, snap any) (bool, int) {
	t.Helper()
	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("snapshot %#v: %v", snap, err)
	}
	var s struct {
		Rate    int  `json:"rate"`
		Running bool `json:"running"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("snapshot %s: %v", b, err)
	}
	return s.Running, s.Rate
}

// TestSessionsKeepTheirOwnState starts session A at 30 a second in each
// column: session A's page and state panel show it running, and session
// B's show it stopped at 10.
func TestSessionsKeepTheirOwnState(t *testing.T) {
	for _, col := range lab.Columns {
		t.Run(string(col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ex := New(clock.System{}, firehosetest.Seed)
				defer ex.Close()
				impl := ex.Impls[col]
				c := columns[col]
				c.Answer(t, firehosetest.Serve(impl.Handler, firehosetest.SessA, c.Rate("30")))
				c.Answer(t, firehosetest.Serve(impl.Handler, firehosetest.SessA, c.Start()))
				for _, tt := range []struct {
					sess    session.ID
					running bool
					rate    int
				}{
					{firehosetest.SessA, true, 30},
					{firehosetest.SessB, false, 10},
				} {
					want := firehosetest.StatusOf(domain.Status{Rate: tt.rate, Running: tt.running})
					if got := firehosetest.ParsePage(t, firehosetest.GetPage(t, impl.Handler, tt.sess)).Status; got != want {
						t.Errorf("session %.4s…'s page says %q, want %q", tt.sess, got, want)
					}
					if run, rate := running(t, impl.State.Snapshot(tt.sess)); run != tt.running || rate != tt.rate {
						t.Errorf("session %.4s…'s state: running %v at %d, want %v at %d", tt.sess, run, rate, tt.running, tt.rate)
					}
				}
			})
		})
	}
}

// TestColumnsDoNotShare starts session A in each column in turn: only that
// column's page and state show it running.
func TestColumnsDoNotShare(t *testing.T) {
	for _, col := range lab.Columns {
		t.Run(string(col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ex := New(clock.System{}, firehosetest.Seed)
				defer ex.Close()
				c := columns[col]
				c.Answer(t, firehosetest.Serve(ex.Impls[col].Handler, firehosetest.SessA, c.Start()))
				for _, other := range lab.Columns {
					want := firehosetest.Stopped
					if other == col {
						want = firehosetest.Running(10)
					}
					if got := firehosetest.ParsePage(t, firehosetest.GetPage(t, ex.Impls[other].Handler, firehosetest.SessA)).Status; got != want {
						t.Errorf("%s's page says %q, want %q", other, got, want)
					}
					if run, _ := running(t, ex.Impls[other].State.Snapshot(firehosetest.SessA)); run != (other == col) {
						t.Errorf("%s's state: running %v, want %v", other, run, other == col)
					}
				}
			})
		})
	}
}
