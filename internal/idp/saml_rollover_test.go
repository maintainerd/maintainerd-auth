package idp

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/crewjam/saml/xmlenc"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-018: during an IdP key rollover the provider's `certificate` holds both
// certificates (concatenated PEM) and a message signed by either is accepted,
// with or without the signer's certificate in KeyInfo.
func TestSAML_IdPCertificateRollover(t *testing.T) {
	current, next, stranger := newSAMLTestIdP(t), newSAMLTestIdP(t), newSAMLTestIdP(t)
	bundle := &samlTestIdP{key: current.key, cert: current.cert, certDER: current.certDER, certPEM: current.certPEM + next.certPEM}

	withoutKeyInfo := func(el *etree.Element) *etree.Element {
		sig := el.FindElement("./Signature")
		sig.RemoveChild(sig.FindElement("./KeyInfo"))
		return el
	}

	t.Run("ACS accepts an assertion signed by either trusted certificate", func(t *testing.T) {
		for name, signer := range map[string]*samlTestIdP{"current": current, "next": next} {
			t.Run(name, func(t *testing.T) {
				f := newACSFixtureWithSigner(t, bundle)
				f.expectTxRollback()
				o := f.validOpts()
				f.requireAccepted(t, f.post(t, serialize(t, responseEl(o, f.sign(t, signer, assertionEl("_a-1", o))))), acsTestNameID)
			})
			t.Run(name+" without KeyInfo", func(t *testing.T) {
				f := newACSFixtureWithSigner(t, bundle)
				f.expectTxRollback()
				o := f.validOpts()
				signed := withoutKeyInfo(f.sign(t, signer, assertionEl("_a-1", o)))
				f.requireAccepted(t, f.post(t, serialize(t, responseEl(o, signed))), acsTestNameID)
			})
		}
	})

	t.Run("ACS still rejects an untrusted signer", func(t *testing.T) {
		f := newACSFixtureWithSigner(t, bundle)
		o := f.validOpts()
		f.requireRejected(t, f.post(t, serialize(t, responseEl(o, f.sign(t, stranger, assertionEl("_a-1", o))))))
	})

	certs, err := parsePEMCertificates(bundle.certPEM)
	require.NoError(t, err)
	require.Len(t, certs, 2)

	t.Run("SLO accepts either certificate, both bindings", func(t *testing.T) {
		el := samlTestLogoutRequestXML("id-1", "https://idp.test/entity", "https://auth.test/federation/saml/slo/prov", "nameid-1", time.Now())
		for _, signer := range []*samlTestIdP{current, next} {
			require.NoError(t, verifySAMLEnvelopedSignature(signer.signEnveloped(t, el.Copy()), certs))
			query := signer.signRedirectQuery(t, "SAMLRequest", `<samlp:LogoutRequest xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ID="id-1"/>`, "")
			require.NoError(t, verifySAMLRedirectSignature(query, "SAMLRequest", certs))
		}
		require.Error(t, verifySAMLEnvelopedSignature(stranger.signEnveloped(t, el.Copy()), certs))
		require.Error(t, verifySAMLRedirectSignature(stranger.signRedirectQuery(t, "SAMLRequest", "<x/>", ""), "SAMLRequest", certs))
		require.Error(t, verifySAMLRedirectSignature(current.signRedirectQuery(t, "SAMLRequest", "<x/>", ""), "SAMLRequest", nil), "no certificate, no trust")
	})

	t.Run("expiry is the last certificate's", func(t *testing.T) {
		exp, err := ParsePEMCertExpiry(bundle.certPEM)
		require.NoError(t, err)
		want := certs[0].NotAfter
		if certs[1].NotAfter.After(want) {
			want = certs[1].NotAfter
		}
		assert.Equal(t, want, *exp)
	})
}

// IDP-018: a rotated-in signing key is published as the "next" SP key for
// samlSPKeyRollover before the SP signs with it, and every held key decrypts.
func TestSAML_SPKeyRollover(t *testing.T) {
	t.Cleanup(jwt.ResetJWTKeys)
	oldKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	newKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	now := time.Now()
	jwt.InstallKeySet(newKey, "kid-new", nil)
	jwt.InstallPrivateKeyRing([]jwt.PrivateKeyEntry{
		{KID: "kid-new", Key: newKey, CreatedAt: now.Add(-time.Hour)},
		{KID: "kid-old", Key: oldKey, CreatedAt: now.Add(-30 * 24 * time.Hour)},
	})

	signer := newSAMLTestIdP(t)
	cfg := &SAMLProviderConfig{EntityID: "https://idp.example.com", SSOURL: "https://idp.example.com/sso", Certificate: signer.certPEM, SignAuthnRequests: true}
	entityID, acsURL, metadataURL, sloURL := samlSPURLs("saml-roll")

	publishedKeys := func(t *testing.T) map[string][]*rsa.PublicKey {
		sp, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
		require.NoError(t, err)
		md, err := samlSPMetadata(sp)
		require.NoError(t, err)
		out := map[string][]*rsa.PublicKey{}
		for _, kd := range md.SPSSODescriptors[0].KeyDescriptors {
			der, err := base64.StdEncoding.DecodeString(kd.KeyInfo.X509Data.X509Certificates[0].Data)
			require.NoError(t, err)
			c, err := x509.ParseCertificate(der)
			require.NoError(t, err)
			out[kd.Use] = append(out[kd.Use], c.PublicKey.(*rsa.PublicKey))
		}
		return out
	}

	t.Run("during the overlap the old key signs and both are published", func(t *testing.T) {
		sp, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
		require.NoError(t, err)
		assert.Equal(t, oldKey, sp.Key, "the new key is only the next key until it has been published for the rollover window")
		got := publishedKeys(t)
		for _, use := range []string{"signing", "encryption"} {
			assert.ElementsMatch(t, []*rsa.PublicKey{&oldKey.PublicKey, &newKey.PublicKey}, got[use], use)
		}
	})

	t.Run("an assertion encrypted to the next key decrypts", func(t *testing.T) {
		f := newACSFixtureWithSigner(t, signer)
		f.expectTxRollback()
		o := f.validOpts()
		signed := f.sign(t, signer, assertionEl("_a-1", o))
		nextCert, err := samlSPCertificate("kid-new", newKey)
		require.NoError(t, err)
		encrypted := etree.NewElement("saml:EncryptedAssertion")
		encrypted.AddChild(encryptSAMLTestAssertion(t, nextCert, signed))
		f.requireAccepted(t, f.post(t, serialize(t, responseEl(o, encrypted))), acsTestNameID)
	})

	t.Run("after the overlap the new key signs alone", func(t *testing.T) {
		jwt.InstallPrivateKeyRing([]jwt.PrivateKeyEntry{
			{KID: "kid-new", Key: newKey, CreatedAt: now.Add(-samlSPKeyRollover - time.Minute)},
			{KID: "kid-old", Key: oldKey, CreatedAt: now.Add(-30 * 24 * time.Hour)},
		})
		sp, err := buildSAMLServiceProvider(cfg, entityID, acsURL, metadataURL, sloURL)
		require.NoError(t, err)
		assert.Equal(t, newKey, sp.Key)
		assert.Equal(t, []*rsa.PublicKey{&newKey.PublicKey}, publishedKeys(t)["signing"])
	})
}

func encryptSAMLTestAssertion(t *testing.T, cert *x509.Certificate, assertion *etree.Element) *etree.Element {
	t.Helper()
	enc := xmlenc.OAEP()
	enc.BlockCipher = xmlenc.AES128CBC
	enc.DigestMethod = &xmlenc.SHA1
	el, err := enc.Encrypt(cert, serialize(t, assertion), nil)
	require.NoError(t, err)
	el.CreateAttr("Type", "http://www.w3.org/2001/04/xmlenc#Element")
	return el
}

// A cached SP certificate belongs to one key: the same kid with a new key gets
// a new certificate, never the stale one.
func TestSAMLSPCertificate_KidReusedWithNewKey(t *testing.T) {
	k1, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	k2, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const kid = "kid-reused-cert-cache"
	t.Cleanup(func() { samlSPCerts.Delete(kid) })

	c1, err := samlSPCertificate(kid, k1)
	require.NoError(t, err)
	again, err := samlSPCertificate(kid, k1)
	require.NoError(t, err)
	assert.Same(t, c1, again, "the same key reuses the cached certificate")

	c2, err := samlSPCertificate(kid, k2)
	require.NoError(t, err)
	assert.True(t, k2.PublicKey.Equal(c2.PublicKey), "the certificate is for the key given")
}
