package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// ECO-037: the colliding API's id reaches only a caller allowed api:read on it.
func TestWithReadableExistingID(t *testing.T) {
	scope := &tenantScope{TenantID: 1, Name: "maintainerd"}
	conflict := &apperror.ConflictError{Reason: "storage-api api already exists", ExistingID: "0190aaaa-0000-7000-8000-000000000001"}
	var asked []string
	authorizer := func(allow bool) context.Context {
		return middleware.WithGRPCCallAuthorizer(context.Background(), middleware.GRPCCallAuthorizer{
			Action: "api:create",
			ActionOn: func(_ context.Context, action, res string) error {
				asked = append(asked, action+" "+res)
				if allow {
					return nil
				}
				return errors.New("denied")
			},
		})
	}

	var got *apperror.ConflictError
	assert.ErrorAs(t, withReadableExistingID(authorizer(true), scope, conflict), &got)
	assert.Equal(t, conflict.ExistingID, got.ExistingID)
	assert.Equal(t, "api:read mrn:auth:maintainerd::api/"+conflict.ExistingID, asked[0])

	assert.ErrorAs(t, withReadableExistingID(authorizer(false), scope, conflict), &got)
	assert.Empty(t, got.ExistingID, "no api:read, no id")
	assert.Equal(t, conflict.Reason, got.Reason)

	plain := apperror.NewConflict("an api with this identifier already exists")
	assert.Same(t, error(plain), withReadableExistingID(authorizer(true), scope, plain))
	other := apperror.NewNotFound("service")
	assert.Same(t, error(other), withReadableExistingID(authorizer(true), scope, other))
}
