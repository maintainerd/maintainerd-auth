package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-016: two refreshes racing on one token both passed the read check, and
// the loser's UPDATE ... WHERE is_revoked = false hit 0 rows without an error,
// so both minted a successor in the same family.

func TestRefreshTokenRepository_RevokeByID_AlreadyRevokedIsConflict(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	err := NewOAuthRefreshTokenRepository(db).RevokeByID(context.Background(), 1)
	var conflict *apperror.ConflictError
	require.ErrorAs(t, err, &conflict)
}

func TestExchangeRefreshToken_LostRotationRaceIsInvalidGrant(t *testing.T) {
	initTestJWTKeysService(t)
	db, mock := newMockDB(t)
	expectClientLookup(mock, mockClientRows())
	mock.ExpectBegin()
	mock.ExpectRollback()
	var created bool
	svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{},
		&mockOAuthRefreshTokenRepo{
			findByTokenHashFn: func(string) (*OAuthRefreshToken, error) {
				return &OAuthRefreshToken{OAuthRefreshTokenID: 1, FamilyID: uuid.New(), ClientID: 10, UserID: 1, TenantID: 1,
					Scope: parseScopeFields("openid offline_access"), ExpiresAt: time.Now().Add(time.Hour)}, nil
			},
			revokeByIDFn: func(int64) error { return apperror.NewConflict("refresh token already rotated") },
			createFn: func(e *OAuthRefreshToken) (*OAuthRefreshToken, error) {
				created = true
				return e, nil
			},
		},
		&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) { return &User{UserID: 1, UserUUID: uuid.New()}, nil }},
		reachableIdentity(), &mockAuthEventService{})

	_, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{GrantType: "refresh_token", RefreshToken: "raw"}, OAuthClientCredentials{ClientID: "my-client"})
	require.NotNil(t, oerr)
	assert.Equal(t, "invalid_grant", oerr.Code)
	assert.False(t, created, "the losing request must not mint a successor")
}
