package oauth

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-027: a consent-requiring (third-party) client got every permission the
// user holds on the API, although the user consented only to its scopes.
func TestGenerateTokens_ConsentClientGetsOnlyConsentedPermissions(t *testing.T) {
	initTestJWTKeysService(t)
	db, mock := newMockDB(t)
	mock.ExpectQuery(`SELECT DISTINCT permissions\.name FROM "permissions"`).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("core:project:read").AddRow("core:tenant:delete"))
	svc := &oauthTokenService{minter: jwt.Minter{}, db: db}
	client := &Client{ClientID: 10, TenantID: 1, Identifier: ptr.Ptr("third-party"), RequireConsent: true}

	res, oerr := svc.generateTokens(context.Background(), "sub", &User{UserID: 42, UserUUID: uuid.New()}, client,
		"openid core:project:read", nil, "", false, nil, "https://core.example.com", nil)
	require.Nil(t, oerr)
	claims, err := jwt.ValidateToken(res.AccessToken)
	require.NoError(t, err)
	assert.ElementsMatch(t, []any{"core:project:read"}, claims["permissions"])
}
