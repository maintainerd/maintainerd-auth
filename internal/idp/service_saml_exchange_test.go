package idp

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	crewsaml "github.com/crewjam/saml"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const samlTestVerifier = "a-pkce-code-verifier-that-is-long-enough-1234567890"

// IDP-017: a SAML exchange code stores a reference, not credentials, and is
// redeemed only by the client it was issued to with the PKCE verifier.
func TestFederationService_ExchangeSAMLCode(t *testing.T) {
	initTestJWTKeysService(t)
	newSvc := func(store *fakeSAMLStore) *federationService {
		require.NoError(t, store.SetSession(context.Background(), samlExchangeKeyPrefix+"code-1", samlExchangeGrant{
			UserID: 7, ProviderIdentifier: "saml-1", ClientID: "app", CodeChallenge: crypto.ComputeS256Challenge(samlTestVerifier),
		}, samlExchangeCodeTTL))
		return &federationService{
			minter:           testMinter,
			samlStore:        store,
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			userRepo: &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: 7, UserUUID: uuid.New(), Status: "active"}, nil
			}},
			clientRepo: &mockClientRepo{findByClientIDAndIdentityProviderFn: func(clientID, idp string) (*Client, error) {
				assert.Equal(t, "app", clientID)
				assert.Equal(t, "saml-1", idp)
				return federationClient(), nil
			}},
		}
	}
	in := SAMLExchangeInput{Code: "code-1", ClientID: "app", CodeVerifier: samlTestVerifier}

	t.Run("right client and verifier get tokens, once", func(t *testing.T) {
		svc := newSvc(newFakeSAMLStore())
		resp, err := svc.ExchangeSAMLCode(context.Background(), in)
		require.NoError(t, err)
		assert.NotEmpty(t, resp.AccessToken)
		_, err = svc.ExchangeSAMLCode(context.Background(), in)
		require.Error(t, err, "a code is single-use")
	})
	t.Run("another client is refused", func(t *testing.T) {
		bad := in
		bad.ClientID = "other"
		_, err := newSvc(newFakeSAMLStore()).ExchangeSAMLCode(context.Background(), bad)
		require.ErrorContains(t, err, "another client")
	})
	t.Run("wrong verifier is refused", func(t *testing.T) {
		bad := in
		bad.CodeVerifier = samlTestVerifier + "x"
		_, err := newSvc(newFakeSAMLStore()).ExchangeSAMLCode(context.Background(), bad)
		require.ErrorContains(t, err, "code_verifier")
	})
	t.Run("missing client_id or verifier is refused", func(t *testing.T) {
		_, err := newSvc(newFakeSAMLStore()).ExchangeSAMLCode(context.Background(), SAMLExchangeInput{Code: "code-1"})
		require.Error(t, err)
	})
	t.Run("concurrent redemptions yield exactly one credential set", func(t *testing.T) {
		svc := newSvc(newFakeSAMLStore())
		var wins int32
		var wg sync.WaitGroup
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := svc.ExchangeSAMLCode(context.Background(), in); err == nil {
					atomic.AddInt32(&wins, 1)
				}
			}()
		}
		wg.Wait()
		assert.Equal(t, int32(1), wins)
	})
}

// IDP-027: N concurrent uses of one RelayState nonce let exactly one through.
func TestEnforceRelayStateSingleUse_Concurrent(t *testing.T) {
	svc := &federationService{samlStore: newFakeSAMLStore()}
	var wins int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if svc.enforceRelayStateSingleUse(context.Background(), "nonce-race") == nil {
				atomic.AddInt32(&wins, 1)
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(1), wins)
}

// IDP-018: crewjam accepts an assertion without AudienceRestriction; ours must not.
func TestBuildSAMLServiceProvider_RequiresAudienceRestriction(t *testing.T) {
	cfg := &SAMLProviderConfig{EntityID: "https://idp.example.com", SSOURL: "https://idp.example.com/sso", Certificate: selfSignedCertPEM(t)}
	sp, err := buildSAMLServiceProvider(cfg, "https://sp.example.com/entity", "https://sp.example.com/acs", "https://sp.example.com/meta", "")
	require.NoError(t, err)
	require.NotNil(t, sp.ValidateAudienceRestriction)

	assert.Error(t, sp.ValidateAudienceRestriction(&crewsaml.Assertion{Conditions: &crewsaml.Conditions{}}), "no AudienceRestriction")
	assert.Error(t, sp.ValidateAudienceRestriction(&crewsaml.Assertion{}), "no Conditions")
	other := &crewsaml.Assertion{Conditions: &crewsaml.Conditions{AudienceRestrictions: []crewsaml.AudienceRestriction{{Audience: crewsaml.Audience{Value: "https://other-sp"}}}}}
	assert.Error(t, sp.ValidateAudienceRestriction(other))
	ours := &crewsaml.Assertion{Conditions: &crewsaml.Conditions{AudienceRestrictions: []crewsaml.AudienceRestriction{{Audience: crewsaml.Audience{Value: "https://sp.example.com/entity"}}}}}
	assert.NoError(t, sp.ValidateAudienceRestriction(ours))
}
