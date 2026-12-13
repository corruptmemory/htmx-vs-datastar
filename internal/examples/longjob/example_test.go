package longjob

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
	"github.com/corruptmemory/htmx-vs-datastar/internal/sse"
)

var _ lab.Observable = (*jobs.Runner)(nil)

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/longjob/"
	tests := []struct {
		col        lab.Column
		own        []string // the column's own source paths, in order
		sharedDirs []string // the directories of its shared sources
	}{
		{lab.DSSDK, []string{dir + "ds/views.templ", dir + "dssdk/handlers.go"}, nil},
		{lab.DSRaw, []string{dir + "ds/views.templ", dir + "dsraw/handlers.go"}, []string{"internal/dsraw", "internal/sse"}},
		{lab.HTMX, []string{dir + "hx/handlers.go", dir + "hx/views.templ"}, []string{"internal/sse"}},
	}
	synctest.Test(t, func(t *testing.T) {
		ex := New(clock.System{}, 1)
		defer ex.Close()

		if ex.Slug != "longjob" || ex.Number != "2" || ex.Title != "Long job" || ex.Group != lab.AppPatterns {
			t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
		}
		if want := "Start a job, watch its progress, cancel it or let it fail; reload and pick it up again."; ex.Lede != want {
			t.Errorf("lede %q, want %q", ex.Lede, want)
		}
		if !strings.Contains(ex.Notes, "## Configuration") || !strings.Contains(ex.Notes, "## Findings") {
			t.Errorf("notes without a Configuration or Findings section: %q", ex.Notes)
		}
		if len(ex.Impls) != len(lab.Columns) {
			t.Errorf("%d columns, want %d", len(ex.Impls), len(lab.Columns))
		}
		states := map[lab.Observable]lab.Column{}
		for _, tt := range tests {
			impl, ok := ex.Impls[tt.col]
			if !ok || impl.Handler == nil || impl.State == nil {
				t.Errorf("%s: missing, or without a handler or state", tt.col)
				continue
			}
			if other, dup := states[impl.State]; dup {
				t.Errorf("%s shares its state with %s", tt.col, other)
			}
			states[impl.State] = tt.col

			rec := httptest.NewRecorder()
			impl.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
			if want := "/x/longjob/" + string(tt.col) + "/start"; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("%s: page does not start jobs at %s", tt.col, want)
			}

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
	})
}

// TestWatchPicksUpAJobInProgress opens each column's watch while a job runs,
// as a reload does, and expects the job's current step first, then every
// later step once, then the end.
func TestWatchPicksUpAJobInProgress(t *testing.T) {
	tests := []struct {
		col         lab.Column
		contentType string
		body        string
	}{
		{lab.DSSDK, "application/json", `{"failAt":0}`},
		{lab.DSRaw, "application/json", `{"failAt":0}`},
		{lab.HTMX, "application/x-www-form-urlencoded", "fail_at=0"},
	}
	const sess = session.ID("0123456789abcdef0123456789abcdef")
	for _, tt := range tests {
		t.Run(string(tt.col), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ex := New(clock.System{}, 7)
				defer ex.Close()
				impl := ex.Impls[tt.col]
				ctx := session.With(t.Context(), sess)

				start := httptest.NewRequestWithContext(ctx, "POST", "/start", strings.NewReader(tt.body))
				start.Header.Set("Content-Type", tt.contentType)
				impl.Handler.ServeHTTP(httptest.NewRecorder(), start)
				// Each step is a change of its own: the steps are at least
				// 150ms apart, and the test waits for each in turn.
				changes, stop := impl.State.Watch(sess)
				for range 5 {
					<-changes
				}
				stop()

				rec := httptest.NewRecorder()
				impl.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "GET", "/watch", nil))
				events, err := sse.ParseAll(rec.Body.Bytes())
				if err != nil {
					t.Fatalf("parse watch: %v", err)
				}
				// The panel at step 5, then steps 6 to 20.
				if len(events) != 16 {
					t.Fatalf("got %d events, want 16", len(events))
				}
				if first := events[0].Data; !strings.Contains(first, `<progress max="20" value="5">`) {
					t.Errorf("first event %q, want the panel at step 5", first)
				}
				if last := events[15].Data; !strings.Contains(last, "succeeded") {
					t.Errorf("last event %q, want the succeeded panel", last)
				}
			})
		})
	}
}

func TestColumnsHaveSeparateRunners(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ex := New(clock.System{}, 1)
		defer ex.Close()
		const sess = session.ID("0123456789abcdef0123456789abcdef")
		r := httptest.NewRequest("POST", "/start", strings.NewReader(`{"failAt":0}`))
		rec := httptest.NewRecorder()
		ex.Impls[lab.DSSDK].Handler.ServeHTTP(rec, r.WithContext(session.With(r.Context(), sess)))
		if rec.Code != 200 {
			t.Fatalf("ds-sdk POST /start = %d, want 200", rec.Code)
		}
		for _, col := range lab.Columns {
			got := ex.Impls[col].State.Snapshot(sess)
			if want := col == lab.DSSDK; (got != nil) != want {
				t.Errorf("%s: snapshot %+v; want a job: %v", col, got, want)
			}
		}
	})
}
