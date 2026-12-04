package middleware

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// The gRPC tenant boundary is the cross-tenant rule for the call's permission.
func TestGRPCAssertCallerMayActOnTenant(t *testing.T) {
	svc := &JWTClaims{Service: "core"}
	withAction := func(p CrossTenantPolicy, tenantID int64) error {
		ctx := WithGRPCCallAuthorizer(caller(tenantID, nil, svc, p, false), GRPCCallAuthorizer{Action: "user:read"})
		return GRPCAssertCallerMayActOnTenant(ctx, ctA)
	}
	if err := withAction(recordingCrossTenantPolicy{root: ctRoot}, ctRoot); err != nil {
		t.Fatalf("root principal the policy allows: %v", err)
	}
	if err := withAction(nil, ctA); err != nil {
		t.Fatalf("own tenant: %v", err)
	}
	// A regular tenant naming another one gets the NotFound of a missing tenant
	// (no existence oracle, TST-013).
	if code := status.Code(withAction(recordingCrossTenantPolicy{root: ctRoot}, ctB)); code != codes.NotFound {
		t.Errorf("regular tenant on another: expected NotFound, got %v", code)
	}
	for name, err := range map[string]error{
		"policy denies the target": withAction(recordingCrossTenantPolicy{root: ctRoot, deny: apperror.NewForbidden("no")}, ctRoot),
		"no policy installed":      withAction(nil, ctRoot),
	} {
		if code := status.Code(err); code != codes.PermissionDenied {
			t.Errorf("%s: expected PermissionDenied, got %v (%v)", name, code, err)
		}
	}
}
