package idp

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"

	crewsaml "github.com/crewjam/saml"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-018: the SAML SP has a key pair — the active token-signing key and a
// certificate for it — published in metadata, used to sign AuthnRequests when
// the provider opts in, and rotated with the signing keys.
func TestBuildSAMLServiceProvider_SPKeyPair(t *testing.T) {
	t.Cleanup(jwt.ResetJWTKeys)
	key1, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	jwt.InstallKeySet(key1, "kid-saml-1", nil)

	signer := newSAMLTestIdP(t)
	cfg := &SAMLProviderConfig{EntityID: "https://idp.example.com", SSOURL: "https://idp.example.com/sso", Certificate: signer.certPEM}
	entityID, acsURL, metadataURL, sloURL := samlSPURLs("saml-1")

	sp, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
	require.NoError(t, err)
	require.NotNil(t, sp.Certificate)
	assert.Equal(t, &key1.PublicKey, sp.Certificate.PublicKey.(*rsa.PublicKey), "the certificate is for the signing key")
	assert.Empty(t, sp.SignatureMethod, "unsigned requests unless the provider opts in")

	md := sp.Metadata()
	require.Len(t, md.SPSSODescriptors, 1)
	require.NotEmpty(t, md.SPSSODescriptors[0].KeyDescriptors, "the SP key is published (assertion encryption)")
	assert.Equal(t, "encryption", md.SPSSODescriptors[0].KeyDescriptors[0].Use)

	again, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
	require.NoError(t, err)
	assert.Equal(t, sp.Certificate.Raw, again.Certificate.Raw, "stable metadata for one key")

	t.Run("opted-in requests are signed with the SP key", func(t *testing.T) {
		signed := *cfg
		signed.SignAuthnRequests = true
		sp, err := buildSAMLServiceProvider(&signed, entityID, acsURL, metadataURL, sloURL)
		require.NoError(t, err)
		require.NotNil(t, sp.Metadata().SPSSODescriptors[0].AuthnRequestsSigned)
		assert.True(t, *sp.Metadata().SPSSODescriptors[0].AuthnRequestsSigned)

		req, err := sp.MakeAuthenticationRequest(sp.GetSSOBindingLocation(crewsaml.HTTPRedirectBinding), crewsaml.HTTPRedirectBinding, crewsaml.HTTPPostBinding)
		require.NoError(t, err)
		u, err := req.Redirect("relay", sp)
		require.NoError(t, err)

		// HTTP-Redirect binding signature (SAML Bindings §3.4.4.1): over the raw
		// query up to SigAlg.
		raw := u.RawQuery
		i := strings.Index(raw, "&Signature=")
		require.Positive(t, i)
		sig, err := url.QueryUnescape(raw[i+len("&Signature="):])
		require.NoError(t, err)
		sigBytes, err := base64.StdEncoding.DecodeString(sig)
		require.NoError(t, err)
		digest := sha256.Sum256([]byte(raw[:i]))
		assert.NoError(t, rsa.VerifyPKCS1v15(&key1.PublicKey, crypto.SHA256, digest[:], sigBytes))
	})

	t.Run("a rotation changes the SP key", func(t *testing.T) {
		key2, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		jwt.InstallKeySet(key2, "kid-saml-2", nil)
		rotated, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
		require.NoError(t, err)
		assert.Equal(t, &key2.PublicKey, rotated.Certificate.PublicKey.(*rsa.PublicKey))
	})
}
