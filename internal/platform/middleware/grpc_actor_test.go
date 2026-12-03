package middleware

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGRPCAssertCallerMayActOnTenant(t *testing.T) {
	const system, a, b int64 = 1, 10, 20
	sys := func(context.Context) (int64, error) { return system, nil }
	ctxFor := func(tenantID int64) context.Context {
		return ContextWithJWTClaims(context.Background(), &JWTClaims{TenantID: tenantID})
	}
	cases := []struct {
		name   string
		ctx    context.Context
		target int64
		sys    func(context.Context) (int64, error)
		ok     bool
	}{
		{"no claims", context.Background(), a, sys, false},
		{"token without tenant", ctxFor(0), a, sys, false},
		{"own tenant", ctxFor(a), a, nil, true},
		{"other tenant", ctxFor(b), a, sys, false},
		{"system tenant acts on another", ctxFor(system), a, sys, true},
		{"cross-tenant without a system lookup", ctxFor(system), a, nil, false},
		{"system lookup fails", ctxFor(system), a, func(context.Context) (int64, error) { return 0, errors.New("db") }, false},
		{"no system tenant", ctxFor(system), a, func(context.Context) (int64, error) { return 0, nil }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := GRPCAssertCallerMayActOnTenant(tc.ctx, tc.target, tc.sys)
			if tc.ok {
				if err != nil {
					t.Fatalf("expected allowed, got %v", err)
				}
				return
			}
			if code := status.Code(err); code != codes.PermissionDenied {
				t.Fatalf("expected PermissionDenied, got %v (%v)", code, err)
			}
		})
	}
}
