package idp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func TestFederationService_ExchangeExternalToken_ErrorPaths(t *testing.T) {
	req := FederationTokenRequestDTO{
		ProviderIdentifier: "idp-1",
		ExternalToken:      "tok",
		ClientID:           "app",
	}

	t.Run("provider not found", func(t *testing.T) {
		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return nil, nil },
		}
		svc := &federationService{idpRepo: idpRepo}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("provider not active", func(t *testing.T) {
		idp := activeOIDCProvider("idp-1")
		idp.Status = "inactive"
		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}
		svc := &federationService{idpRepo: idpRepo}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not active")
	})

	t.Run("invalid OIDC config (bad JSON)", func(t *testing.T) {
		idp := activeOIDCProvider("idp-1")
		setIDPConfigJSON(idp, datatypes.JSON(json.RawMessage(`not-json`)))
		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}
		svc := &federationService{idpRepo: idpRepo}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not configured for OIDC")
	})

	t.Run("empty issuer", func(t *testing.T) {
		idp := activeOIDCProvider("idp-1")
		setIDPConfigJSON(idp, datatypes.JSON(json.RawMessage(`{}`)))
		idpRepo := &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}
		svc := &federationService{idpRepo: idpRepo}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not configured for OIDC")
	})
}

func TestFederationService_ExchangeExternalToken_Branches(t *testing.T) {
	req := FederationTokenRequestDTO{ProviderIdentifier: "idp-1", ExternalToken: "tok", ClientID: "app"}

	t.Run("OIDC validation error", func(t *testing.T) {
		orig := idpValidateOIDCToken
		idpValidateOIDCToken = func(*federationService, context.Context, string, string, string) (map[string]interface{}, error) {
			return nil, errors.New("bad token")
		}
		t.Cleanup(func() { idpValidateOIDCToken = orig })

		idp := activeOIDCProvider("idp-1")
		svc := &federationService{idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}}

		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "external token validation failed")
	})

	t.Run("missing sub claim", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"email": "user@example.com"})
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{samlStore: newFakeSAMLStore(), idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}}

		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing 'sub'")
	})

	t.Run("JIT disabled for unknown identity", func(t *testing.T) {
		// No email in the token → no collision path, so provisionUser reaches its
		// JIT gate and refuses the unknown identity. (JIT is now enforced ONCE
		// inside provisionUser — collision first, then JIT — so the client must
		// resolve before that gate is reached; hence the clientRepo stub.)
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		idp := activeOIDCProvider("idp-1")
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			userRepo:         &mockUserRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) {
					return federationClient(), nil
				},
			},
		}

		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "JIT provisioning is disabled")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success with JIT provisioned user", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{
			"sub":            "external-sub",
			"email":          "user@example.com",
			"email_verified": true,
			"name":           "User Name",
		})
		stubFederationTokenHooks(t)
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		idp := activeOIDCProvider("idp-1")
		setIDPConfigJSON(idp, jitOIDCConfigJSON())
		createdUser := &User{UserID: 10, UserUUID: uuid.New(), Email: "user@example.com", IsEmailVerified: true}
		var logged bool
		svc := &federationService{
			minter:    testMinter,
			db:        gdb,
			samlStore: newFakeSAMLStore(),
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn:     func(string) (*IdentityProvider, error) { return idp, nil },
				findSystemByTenantIDFn: systemIDPStub,
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByUserIDAndIDPIDFn: func(userID int64, idpID int64) (*UserIdentity, error) {
					return &UserIdentity{UserID: userID, Provider: shared.ProviderMaintainerd, Sub: "internal-sub"}, nil
				},
			},
			userRepo: &mockUserRepo{
				createFn: func(user *User) (*User, error) {
					assert.Equal(t, "user@example.com", user.Email)
					return createdUser, nil
				},
			},
			roleRepo: &mockRoleRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(clientID, provider string) (*Client, error) {
					assert.Equal(t, "app", clientID)
					assert.Equal(t, "idp-1", provider)
					return federationClient(), nil
				},
			},
			authEventService: &mockAuthEventService{
				logFn: func(context.Context, authevent.AuthEventInput) { logged = true },
			},
		}

		resp, err := svc.ExchangeExternalToken(context.Background(), req)
		require.NoError(t, err)
		assert.Equal(t, "access-token", resp.AccessToken)
		// IDP-015: an upstream ID token is not traded for a refresh credential.
		assert.Empty(t, resp.RefreshToken)
		assert.True(t, logged)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// Inverted: this used to assert that a client NOT connected to the requesting
	// provider was still accepted if it was connected to the tenant's default
	// one. That defeats the client↔provider connection model, and once the client
	// lookup began rejecting disabled connections it became the way to route
	// around a connection an admin had just disabled. It must now be refused.
	t.Run("client not connected to the requesting provider is refused", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		stubFederationTokenHooks(t)
		gdb, mock := newMockGormDB(t)
		// Client resolution happens inside the provisioning transaction, so the
		// refusal must roll it back — no user is left behind.
		mock.ExpectBegin()
		mock.ExpectRollback()

		idp := activeOIDCProvider("idp-1")
		setIDPConfigJSON(idp, jitOIDCConfigJSON())
		svc := &federationService{
			minter:    testMinter,
			db:        gdb,
			samlStore: newFakeSAMLStore(),
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn:     func(string) (*IdentityProvider, error) { return idp, nil },
				findSystemByTenantIDFn: systemIDPStub,
				findDefaultByTenantIDFn: func(int64) (*IdentityProvider, error) {
					return &IdentityProvider{Identifier: "default-idp"}, nil
				},
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByUserIDAndIDPIDFn: func(userID int64, idpID int64) (*UserIdentity, error) {
					return &UserIdentity{UserID: userID, Sub: "internal-sub"}, nil
				},
			},
			userRepo: &mockUserRepo{
				createFn: func(user *User) (*User, error) {
					user.UserID = 11
					user.UserUUID = uuid.New()
					return user, nil
				},
			},
			roleRepo: &mockRoleRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_ string, provider string) (*Client, error) {
					if provider == "default-idp" {
						return federationClient(), nil
					}
					return nil, nil
				},
			},
			authEventService: &mockAuthEventService{},
		}

		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "client not found for this provider")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("identity lookup error", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByIDPAndSubFn: func(int64, int64, string) (*UserIdentity, error) {
					return nil, errors.New("identity lookup error")
				},
			},
			userRepo: &mockUserRepo{},
		}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "identity lookup failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("existing identity user missing", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByIDPAndSubFn: func(int64, int64, string) (*UserIdentity, error) {
					return &UserIdentity{UserID: 10, Provider: "google", Sub: "external-sub"}, nil
				},
			},
			userRepo: &mockUserRepo{
				findByIDFn: func(any, ...string) (*User, error) { return nil, nil },
			},
		}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("default identity lookup error", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn:     func(string) (*IdentityProvider, error) { return idp, nil },
				findSystemByTenantIDFn: systemIDPStub,
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByIDPAndSubFn: func(int64, int64, string) (*UserIdentity, error) {
					return nil, nil
				},
				findByUserIDAndIDPIDFn: func(int64, int64) (*UserIdentity, error) {
					return nil, errors.New("default lookup error")
				},
			},
			userRepo: &mockUserRepo{
				createFn: func(user *User) (*User, error) {
					user.UserID = 20
					user.UserUUID = uuid.New()
					return user, nil
				},
			},
			roleRepo: &mockRoleRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) {
					return federationClient(), nil
				},
			},
		}
		setIDPConfigJSON(idp, jitOIDCConfigJSON())
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "default identity lookup failed")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("client missing after fallback", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := activeOIDCProvider("idp-1")
		setIDPConfigJSON(idp, jitOIDCConfigJSON())
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn:      func(string) (*IdentityProvider, error) { return idp, nil },
				findDefaultByTenantIDFn: func(int64) (*IdentityProvider, error) { return nil, nil },
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByUserIDAndProviderFn: func(userID int64, provider string) (*UserIdentity, error) {
					return &UserIdentity{UserID: userID, Provider: provider, Sub: "internal-sub"}, nil
				},
			},
			userRepo:   &mockUserRepo{},
			roleRepo:   &mockRoleRepo{},
			clientRepo: &mockClientRepo{},
		}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "client not found")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("existing identity refreshes metadata", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub", "email": "user@example.com"})
		stubFederationTokenHooks(t)
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_identities" SET "metadata"=.*"updated_at"=.*WHERE user_identity_id = .*`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		idp := activeOIDCProvider("idp-1")
		svc := &federationService{
			minter:    testMinter,
			db:        gdb,
			samlStore: newFakeSAMLStore(),
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn:     func(string) (*IdentityProvider, error) { return idp, nil },
				findSystemByTenantIDFn: systemIDPStub,
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByIDPAndSubFn: func(int64, int64, string) (*UserIdentity, error) {
					return &UserIdentity{UserIdentityID: 1, UserID: 30, Provider: "google", Sub: "external-sub"}, nil
				},
				findByUserIDAndIDPIDFn: func(userID int64, idpID int64) (*UserIdentity, error) {
					return &UserIdentity{UserID: userID, Sub: "internal-sub"}, nil
				},
			},
			userRepo: &mockUserRepo{
				findByIDFn: func(any, ...string) (*User, error) {
					return &User{UserID: 30, UserUUID: uuid.New(), Email: "user@example.com", Status: shared.StatusActive}, nil
				},
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) {
					return federationClient(), nil
				},
			},
			authEventService: &mockAuthEventService{},
		}
		resp, err := svc.ExchangeExternalToken(context.Background(), req)
		require.NoError(t, err)
		assert.Equal(t, "access-token", resp.AccessToken)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("provision error is returned", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub", "email": "user@example.com"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := activeOIDCProvider("idp-1")
		setIDPConfigJSON(idp, jitOIDCConfigJSON())
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			userRepo: &mockUserRepo{
				createFn: func(*User) (*User, error) { return nil, errors.New("create user error") },
			},
			roleRepo: &mockRoleRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) {
					return federationClient(), nil
				},
			},
		}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to provision user")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("no identity reachable at the client mints nothing", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		idp := activeOIDCProvider("idp-1")
		setIDPConfigJSON(idp, jitOIDCConfigJSON())
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn:     func(string) (*IdentityProvider, error) { return idp, nil },
				findSystemByTenantIDFn: systemIDPStub,
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{
				findByUserIDAndClientReachableFn: func(int64, int64) (*UserIdentity, error) { return nil, nil },
			},
			authEventService: &mockAuthEventService{},
			userRepo: &mockUserRepo{
				createFn: func(user *User) (*User, error) {
					user.UserID = 31
					user.UserUUID = uuid.New()
					return user, nil
				},
			},
			roleRepo: &mockRoleRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) {
					return federationClient(), nil
				},
			},
		}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no sign-in method")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// IDP-015: /federation/token is usable only by a client whose connection to
// the provider allows token exchange, and a confidential client must prove it
// is that client.
func TestFederationService_ExchangeExternalToken_PerClientGrant(t *testing.T) {
	hash, err := security.HashClientSecret(context.Background(), "s3cret")
	require.NoError(t, err)
	confidential := &TokenExchangeGrant{AllowTokenExchange: true, TokenEndpointAuthMethod: "client_secret_basic", SecretHash: &hash}

	run := func(t *testing.T, grant *TokenExchangeGrant, secret string) error {
		t.Helper()
		// An unknown identity with JIT off: once the client is accepted the
		// exchange stops at the JIT gate, which proves the grant check passed.
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			userRepo:         &mockUserRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) { return federationClient(), nil },
				findTokenExchangeGrantFn: func(clientID, provider string) (*TokenExchangeGrant, error) {
					assert.Equal(t, "app", clientID)
					assert.Equal(t, "idp-1", provider)
					return grant, nil
				},
			},
		}
		_, err := svc.ExchangeExternalToken(context.Background(), FederationTokenRequestDTO{
			ProviderIdentifier: "idp-1", ExternalToken: "tok-" + secret + time.Now().String(), ClientID: "app", ClientSecret: secret,
		})
		return err
	}

	t.Run("a connection without the permission is forbidden", func(t *testing.T) {
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, run(t, &TokenExchangeGrant{TokenEndpointAuthMethod: "none"}, ""), &forbidden)
	})

	t.Run("a client not connected to the provider is forbidden", func(t *testing.T) {
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, run(t, nil, ""), &forbidden)
	})

	t.Run("a confidential client without its secret is refused", func(t *testing.T) {
		var unauthorized *apperror.UnauthorizedError
		require.ErrorAs(t, run(t, confidential, ""), &unauthorized)
		require.ErrorAs(t, run(t, confidential, "wrong"), &unauthorized)
	})

	t.Run("a confidential client with its secret is accepted", func(t *testing.T) {
		assert.ErrorContains(t, run(t, confidential, "s3cret"), "JIT provisioning is disabled")
	})

	t.Run("a permitted public client is accepted", func(t *testing.T) {
		assert.ErrorContains(t, run(t, &TokenExchangeGrant{AllowTokenExchange: true, TokenEndpointAuthMethod: "none"}, ""), "JIT provisioning is disabled")
	})

	t.Run("the previous secret works only inside its grace period", func(t *testing.T) {
		old, err := security.HashClientSecret(context.Background(), "old")
		require.NoError(t, err)
		future, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
		g := TokenExchangeGrant{TokenEndpointAuthMethod: "client_secret_post", SecretHash: &hash, PreviousSecretHash: &old}
		g.PreviousSecretExpiresAt = &future
		assert.True(t, g.authenticates("old", time.Now()))
		g.PreviousSecretExpiresAt = &past
		assert.False(t, g.authenticates("old", time.Now()))
		assert.False(t, (&TokenExchangeGrant{TokenEndpointAuthMethod: "private_key_jwt"}).authenticates("anything", time.Now()))
	})
}

// IDP-015: /federation/token is off unless the provider opts in, and one
// upstream ID token is exchanged at most once.
func TestFederationService_ExchangeExternalToken_OptInAndReplay(t *testing.T) {
	req := FederationTokenRequestDTO{ProviderIdentifier: "idp-1", ExternalToken: "upstream-id-token", ClientID: "app"}

	t.Run("provider without allow_token_exchange is forbidden", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "s"})
		idp := activeOIDCProvider("idp-1")
		idp.AllowTokenExchange = false
		svc := &federationService{samlStore: newFakeSAMLStore(), idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, err, &forbidden)
	})

	t.Run("a replayed token is refused", func(t *testing.T) {
		// No sub: the first call is burned and then stops; the second never gets
		// past the replay check.
		stubOIDCClaims(t, map[string]interface{}{"exp": float64(time.Now().Add(time.Hour).Unix())})
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{samlStore: newFakeSAMLStore(), idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.ErrorContains(t, err, "missing 'sub'")
		_, err = svc.ExchangeExternalToken(context.Background(), req)
		require.ErrorContains(t, err, "already been exchanged")
	})

	t.Run("the same token re-encoded is still refused", func(t *testing.T) {
		// One signed token has many byte spellings that all verify (a trailing
		// newline, the unused last bits of a base64 part). Single use is keyed on
		// the verified claims, not the token text, so a re-spelling cannot pass as
		// a fresh token.
		stubOIDCClaims(t, map[string]interface{}{"exp": float64(time.Now().Add(time.Hour).Unix())})
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{samlStore: newFakeSAMLStore(), idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}}
		first := req
		first.ExternalToken = "header.body.sig"
		_, err := svc.ExchangeExternalToken(context.Background(), first)
		require.ErrorContains(t, err, "missing 'sub'")

		reencoded := req
		reencoded.ExternalToken = "header.body.sig\n" // a different string, the same claims
		_, err = svc.ExchangeExternalToken(context.Background(), reencoded)
		require.ErrorContains(t, err, "already been exchanged")
	})
}
