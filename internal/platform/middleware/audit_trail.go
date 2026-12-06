package middleware

import (
	"context"
	"sync"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
)

// AuditTrail is a request-scoped note the management-audit backstop reads after
// the handler returns (PLT-013): the principal the auth middleware resolved
// (the backstop sits outside it and cannot see the inner context), and whether
// the handler already wrote its own audit row.
type AuditTrail struct {
	mu      sync.Mutex
	auth    *authctx.AuthContext
	written bool
	target  int64
	caller  *AuditCaller
}

// AuditCaller names a caller that has no user actor (a gRPC service principal
// or a setup-window peer), so a service's own audit row still says who called.
type AuditCaller struct {
	Transport string `json:"transport"`
	Method    string `json:"method"`
	Principal string `json:"principal"`
}

type auditTrailKey struct{}

// WithAuditTrail attaches a fresh AuditTrail to ctx.
func WithAuditTrail(ctx context.Context) (context.Context, *AuditTrail) {
	t := &AuditTrail{}
	return context.WithValue(ctx, auditTrailKey{}, t), t
}

// AuditTrailFromContext returns the request's AuditTrail, or nil.
func AuditTrailFromContext(ctx context.Context) *AuditTrail {
	t, _ := ctx.Value(auditTrailKey{}).(*AuditTrail)
	return t
}

// SetAuth records the principal the auth middleware resolved.
func (t *AuditTrail) SetAuth(auth *authctx.AuthContext) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.auth = auth
	t.mu.Unlock()
}

// Auth returns the principal resolved for the request, or nil.
func (t *AuditTrail) Auth() *authctx.AuthContext {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.auth
}

// MarkWritten records that a management audit row was written for the request.
func (t *AuditTrail) MarkWritten() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.written = true
	t.mu.Unlock()
}

// Written reports whether a management audit row was written for the request.
func (t *AuditTrail) Written() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.written
}

// SetTarget records the tenant a cross-tenant call was granted on, so an audit
// writer outside the handler logs the action there too (MTN-013).
func (t *AuditTrail) SetTarget(tenantID int64) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.target = tenantID
	t.mu.Unlock()
}

// Target returns the tenant a cross-tenant call was granted on, or 0.
func (t *AuditTrail) Target() int64 {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.target
}

// SetCaller records the non-user caller of the request.
func (t *AuditTrail) SetCaller(c AuditCaller) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.caller = &c
	t.mu.Unlock()
}

// Caller returns the non-user caller of the request, or nil.
func (t *AuditTrail) Caller() *AuditCaller {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caller
}
