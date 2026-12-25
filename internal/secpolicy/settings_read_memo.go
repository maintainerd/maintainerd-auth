package secpolicy

import (
	"context"
	"sync"
)

// settingsReadMemoKey marks a context whose FindByTenantID reads are memoized.
type settingsReadMemoKey struct{}

// settingsReadMemo holds the security_settings rows one operation has read, by
// tenant. A nil entry is a tenant with no row yet.
type settingsReadMemo struct {
	mu   sync.Mutex
	rows map[int64]*SecuritySetting
}

// WithSettingsReadMemo returns ctx with a memo for FindByTenantID: the first
// read of a tenant's settings goes to the database, later reads through the
// same ctx reuse it. One token grant or sign-in loads the same policy row up
// to six times (session, token, lockout, threat, password policy...): six
// round trips of thirty on a refresh grant, which at 50 concurrent refresh
// chains are what the scale run queued on (TST-030).
//
// Only for read-only operations: an operation that changes the settings must
// not run under it, or it reads its own stale copy. The memo lives as long as
// ctx, one request, so a settings change applies from the next request, as it
// did before. Calling it on a ctx that already has one keeps that one.
func WithSettingsReadMemo(ctx context.Context) context.Context {
	if _, ok := ctx.Value(settingsReadMemoKey{}).(*settingsReadMemo); ok {
		return ctx
	}
	return context.WithValue(ctx, settingsReadMemoKey{}, &settingsReadMemo{rows: map[int64]*SecuritySetting{}})
}

// memoizedSettings returns the memo's copy of the tenant's row and whether it
// had one. The copy keeps a caller that edits the struct from editing the memo.
func memoizedSettings(ctx context.Context, tenantID int64) (*SecuritySetting, bool) {
	m, ok := ctx.Value(settingsReadMemoKey{}).(*settingsReadMemo)
	if !ok {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ss, ok := m.rows[tenantID]
	if !ok || ss == nil {
		return nil, ok
	}
	cp := *ss
	return &cp, true
}

// rememberSettings stores a successful read (ss nil: no row) in ctx's memo, if any.
func rememberSettings(ctx context.Context, tenantID int64, ss *SecuritySetting) {
	m, ok := ctx.Value(settingsReadMemoKey{}).(*settingsReadMemo)
	if !ok {
		return
	}
	var cp *SecuritySetting
	if ss != nil {
		c := *ss
		cp = &c
	}
	m.mu.Lock()
	m.rows[tenantID] = cp
	m.mu.Unlock()
}
