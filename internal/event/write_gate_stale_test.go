package event

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

type flakyListenerChecker struct {
	calls int
	errs  int // fail this many first calls
	has   bool
}

func (f *flakyListenerChecker) HasAnyActiveListener(context.Context, int64) (bool, error) {
	f.calls++
	if f.calls <= f.errs {
		return false, errors.New("db down")
	}
	return f.has, nil
}

// disabledKeysOnly satisfies TenantEventTypeRepository for the gate; only
// FindDisabledKeysByTenantID is called.
type disabledKeysOnly struct{ TenantEventTypeRepository }

func (disabledKeysOnly) FindDisabledKeysByTenantID(context.Context, int64) ([]string, error) {
	return nil, nil
}

// DAT-009: a DB error used to cache a guess for the tenant until a pub/sub
// message that might never come; with Redis there was no TTL at all.
func TestWriteGate_DoesNotCacheErrorsAndExpiresTenantState(t *testing.T) {
	checker := &flakyListenerChecker{errs: 1, has: false}
	wg := &WriteGate{
		activeTypes:         map[string]bool{"user.created": true},
		tenantDisabledKeys:  map[int64]map[string]bool{},
		tenantHasListener:   map[int64]bool{},
		tenantEventTypeRepo: disabledKeysOnly{},
		listenerChecker:     checker,
	}
	ctx := context.Background()

	assert.True(t, wg.ShouldEmit(ctx, "user.created", 1), "unknown state emits")
	assert.False(t, wg.ShouldEmit(ctx, "user.created", 1), "the error was cached instead of re-checked")

	// A listener is added; the periodic reset lets the next check see it.
	checker.has = true
	wg.resetTenantState()
	assert.True(t, wg.ShouldEmit(ctx, "user.created", 1))
}
