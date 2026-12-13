package wizard

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/corruptmemory/htmx-vs-datastar/internal/clock"
	"github.com/corruptmemory/htmx-vs-datastar/internal/lab"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

const (
	sess  session.ID = "s1"
	sess2 session.ID = "s2"
)

var _ lab.Observable = (*Desk)(nil)

func goodDraft() Draft {
	return Draft{Workspace: "Brook Labs", Email: "ada@example.com", TimeZone: "UTC", Theme: "dark", Digest: true, Host: "db.example.com", Port: "5432"}
}

func TestValidateSteps(t *testing.T) {
	const (
		wsEmpty = "Enter a workspace name."
		wsRule  = "Use 3 to 40 letters, digits, spaces or hyphens."
		emMsg   = "Enter an email address like name@example.com."
	)
	tests := []struct {
		name   string
		step   int
		change func(*Draft)
		want   []FieldError
	}{
		{"good 1", 1, func(*Draft) {}, nil},
		{"workspace empty", 1, func(d *Draft) { d.Workspace = "  " }, []FieldError{{"workspace", wsEmpty}}},
		{"workspace short", 1, func(d *Draft) { d.Workspace = "ab" }, []FieldError{{"workspace", wsRule}}},
		{"workspace three", 1, func(d *Draft) { d.Workspace = " abc " }, nil},
		{"workspace forty", 1, func(d *Draft) {
			d.Workspace = "ééééééééééééééééééééééééééééééééééééééé"
		}, nil},
		{"workspace forty-one", 1, func(d *Draft) {
			d.Workspace = "ééééééééééééééééééééééééééééééééééééééééé"
		}, []FieldError{{"workspace", wsRule}}},
		{"workspace punctuation", 1, func(d *Draft) { d.Workspace = "Brook_Labs" }, []FieldError{{"workspace", wsRule}}},
		{"workspace hyphen digit space", 1, func(d *Draft) { d.Workspace = "Brook-Labs 2" }, nil},
		{"email missing", 1, func(d *Draft) { d.Email = "" }, []FieldError{{"email", emMsg}}},
		{"email no dot", 1, func(d *Draft) { d.Email = "ada@example" }, []FieldError{{"email", emMsg}}},
		{"email trimmed", 1, func(d *Draft) { d.Email = " ada@example.com " }, nil},
		{"both bad", 1, func(d *Draft) { d.Workspace = ""; d.Email = "x" }, []FieldError{{"workspace", wsEmpty}, {"email", emMsg}}},
		{"good 2", 2, func(*Draft) {}, nil},
		{"zone", 2, func(d *Draft) { d.TimeZone = "Mars/Base" }, []FieldError{{"timeZone", "Choose a time zone."}}},
		{"theme", 2, func(d *Draft) { d.Theme = "" }, []FieldError{{"theme", "Choose a theme."}}},
		{"zone and theme", 2, func(d *Draft) { d.TimeZone = ""; d.Theme = "neon" }, []FieldError{{"timeZone", "Choose a time zone."}, {"theme", "Choose a theme."}}},
		{"good 3", 3, func(*Draft) {}, nil},
		{"host empty", 3, func(d *Draft) { d.Host = " " }, []FieldError{{"host", "Enter a host name."}}},
		{"host space", 3, func(d *Draft) { d.Host = "db example.com" }, []FieldError{{"host", "Host names have no spaces."}}},
		{"host tab", 3, func(d *Draft) { d.Host = "db\texample.com" }, []FieldError{{"host", "Host names have no spaces."}}},
		{"port text", 3, func(d *Draft) { d.Port = "abc" }, []FieldError{{"port", "Enter a port from 1 to 65535."}}},
		{"port zero", 3, func(d *Draft) { d.Port = "0" }, []FieldError{{"port", "Enter a port from 1 to 65535."}}},
		{"port high", 3, func(d *Draft) { d.Port = "65536" }, []FieldError{{"port", "Enter a port from 1 to 65535."}}},
		{"port max", 3, func(d *Draft) { d.Port = " 65535 " }, nil},
		{"port empty", 3, func(d *Draft) { d.Port = "" }, []FieldError{{"port", "Enter a port from 1 to 65535."}}},
		{"step 4 has none", 4, func(d *Draft) { *d = Draft{} }, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := goodDraft()
			tc.change(&d)
			if got := Validate(tc.step, d); !slices.Equal(got, tc.want) {
				t.Errorf("Validate(%d) = %v, want %v", tc.step, got, tc.want)
			}
		})
	}
}

func TestValidationErrorFor(t *testing.T) {
	ve := &ValidationError{Step: 1, Errors: []FieldError{{"workspace", "w"}, {"email", "e"}}}
	if ve.For("email") != "e" || ve.For("workspace") != "w" || ve.For("host") != "" {
		t.Errorf("For: %q %q %q", ve.For("email"), ve.For("workspace"), ve.For("host"))
	}
	if ve.Error() == "" {
		t.Error("empty Error")
	}
}

func TestCheckFindsFirstFailingStep(t *testing.T) {
	tests := []struct {
		name     string
		change   func(*Draft)
		upTo     int
		wantStep int // 0 for nil
	}{
		{"bad 1 and 3", func(d *Draft) { d.Workspace = ""; d.Host = "" }, 4, 1},
		{"bad 2 and 3", func(d *Draft) { d.Theme = ""; d.Host = "" }, 4, 2},
		{"good 1 and 2, bad 3", func(d *Draft) { d.Port = "x" }, 4, 3},
		{"bad 3 not reached", func(d *Draft) { d.Port = "x" }, 3, 0},
		{"bad 2 not reached", func(d *Draft) { d.Theme = "" }, 2, 0},
		{"all good", func(*Draft) {}, 4, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := goodDraft()
			tc.change(&d)
			ve := Check(tc.upTo, d)
			switch {
			case tc.wantStep == 0 && ve != nil:
				t.Errorf("Check = %v, want nil", ve)
			case tc.wantStep != 0 && (ve == nil || ve.Step != tc.wantStep || len(ve.Errors) == 0):
				t.Errorf("Check = %+v, want step %d", ve, tc.wantStep)
			}
		})
	}
}

func TestTestConnection(t *testing.T) {
	tests := []struct {
		name, host, port string
		wantErr          string
		wantTested       bool
	}{
		{"succeeds", "db.example.com", "5432", "", true},
		{"trimmed", " db.example.com ", " 5432 ", "", true},
		{"no such host", "db.invalid", "5432", "Could not reach db.invalid:5432: no such host.", false},
		{"refused", "db.example.com", "9", "Could not reach db.example.com:9: connection refused.", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := NewDesk(clock.System{}, 1)
				defer d.Close()
				start := time.Now()
				err := d.Test(context.Background(), sess, tc.host, tc.port)
				if w := time.Since(start); w < time.Second || w > 3*time.Second {
					t.Errorf("waited %v, want 1s to 3s", w)
				}
				switch {
				case tc.wantErr == "" && err != nil:
					t.Fatalf("Test: %v", err)
				case tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr):
					t.Fatalf("Test = %v, want %q", err, tc.wantErr)
				}
				if got := d.Tested(sess, tc.host, tc.port); got != tc.wantTested {
					t.Errorf("Tested = %v, want %v", got, tc.wantTested)
				}
				if d.Tested(sess2, tc.host, tc.port) {
					t.Error("another session sees the test")
				}
			})
		})
	}
}

func TestTestedMatchesHostAndPortExactly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		if err := d.Test(context.Background(), sess, "db.example.com", "5432"); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			host, port string
			want       bool
		}{
			{"db.example.com", "5432", true},
			{"db.example.com", "5433", false},
			{"other.example.com", "5432", false},
		} {
			if got := d.Tested(sess, tc.host, tc.port); got != tc.want {
				t.Errorf("Tested(%q, %q) = %v", tc.host, tc.port, got)
			}
		}
	})
}

func TestTestValidatesBeforeWaiting(t *testing.T) {
	tests := []struct {
		name, host, port string
		field            string
	}{
		{"empty host", "", "5432", "host"},
		{"spaced host", "a b", "5432", "host"},
		{"bad port", "db.example.com", "70000", "port"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := NewDesk(clock.System{}, 1)
				defer d.Close()
				start := time.Now()
				err := d.Test(context.Background(), sess, tc.host, tc.port)
				var ve *ValidationError
				if !errors.As(err, &ve) || ve.Step != 3 || ve.For(tc.field) == "" {
					t.Fatalf("err = %v, want step 3 error on %s", err, tc.field)
				}
				if w := time.Since(start); w != 0 {
					t.Errorf("waited %v, want none", w)
				}
			})
		})
	}
}

func TestTestCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		ctx, cancel := context.WithCancel(context.Background())
		errc := make(chan error, 1)
		go func() { errc <- d.Test(ctx, sess, "db.example.com", "5432") }()
		time.Sleep(100 * time.Millisecond)
		cancel()
		if err := <-errc; !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		if d.Tested(sess, "db.example.com", "5432") {
			t.Error("a canceled test was remembered")
		}
	})
}

func TestDelayDeterministicAndVaried(t *testing.T) {
	delays := func(seed uint64) []time.Duration {
		var out []time.Duration
		synctest.Test(t, func(t *testing.T) {
			d := NewDesk(clock.System{}, seed)
			defer d.Close()
			for range 4 {
				start := time.Now()
				if err := d.Test(context.Background(), sess, "db.example.com", "5432"); err != nil {
					t.Fatalf("Test: %v", err)
				}
				out = append(out, time.Since(start))
			}
		})
		return out
	}
	a, b := delays(5), delays(5)
	if !slices.Equal(a, b) {
		t.Errorf("same seed: %v then %v", a, b)
	}
	if slices.Min(a) == slices.Max(a) {
		t.Errorf("one delay for every test: %v", a)
	}
	for _, w := range a {
		if w < time.Second || w > 3*time.Second {
			t.Errorf("delay %v outside 1s to 3s", w)
		}
	}
}

func TestCreate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()

		// Untested.
		if _, err := d.Create(sess, goodDraft()); !errors.Is(err, ErrNotTested) {
			t.Fatalf("untested: %v", err)
		}
		if err := d.Test(context.Background(), sess, "db.example.com", "5432"); err != nil {
			t.Fatal(err)
		}
		// A step 2 failure wins over everything after it, and is checked before the test.
		bad := goodDraft()
		bad.Theme = "neon"
		_, err := d.Create(sess, bad)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Step != 2 {
			t.Fatalf("bad step 2: %v", err)
		}
		// A different host:port is not the tested one.
		other := goodDraft()
		other.Port = "5433"
		if _, err := d.Create(sess, other); !errors.Is(err, ErrNotTested) {
			t.Errorf("other port: %v", err)
		}
		// Another session has not tested it.
		if _, err := d.Create(sess2, goodDraft()); !errors.Is(err, ErrNotTested) {
			t.Errorf("other session: %v", err)
		}
		// Validation before the tested check.
		bad = goodDraft()
		bad.Host, bad.Workspace = "", ""
		if _, err := d.Create(sess2, bad); !errors.As(err, &ve) || ve.Step != 1 {
			t.Errorf("bad 1 untested: %v", err)
		}

		d.SaveDraft(sess, 4, goodDraft())
		dr := goodDraft()
		dr.Workspace, dr.Email, dr.Host, dr.Port = "  Brook Labs ", " ada@example.com ", " db.example.com ", " 5432 "
		w, err := d.Create(sess, dr)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if w.Workspace != "Brook Labs" || w.Email != "ada@example.com" || !w.Created.Equal(time.Now()) {
			t.Errorf("workspace = %+v", w)
		}
		if got, step := d.Draft(sess); step != 1 || got != defaults() {
			t.Errorf("draft kept: %+v step %d", got, step)
		}
		snap := snapshotMap(t, d, sess)
		ws, _ := snap["workspaces"].([]any)
		if len(ws) != 1 {
			t.Errorf("workspaces = %v", snap["workspaces"])
		}
		if _, ok := snap["draft"]; ok {
			t.Error("snapshot still has a draft")
		}
	})
}

func TestDrafts(t *testing.T) {
	d := NewDesk(clock.System{}, 1)
	defer d.Close()
	if got, step := d.Draft(sess); step != 1 || got != defaults() {
		t.Fatalf("fresh draft = %+v step %d", got, step)
	}
	if def := defaults(); def.TimeZone != "UTC" || def.Theme != "system" || !def.Digest || def.Port != "5432" {
		t.Errorf("defaults = %+v", def)
	}
	dr := goodDraft()
	d.SaveDraft(sess, 3, dr)
	if got, step := d.Draft(sess); step != 3 || got != dr {
		t.Errorf("Draft = %+v step %d", got, step)
	}
	if got, step := d.Draft(sess2); step != 1 || got != defaults() {
		t.Errorf("other session = %+v step %d", got, step)
	}
	d.Reset(sess)
	if got, step := d.Draft(sess); step != 1 || got != defaults() {
		t.Errorf("after Reset = %+v step %d", got, step)
	}
}

func snapshotMap(t *testing.T, d *Desk, id session.ID) map[string]any {
	t.Helper()
	raw, err := json.Marshal(d.Snapshot(id))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		m := snapshotMap(t, d, sess)
		if _, ok := m["step"]; ok {
			t.Errorf("step without a draft: %v", m)
		}
		if _, ok := m["draft"]; ok {
			t.Errorf("draft without a draft: %v", m)
		}
		if tested, ok := m["tested"].([]any); !ok || len(tested) != 0 {
			t.Errorf("tested = %#v, want []", m["tested"])
		}
		if ws, ok := m["workspaces"].([]any); !ok || len(ws) != 0 {
			t.Errorf("workspaces = %#v, want []", m["workspaces"])
		}

		for _, h := range []string{"zeta.example.com", "alpha.example.com"} {
			if err := d.Test(context.Background(), sess, h, "5432"); err != nil {
				t.Fatal(err)
			}
		}
		d.SaveDraft(sess, 2, goodDraft())
		m = snapshotMap(t, d, sess)
		if m["step"] != float64(2) {
			t.Errorf("step = %v", m["step"])
		}
		if dr, _ := m["draft"].(map[string]any); dr["workspace"] != "Brook Labs" {
			t.Errorf("draft = %v", m["draft"])
		}
		want := []any{"alpha.example.com:5432", "zeta.example.com:5432"}
		if !slices.Equal(m["tested"].([]any), want) {
			t.Errorf("tested = %v, want sorted %v", m["tested"], want)
		}
	})
}

func TestReadsCreateNoState(t *testing.T) {
	d := NewDesk(clock.System{}, 1)
	defer d.Close()
	d.Tested(sess, "h", "1")
	d.Draft(sess)
	d.Snapshot(sess)
	var n int
	d.do(func(st *state) { n = len(st.sessions) })
	if n != 0 {
		t.Errorf("reads allocated %d sessions", n)
	}
}

func TestSnapshotAndDraftAreCopies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		if err := d.Test(context.Background(), sess, "db.example.com", "5432"); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Create(sess, goodDraft()); err != nil {
			t.Fatal(err)
		}
		d.SaveDraft(sess, 2, goodDraft())

		m := d.Snapshot(sess).(map[string]any)
		m["tested"].([]string)[0] = "mangled"
		m["workspaces"].([]Workspace)[0].Workspace = "mangled"
		dr := m["draft"].(Draft)
		dr.Workspace = "mangled"

		m2 := d.Snapshot(sess).(map[string]any)
		if m2["tested"].([]string)[0] != "db.example.com:5432" || m2["workspaces"].([]Workspace)[0].Workspace != "Brook Labs" || m2["draft"].(Draft).Workspace != "Brook Labs" {
			t.Errorf("snapshot shares state: %v", m2)
		}
	})
}

func TestWatchSignalsChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		ch, stop := d.Watch(sess)
		other, stopOther := d.Watch(sess2)
		defer stopOther()
		got := func(c <-chan struct{}) bool {
			synctest.Wait()
			select {
			case <-c:
				return true
			default:
				return false
			}
		}
		d.SaveDraft(sess, 2, goodDraft())
		if !got(ch) {
			t.Error("no notice for SaveDraft")
		}
		if err := d.Test(context.Background(), sess, "db.example.com", "5432"); err != nil {
			t.Fatal(err)
		}
		if !got(ch) {
			t.Error("no notice for Test")
		}
		if _, err := d.Create(sess, goodDraft()); err != nil {
			t.Fatal(err)
		}
		if !got(ch) {
			t.Error("no notice for Create")
		}
		d.Reset(sess)
		if !got(ch) {
			t.Error("no notice for Reset")
		}
		if got(other) {
			t.Error("another session's watcher was signaled")
		}
		stop()
		stop()
		if _, ok := <-ch; ok {
			t.Error("channel open after stop")
		}
	})
}

func TestAfterClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		ch, stop := d.Watch(sess)
		d.SaveDraft(sess, 3, goodDraft())
		d.Close()
		d.Close()
		for range ch { // a pending notice, then the close
		}
		stop()
		if err := d.Test(context.Background(), sess, "db.example.com", "5432"); !errors.Is(err, ErrClosed) {
			t.Errorf("Test after Close = %v", err)
		}
		if d.Tested(sess, "db.example.com", "5432") {
			t.Error("Tested after Close")
		}
		if got, step := d.Draft(sess); step != 1 || got != defaults() {
			t.Errorf("Draft after Close = %+v step %d", got, step)
		}
		d.SaveDraft(sess, 2, goodDraft())
		if _, err := d.Create(sess, goodDraft()); !errors.Is(err, ErrClosed) {
			t.Errorf("Create after Close = %v", err)
		}
		if s := d.Snapshot(sess); s != nil {
			t.Errorf("Snapshot after Close = %v", s)
		}
		d.Reset(sess)
		c2, stop2 := d.Watch(sess)
		if _, ok := <-c2; ok {
			t.Error("Watch after Close returned an open channel")
		}
		stop2()
	})
}

func TestCloseDuringTest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		errc := make(chan error, 1)
		go func() { errc <- d.Test(context.Background(), sess, "db.example.com", "5432") }()
		time.Sleep(100 * time.Millisecond)
		d.Close()
		closed := time.Now()
		if err := <-errc; !errors.Is(err, ErrClosed) {
			t.Errorf("err = %v, want ErrClosed", err)
		}
		if w := time.Since(closed); w != 0 {
			t.Errorf("Test returned %v after Close, want at once", w)
		}
	})
}

// TestStepThatRanReportsRan closes the desk from inside a step: the step ran,
// so do must say so.
func TestStepThatRanReportsRan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for range 200 {
			d := NewDesk(clock.System{}, 1)
			ran := d.do(func(*state) { d.closeOnce.Do(func() { close(d.quit) }) })
			d.Close()
			if !ran {
				t.Fatal("do reported closed for a step that ran")
			}
		}
	})
}
