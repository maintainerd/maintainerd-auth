package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-035: two parallel approvals of one consent challenge both minted a code
// (the delete never checked it removed a row), and a client disabled during
// the consent window still got one.

// consentClientRepo answers HandleConsent's client re-check with an active client.
func consentClientRepo() *mockClientRepo {
	return &mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClient(), nil }}
}

func TestConsentChallengeRepository_DeleteIsAClaim(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("DELETE").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	err := NewOAuthConsentChallengeRepository(db).DeleteChallengeByUUID(context.Background(), uuid.New())
	require.ErrorIs(t, err, ErrAlreadyConsumed)
}

func TestHandleConsent_ClaimsTheChallengeAndRechecksTheClient(t *testing.T) {
	challengeID := uuid.New()
	challenge := func() (*OAuthConsentChallenge, error) {
		return &OAuthConsentChallenge{OAuthConsentChallengeUUID: challengeID, ClientID: 10, UserID: 1, TenantID: 1,
			RedirectURI: "https://example.com/callback", Scope: parseScopeFields("openid"), ExpiresAt: time.Now().Add(time.Minute)}, nil
	}
	approve := OAuthConsentDecisionDTO{ChallengeID: challengeID.String(), Approved: true}

	t.Run("an already claimed challenge mints no code", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		var codes int
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return activeClient(), nil }},
			&mockClientURIRepo{},
			&mockOAuthAuthCodeRepo{createFn: func(c *OAuthAuthorizationCode) (*OAuthAuthorizationCode, error) { codes++; return c, nil }},
			&mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{
				findChallengeByUUIDFn:   func(uuid.UUID) (*OAuthConsentChallenge, error) { return challenge() },
				deleteChallengeByUUIDFn: func(uuid.UUID) error { return ErrAlreadyConsumed },
			},
			&mockAuthEventService{})

		_, oerr := svc.HandleConsent(context.Background(), approve, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Zero(t, codes)
	})

	t.Run("a client disabled during consent gets no code", func(t *testing.T) {
		db, _ := newMockDB(t)
		disabled := activeClient()
		disabled.Status = shared.StatusInactive
		svc := newOAuthAuthorizeSvc(db,
			&mockClientRepo{findByIDFn: func(any, ...string) (*Client, error) { return disabled, nil }},
			&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{},
			&mockOAuthConsentChallRepo{findChallengeByUUIDFn: func(uuid.UUID) (*OAuthConsentChallenge, error) { return challenge() }},
			&mockAuthEventService{})

		_, oerr := svc.HandleConsent(context.Background(), approve, 1)
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
	})
}
