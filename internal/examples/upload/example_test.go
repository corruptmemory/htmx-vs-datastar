package upload

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/jobs"
	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/uploads"
	"github.com/corruptmemory/htmx-vs-datastar/internal/examples/upload/uploadtest"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
)

var _ lab.Observable = (*jobs.Runner)(nil)

func TestNewExample(t *testing.T) {
	const dir = "internal/examples/upload/"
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

		if ex.Slug != "upload" || ex.Number != "7" || ex.Title != "Upload, then process" || ex.Group != lab.AppPatterns {
			t.Errorf("got slug %q, number %q, title %q, group %q", ex.Slug, ex.Number, ex.Title, ex.Group)
		}
		if want := "Upload a generated CSV, then watch it processed as a job that reports bad rows without stopping."; ex.Lede != want {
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
			if want := []string{"internal/domain/jobs", "internal/domain/uploads"}; !slices.Equal(impl.Domain, want) {
				t.Errorf("%s: Domain %q, want %q", tt.col, impl.Domain, want)
			}

			rec := httptest.NewRecorder()
			impl.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
			if want := "/x/upload/" + string(tt.col) + "/upload"; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("%s: page does not upload to %s", tt.col, want)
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

// TestColumnsHaveSeparateRunners uploads in the ds-sdk column and expects a
// job there only.
func TestColumnsHaveSeparateRunners(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ex := New(clock.System{}, 1)
		defer ex.Close()
		r := uploadtest.Request(t.Context(), sess, uploadtest.File("a.csv", uploads.Generate(1, 200)))
		rec := httptest.NewRecorder()
		ex.Impls[lab.DSSDK].Handler.ServeHTTP(rec, r)
		if rec.Code != 200 {
			t.Fatalf("ds-sdk POST /upload = %d, want 200", rec.Code)
		}
		for _, col := range lab.Columns {
			got := ex.Impls[col].State.Snapshot(sess)
			if want := col == lab.DSSDK; (got != nil) != want {
				t.Errorf("%s: snapshot %+v; want a job: %v", col, got, want)
			}
		}
	})
}
