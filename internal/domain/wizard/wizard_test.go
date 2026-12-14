package wizard

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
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

// saveDraft keeps dr as sess's draft, at step, through MergeStep and SetStep.
func saveDraft(t *testing.T, d *Desk, id session.ID, step int, dr Draft) {
	t.Helper()
	for n := 1; n < Steps; n++ {
		if _, _, err := d.MergeStep(id, n, dr); err != nil {
			t.Fatalf("MergeStep(%d): %v", n, err)
		}
	}
	if err := d.SetStep(id, step); err != nil {
		t.Fatalf("SetStep(%d): %v", step, err)
	}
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
		{"workspace forty", 1, func(d *Draft) { d.Workspace = strings.Repeat("é", 40) }, nil},
		{"workspace forty-one", 1, func(d *Draft) { d.Workspace = strings.Repeat("é", 41) }, []FieldError{{"workspace", wsRule}}},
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
		{"no such host in capitals", "db.INVALID", "5432", "Could not reach db.INVALID:5432: no such host.", false},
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
				if got, want := nextDelay(t, d), firstDelay(t, 1); got != want {
					t.Errorf("the next test waited %v, want the seed's first delay %v: a delay was drawn", got, want)
				}
			})
		})
	}
}

// nextDelay returns how long a good Test on d waits.
func nextDelay(t *testing.T, d *Desk) time.Duration {
	t.Helper()
	start := time.Now()
	if err := d.Test(context.Background(), sess2, "db.example.com", "5432"); err != nil {
		t.Fatalf("Test: %v", err)
	}
	return time.Since(start)
}

// firstDelay returns the first delay a desk seeded with seed draws. It must
// run inside a synctest bubble.
func firstDelay(t *testing.T, seed uint64) time.Duration {
	t.Helper()
	d := NewDesk(clock.System{}, seed)
	defer d.Close()
	return nextDelay(t, d)
}

// TestTestWithFinishedContext tests with a context that is done already: it
// answers the context's error, remembers nothing and draws no delay.
func TestTestWithFinishedContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := d.Test(ctx, sess, "db.example.com", "5432"); !errors.Is(err, context.Canceled) {
			t.Errorf("Test = %v, want context.Canceled", err)
		}
		if d.Tested(sess, "db.example.com", "5432") {
			t.Error("a test with a finished context was remembered")
		}
		if got, want := nextDelay(t, d), firstDelay(t, 1); got != want {
			t.Errorf("the next test waited %v, want the seed's first delay %v: a delay was drawn", got, want)
		}
	})
}

// TestTestedFoldsHostAndPort remembers a test by the host in lower case and
// the port's number, however either was typed.
func TestTestedFoldsHostAndPort(t *testing.T) {
	tests := []struct {
		name               string
		testHost, testPort string
		askHost, askPort   string
	}{
		{"asked in capitals", "db.example.com", "5432", "DB.example.com", "5432"},
		{"tested in capitals", "DB.Example.COM", "5432", "db.example.com", "5432"},
		{"asked with a leading zero", "db.example.com", "5432", "db.example.com", "05432"},
		{"tested with a leading zero", "db.example.com", "05432", "db.example.com", "5432"},
		{"both", "db.example.com", "5432", "DB.example.com", "05432"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := NewDesk(clock.System{}, 1)
				defer d.Close()
				if err := d.Test(context.Background(), sess, tc.testHost, tc.testPort); err != nil {
					t.Fatal(err)
				}
				if !d.Tested(sess, tc.askHost, tc.askPort) {
					t.Errorf("Tested(%q, %q) = false after Test(%q, %q)", tc.askHost, tc.askPort, tc.testHost, tc.testPort)
				}
				dr := goodDraft()
				dr.Host, dr.Port = tc.askHost, tc.askPort
				if _, err := d.Create(sess, dr); err != nil {
					t.Errorf("Create with %q:%q = %v", tc.askHost, tc.askPort, err)
				}
				if d.Tested(sess, "db.example.com", "5433") {
					t.Error("another port counts as tested")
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

		saveDraft(t, d, sess, 4, goodDraft())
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
	synctest.Test(t, func(t *testing.T) {
		testDrafts(t)
	})
}

func testDrafts(t *testing.T) {
	d := NewDesk(clock.System{}, 1)
	defer d.Close()
	if got, step := d.Draft(sess); step != 1 || got != defaults() {
		t.Fatalf("fresh draft = %+v step %d", got, step)
	}
	if def := defaults(); def.TimeZone != "UTC" || def.Theme != "system" || !def.Digest || def.Port != "5432" {
		t.Errorf("defaults = %+v", def)
	}
	dr := goodDraft()
	saveDraft(t, d, sess, 3, dr)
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
		saveDraft(t, d, sess, 2, goodDraft())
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
		saveDraft(t, d, sess, 2, goodDraft())

		m := d.Snapshot(sess).(map[string]any)
		m["tested"].([]string)[0] = "mangled"
		m["workspaces"].([]Workspace)[0].Workspace = "mangled"
		if reflect.TypeOf(m["draft"]).Kind() == reflect.Pointer {
			t.Fatalf("Snapshot's draft is a %T, which points into the desk", m["draft"])
		}
		dr := m["draft"].(Draft)
		dr.Workspace = "mangled"
		got, _ := d.Draft(sess)
		got.Workspace = "mangled"

		m2 := d.Snapshot(sess).(map[string]any)
		if m2["tested"].([]string)[0] != "db.example.com:5432" || m2["workspaces"].([]Workspace)[0].Workspace != "Brook Labs" || m2["draft"].(Draft).Workspace != "Brook Labs" {
			t.Errorf("snapshot shares state: %v", m2)
		}
		if again, _ := d.Draft(sess); again.Workspace != "Brook Labs" {
			t.Errorf("Draft shares state: %+v", again)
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
		saveDraft(t, d, sess, 2, goodDraft())
		if !got(ch) {
			t.Error("no notice for MergeStep")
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
		saveDraft(t, d, sess, 3, goodDraft())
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
		if _, _, err := d.MergeStep(sess, 1, goodDraft()); !errors.Is(err, ErrClosed) {
			t.Errorf("MergeStep after Close = %v", err)
		}
		if err := d.SetStep(sess, 2); !errors.Is(err, ErrClosed) {
			t.Errorf("SetStep after Close = %v", err)
		}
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

// TestMergeStep covers two tabs of one session that merge different steps
// from the same starting draft: both steps' fields are kept.
func TestMergeStep(t *testing.T) {
	account := Draft{Workspace: "Brook Labs", Email: "ada@example.com"}
	connection := Draft{Host: "db.example.com", Port: "6543"}
	prefs := Draft{TimeZone: "Asia/Tokyo", Theme: "light", Digest: false}
	// Fields of other steps ride along in the argument and are ignored.
	noise := func(d Draft, keep string) Draft {
		d.Workspace, d.Host = d.Workspace+keep, d.Host+keep
		return d
	}
	tests := []struct {
		name  string
		steps []int // merged in order, each with its own tab's fields
		want  Draft
	}{
		{"steps 1 and 3", []int{1, 3}, Draft{Workspace: "Brook Labs", Email: "ada@example.com", TimeZone: "UTC", Theme: "system", Digest: true, Host: "db.example.com", Port: "6543"}},
		{"steps 3 and 1", []int{3, 1}, Draft{Workspace: "Brook Labs", Email: "ada@example.com", TimeZone: "UTC", Theme: "system", Digest: true, Host: "db.example.com", Port: "6543"}},
		{"steps 1, 2 and 3", []int{1, 2, 3}, goodWith(account, prefs, connection)},
		{"step 4 copies nothing", []int{4}, defaults()},
		{"step 0 copies nothing", []int{0}, defaults()},
		{"step 2 unticked", []int{2}, Draft{TimeZone: "Asia/Tokyo", Theme: "light", Digest: false, Port: "5432"}},
	}
	all := map[int]Draft{1: account, 2: prefs, 3: connection, 4: noise(account, "x"), 0: noise(connection, "y")}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := NewDesk(clock.System{}, 1)
				defer d.Close()
				var got Draft
				for _, step := range tc.steps {
					var n int
					var err error
					if got, n, err = d.MergeStep(sess, step, all[step]); err != nil || n != 1 {
						t.Fatalf("MergeStep(%d) = step %d, %v; want step 1, nil", step, n, err)
					}
				}
				if got != tc.want {
					t.Errorf("merged draft = %+v, want %+v", got, tc.want)
				}
				if kept, _ := d.Draft(sess); kept != tc.want {
					t.Errorf("kept draft = %+v, want %+v", kept, tc.want)
				}
			})
		})
	}
}

// goodWith returns the defaults with the fields of each given draft's own
// step merged in: account (1), preferences (2) and connection (3).
func goodWith(account, prefs, connection Draft) Draft {
	d := defaults()
	d.Workspace, d.Email = account.Workspace, account.Email
	d.TimeZone, d.Theme, d.Digest = prefs.TimeZone, prefs.Theme, prefs.Digest
	d.Host, d.Port = connection.Host, connection.Port
	return d
}

// TestMergeStepKeepsStep checks that MergeStep reports the step SetStep made
// current, and leaves it alone.
func TestMergeStepKeepsStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		defer d.Close()
		if err := d.SetStep(sess, 3); err != nil {
			t.Fatal(err)
		}
		if _, n, err := d.MergeStep(sess, 1, goodDraft()); n != 3 || err != nil {
			t.Errorf("MergeStep = step %d, %v; want step 3, nil", n, err)
		}
		if dr, n := d.Draft(sess); n != 3 || dr.Workspace != "Brook Labs" || dr.Host != "" {
			t.Errorf("Draft = %+v step %d", dr, n)
		}
		if dr, n := d.Draft(sess2); n != 1 || dr != defaults() {
			t.Errorf("other session = %+v step %d", dr, n)
		}
	})
}

// TestStepCallsAfterClose checks that MergeStep and SetStep fail with
// ErrClosed once the desk is closed.
func TestStepCallsAfterClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDesk(clock.System{}, 1)
		d.Close()
		if dr, n, err := d.MergeStep(sess, 1, goodDraft()); !errors.Is(err, ErrClosed) || n != 0 || dr != (Draft{}) {
			t.Errorf("MergeStep after Close = %+v, %d, %v; want zero values and ErrClosed", dr, n, err)
		}
		if err := d.SetStep(sess, 2); !errors.Is(err, ErrClosed) {
			t.Errorf("SetStep after Close = %v, want ErrClosed", err)
		}
	})
}

func TestHasTestedAfterClose(t *testing.T) {
	d := NewDesk(clock.System{}, 1)
	if ok, err := d.HasTested(sess, "h", "1"); ok || err != nil {
		t.Errorf("HasTested on an open desk = %t, %v, want false, nil", ok, err)
	}
	d.Close()
	if ok, err := d.HasTested(sess, "h", "1"); ok || !errors.Is(err, ErrClosed) {
		t.Errorf("HasTested after Close = %t, %v, want false, ErrClosed", ok, err)
	}
}
