package oauth

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ARC-022: every user access token carries tenant_id, whatever the tenant's
// additional-claims policy says. It used to appear only when the policy listed it.
func TestGenerateTokens_AlwaysStampsTenant(t *testing.T) {
	initTestJWTKeysService(t)
	tenantUUID := uuid.New()
	shared.SetTenantRefResolver(staticTenantRef{id: 7, id2uuid: tenantUUID})
	t.Cleanup(func() { shared.SetTenantRefResolver(nil) })

	client := &Client{ClientID: 10, TenantID: 7, Identifier: ptr.Ptr("my-client")}
	user := &User{UserID: 1, UserUUID: uuid.New(), Email: "a@b.com"}

	res, oerr := issueSessionlessUserTokens(context.Background(), nil, nil, nil, jwt.Minter{}, "sub-1", user, client, "profile",
		&sessionlessGrant{SubjectType: subjectTypeDevice}, "")
	require.Nil(t, oerr)
	claims, err := jwt.ValidateToken(res.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, tenantUUID.String(), claims["tenant_id"])
}
