// Package tenancy carries the one tenant a request reads and writes (R1 in
// tickets/13-multi-tenancy/TARGET-MODEL.md). It is written once per request,
// where the transport establishes the principal, and every handler and
// service reads it from here instead of resolving a tenant on its own.
package tenancy

import (
	"context"

	"github.com/google/uuid"
)

// Scope is the tenant whose data a request reads and writes.
type Scope struct {
	TenantID   int64
	TenantUUID uuid.UUID
	// Status is the tenant's lifecycle status when the scope was written.
	Status string
	// ActorTenant is the caller's own tenant. It differs from TenantID only on
	// a cross-tenant call, which only the cross-tenant authorizer (R2) grants.
	ActorTenant int64
	// CrossTenant is true when the root-tenant authorizer granted the call on
	// another tenant.
	CrossTenant bool
}

type scopeKey struct{}

// With stores s as the request's scope. A nil s clears any earlier one, so a
// layer that drops the principal also drops its tenant.
func With(ctx context.Context, s *Scope) context.Context {
	return context.WithValue(ctx, scopeKey{}, s)
}

// FromContext returns the request's scope, or nil when no principal or tenant
// was established. Callers must treat nil as unauthenticated.
func FromContext(ctx context.Context) *Scope {
	s, _ := ctx.Value(scopeKey{}).(*Scope)
	return s
}
