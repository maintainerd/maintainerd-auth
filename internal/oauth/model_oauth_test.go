package oauth

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOAuthDomainModels(t *testing.T) {
	tests := []struct {
		name      string
		tableName string
		model     any
		before    func() (uuid.UUID, error)
	}{
		{
			name: "authorization code", tableName: "oauth_authorization_codes", model: OAuthAuthorizationCode{},
			before: func() (uuid.UUID, error) {
				m := &OAuthAuthorizationCode{}
				err := m.BeforeCreate(nil)
				return m.OAuthAuthorizationCodeUUID, err
			},
		},
		{
			name: "ciba request", tableName: "oauth_ciba_requests", model: OAuthCIBARequest{},
			before: func() (uuid.UUID, error) {
				m := &OAuthCIBARequest{}
				err := m.BeforeCreate(nil)
				return m.OAuthCIBARequestUUID, err
			},
		},
		{
			name: "consent challenge", tableName: "oauth_consent_challenges", model: OAuthConsentChallenge{},
			before: func() (uuid.UUID, error) {
				m := &OAuthConsentChallenge{}
				err := m.BeforeCreate(nil)
				return m.OAuthConsentChallengeUUID, err
			},
		},
		{
			name: "consent grant", tableName: "oauth_consent_grants", model: OAuthConsentGrant{},
			before: func() (uuid.UUID, error) {
				m := &OAuthConsentGrant{}
				err := m.BeforeCreate(nil)
				return m.OAuthConsentGrantUUID, err
			},
		},
		{
			name: "device code", tableName: "oauth_device_codes", model: OAuthDeviceCode{},
			before: func() (uuid.UUID, error) {
				m := &OAuthDeviceCode{}
				err := m.BeforeCreate(nil)
				return m.OAuthDeviceCodeUUID, err
			},
		},
		{
			name: "par request", tableName: "oauth_par_requests", model: OAuthPARRequest{},
			before: func() (uuid.UUID, error) {
				m := &OAuthPARRequest{}
				err := m.BeforeCreate(nil)
				return m.OAuthPARRequestUUID, err
			},
		},
		{
			name: "refresh token", tableName: "oauth_refresh_tokens", model: OAuthRefreshToken{},
			before: func() (uuid.UUID, error) {
				m := &OAuthRefreshToken{}
				err := m.BeforeCreate(nil)
				return m.OAuthRefreshTokenUUID, err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			switch model := tt.model.(type) {
			case OAuthAuthorizationCode:
				assert.Equal(t, tt.tableName, model.TableName())
			case OAuthCIBARequest:
				assert.Equal(t, tt.tableName, model.TableName())
			case OAuthConsentChallenge:
				assert.Equal(t, tt.tableName, model.TableName())
			case OAuthConsentGrant:
				assert.Equal(t, tt.tableName, model.TableName())
			case OAuthDeviceCode:
				assert.Equal(t, tt.tableName, model.TableName())
			case OAuthPARRequest:
				assert.Equal(t, tt.tableName, model.TableName())
			case OAuthRefreshToken:
				assert.Equal(t, tt.tableName, model.TableName())
			}
			id, err := tt.before()
			require.NoError(t, err)
			assert.NotEqual(t, uuid.Nil, id)
		})
	}
}

func TestOAuthDomainModelsBeforeCreateKeepsExistingUUID(t *testing.T) {
	id := uuid.MustParse("00000000-0000-0000-0000-000000000abc")

	authCode := &OAuthAuthorizationCode{OAuthAuthorizationCodeUUID: id}
	require.NoError(t, authCode.BeforeCreate(nil))
	assert.Equal(t, id, authCode.OAuthAuthorizationCodeUUID)

	ciba := &OAuthCIBARequest{OAuthCIBARequestUUID: id}
	require.NoError(t, ciba.BeforeCreate(nil))
	assert.Equal(t, id, ciba.OAuthCIBARequestUUID)

	challenge := &OAuthConsentChallenge{OAuthConsentChallengeUUID: id}
	require.NoError(t, challenge.BeforeCreate(nil))
	assert.Equal(t, id, challenge.OAuthConsentChallengeUUID)

	grant := &OAuthConsentGrant{OAuthConsentGrantUUID: id}
	require.NoError(t, grant.BeforeCreate(nil))
	assert.Equal(t, id, grant.OAuthConsentGrantUUID)

	device := &OAuthDeviceCode{OAuthDeviceCodeUUID: id}
	require.NoError(t, device.BeforeCreate(nil))
	assert.Equal(t, id, device.OAuthDeviceCodeUUID)

	par := &OAuthPARRequest{OAuthPARRequestUUID: id}
	require.NoError(t, par.BeforeCreate(nil))
	assert.Equal(t, id, par.OAuthPARRequestUUID)

	refresh := &OAuthRefreshToken{OAuthRefreshTokenUUID: id}
	require.NoError(t, refresh.BeforeCreate(nil))
	assert.Equal(t, id, refresh.OAuthRefreshTokenUUID)
}

func TestOAuthProjectionTableNames(t *testing.T) {
	assert.Equal(t, "tenants", Tenant{}.TableName())
	assert.Equal(t, "identity_providers", IdentityProvider{}.TableName())
	assert.Equal(t, "clients", Client{}.TableName())
	assert.Equal(t, "client_uris", ClientURI{}.TableName())
	assert.Equal(t, "user_identities", UserIdentity{}.TableName())
}

func TestOAuthModelExpiryAndActiveStates(t *testing.T) {
	// Boundary at the expiry instant T: alive at T-1s and at T, expired at T+1s.
	exp := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	before, at, after := exp.Add(-time.Second), exp, exp.Add(time.Second)

	type expirer interface{ IsExpired(time.Time) bool }
	for name, m := range map[string]expirer{
		"auth code":         &OAuthAuthorizationCode{ExpiresAt: exp},
		"refresh token":     &OAuthRefreshToken{ExpiresAt: exp},
		"par request":       &OAuthPARRequest{ExpiresAt: exp},
		"device code":       &OAuthDeviceCode{ExpiresAt: exp},
		"ciba request":      &OAuthCIBARequest{ExpiresAt: exp},
		"consent challenge": &OAuthConsentChallenge{ExpiresAt: exp},
		"authorize request": &OAuthAuthorizeRequest{ExpiresAt: exp},
	} {
		assert.False(t, m.IsExpired(before), name+" at T-1s")
		assert.False(t, m.IsExpired(at), name+" at T")
		assert.True(t, m.IsExpired(after), name+" at T+1s")
	}

	assert.True(t, (&OAuthRefreshToken{ExpiresAt: exp}).IsActive(at))
	assert.False(t, (&OAuthRefreshToken{ExpiresAt: exp}).IsActive(after))
	assert.False(t, (&OAuthRefreshToken{ExpiresAt: exp, IsRevoked: true}).IsActive(before))
}
