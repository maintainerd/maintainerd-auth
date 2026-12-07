package middleware

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

// ECO-037: GRPCMayPerform answers from the installed authorizer, and no
// authorizer means no.
func TestGRPCMayPerform(t *testing.T) {
	assert.False(t, GRPCMayPerform(context.Background(), "api:read", "mrn:auth:acme::api/x"))
	assert.False(t, GRPCMayPerform(WithGRPCCallAuthorizer(context.Background(), GRPCCallAuthorizer{Action: "api:create"}), "api:read", "x"),
		"an authorizer without ActionOn answers no")
	ctx := WithGRPCCallAuthorizer(context.Background(), GRPCCallAuthorizer{ActionOn: func(_ context.Context, action, _ string) error {
		if action == "api:read" {
			return nil
		}
		return errors.New("denied")
	}})
	assert.True(t, GRPCMayPerform(ctx, "api:read", "x"))
	assert.False(t, GRPCMayPerform(ctx, "api:delete", "x"))
}
