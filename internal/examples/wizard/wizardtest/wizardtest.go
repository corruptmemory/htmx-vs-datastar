// Package wizardtest holds what the tests of the wizard example's three
// columns share: a request context whose client leaves while the desk waits,
// and a helper that keeps a draft on the desk.
package wizardtest

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/domain/wizard"
	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// GoneAfterWait is a context whose client leaves once the desk has waited on
// it: Err reports nil until Done has been called, and the request canceled
// after. A desk that checks Err before it waits sees a live request.
type GoneAfterWait struct {
	context.Context
	waited *atomic.Bool
}

// NewGoneAfterWait returns a [GoneAfterWait] over ctx.
func NewGoneAfterWait(ctx context.Context) GoneAfterWait {
	return GoneAfterWait{ctx, new(atomic.Bool)}
}

// Done records that the desk waited on the context. It returns a nil channel,
// which never closes.
func (c GoneAfterWait) Done() <-chan struct{} { c.waited.Store(true); return nil }

// Err returns nil until Done has been called and [context.Canceled] after.
func (c GoneAfterWait) Err() error {
	if c.waited.Load() {
		return context.Canceled
	}
	return nil
}

// SaveDraft keeps draft for sess at step on desk, through the desk's
// MergeStep and SetStep, and fails the test when either does.
func SaveDraft(t *testing.T, desk *wizard.Desk, sess session.ID, step int, draft wizard.Draft) {
	t.Helper()
	for n := 1; n < wizard.Steps; n++ {
		if _, _, err := desk.MergeStep(sess, n, draft); err != nil {
			t.Fatalf("MergeStep(%d): %v", n, err)
		}
	}
	if err := desk.SetStep(sess, step); err != nil {
		t.Fatalf("SetStep(%d): %v", step, err)
	}
}
