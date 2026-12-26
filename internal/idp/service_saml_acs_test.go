package idp

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// TST-003: the SAML Assertion Consumer Service (HandleSAMLResponse) against
// real XML-DSIG signed Responses. The fixture runs the production path up to
// the identity lookup: that mock records the NameID the ACS resolved and then
// fails, so "accepted" is observable without wiring provisioning, and no
// rejected Response can ever reach a user lookup.

const (
	acsTestHostname   = "https://auth.acs.test"
	acsTestProviderID = "saml-acs"
	acsTestIdPEntity  = "https://idp.acs.test/entity"
	acsTestRequestID  = "id-authn-request-1"
	// Any S256 challenge: RelayState carries it since SAML requires PKCE (IDP-017).
	acsTestCodeChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	acsTestRedirect      = "https://app.example.com/cb"
	acsTestNameID        = "alice@example.com"
	samlAssertionNS      = "urn:oasis:names:tc:SAML:2.0:assertion"
	samlProtocolNS       = "urn:oasis:names:tc:SAML:2.0:protocol"
)

var errACSIdentityLookupReached = errors.New("identity lookup reached")

type acsFixture struct {
	svc     *federationService
	signer  *samlTestIdP
	spID    string // our SP entity ID (the expected Audience)
	acsURL  string // our ACS URL (Destination / Recipient)
	lookups []string
	dbMock  sqlmock.Sqlmock
}

func newACSFixture(t *testing.T) *acsFixture {
	t.Helper()
	return newACSFixtureWithSigner(t, newSAMLTestIdP(t))
}

// newACSFixtureWithSigner trusts signer as the IdP; the fuzz target reuses one
// key across iterations instead of generating RSA keys per input.
func newACSFixtureWithSigner(t *testing.T, signer *samlTestIdP) *acsFixture {
	t.Helper()
	prevHost := config.AppPublicHostname
	config.AppPublicHostname = acsTestHostname
	t.Cleanup(func() { config.AppPublicHostname = prevHost })

	cfg, err := json.Marshal(SAMLProviderConfig{
		EntityID: acsTestIdPEntity, SSOURL: "https://idp.acs.test/sso", Certificate: signer.certPEM,
	})
	require.NoError(t, err)
	idp := &IdentityProvider{
		IdentityProviderID: 9, TenantID: tenantID, Provider: "saml", ProviderType: "saml",
		Identifier: acsTestProviderID, Status: "active", Config: datatypes.JSON(cfg),
	}
	db, mock := newMockGormDB(t)
	f := &acsFixture{signer: signer, dbMock: mock}
	f.spID, f.acsURL, _, _ = samlSPURLs(acsTestProviderID)
	clientIdentifier := "app"
	f.svc = &federationService{
		db: db,
		idpRepo: &mockIdentityProviderRepo{findByIdentifierFn: func(id string) (*IdentityProvider, error) {
			if id != acsTestProviderID {
				return nil, nil
			}
			return idp, nil
		}},
		userRepo:        &mockUserRepo{},
		samlStore:       newFakeSAMLStore(),
		emailDomainRepo: &mockIdentityProviderEmailDomainRepo{},
		clientRepo: &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) {
				return &Client{ClientID: 5, TenantID: tenantID, Identifier: &clientIdentifier}, nil
			},
			findRedirectURIsFn: func(int64) ([]ClientURI, error) {
				return []ClientURI{{ClientID: 5, URI: acsTestRedirect, Type: shared.ClientURITypeRedirect}}, nil
			},
		},
		userIdentityRepo: &mockFederationUserIdentityRepo{
			findByIDPAndSubFn: func(tid, idpID int64, sub string) (*UserIdentity, error) {
				// Resolved in the IdP's own tenant, by the IdP that issued it.
				assert.Equal(t, tenantID, tid)
				assert.Equal(t, int64(9), idpID)
				f.lookups = append(f.lookups, sub)
				return nil, errACSIdentityLookupReached
			},
		},
	}
	return f
}

// samlOpts are the knobs each case turns on an otherwise valid Response.
type samlOpts struct {
	inResponseTo string // Response and SubjectConfirmationData
	audience     string
	recipient    string
	destination  string
	issuer       string
	nameID       string
	notBefore    time.Time
	notOnOrAfter time.Time
}

func (f *acsFixture) validOpts() samlOpts {
	now := time.Now().UTC()
	return samlOpts{
		inResponseTo: acsTestRequestID, audience: f.spID, recipient: f.acsURL, destination: f.acsURL,
		issuer: acsTestIdPEntity, nameID: acsTestNameID,
		notBefore: now.Add(-time.Minute), notOnOrAfter: now.Add(5 * time.Minute),
	}
}

func samlTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// assertionEl builds an unsigned Assertion that declares its own namespace, so
// its exclusive canonical form is the same standalone and inside a Response.
func assertionEl(id string, o samlOpts) *etree.Element {
	a := etree.NewElement("saml:Assertion")
	a.CreateAttr("xmlns:saml", samlAssertionNS)
	a.CreateAttr("ID", id)
	a.CreateAttr("Version", "2.0")
	a.CreateAttr("IssueInstant", samlTime(time.Now()))
	a.CreateElement("saml:Issuer").SetText(o.issuer)
	subj := a.CreateElement("saml:Subject")
	nid := subj.CreateElement("saml:NameID")
	nid.CreateAttr("Format", "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent")
	nid.SetText(o.nameID)
	sc := subj.CreateElement("saml:SubjectConfirmation")
	sc.CreateAttr("Method", "urn:oasis:names:tc:SAML:2.0:cm:bearer")
	scd := sc.CreateElement("saml:SubjectConfirmationData")
	if o.inResponseTo != "" {
		scd.CreateAttr("InResponseTo", o.inResponseTo)
	}
	scd.CreateAttr("NotOnOrAfter", samlTime(o.notOnOrAfter))
	scd.CreateAttr("Recipient", o.recipient)
	cond := a.CreateElement("saml:Conditions")
	cond.CreateAttr("NotBefore", samlTime(o.notBefore))
	cond.CreateAttr("NotOnOrAfter", samlTime(o.notOnOrAfter))
	cond.CreateElement("saml:AudienceRestriction").CreateElement("saml:Audience").SetText(o.audience)
	as := a.CreateElement("saml:AuthnStatement")
	as.CreateAttr("AuthnInstant", samlTime(time.Now()))
	as.CreateAttr("SessionIndex", "_session-"+id)
	as.CreateElement("saml:AuthnContext").CreateElement("saml:AuthnContextClassRef").
		SetText("urn:oasis:names:tc:SAML:2.0:ac:classes:PasswordProtectedTransport")
	return a
}

// sign returns el with an enveloped signature (exclusive c14n, the SAML norm).
func (f *acsFixture) sign(t *testing.T, signer *samlTestIdP, el *etree.Element) *etree.Element {
	t.Helper()
	ks := dsig.TLSCertKeyStore(tls.Certificate{PrivateKey: signer.key, Certificate: [][]byte{signer.certDER}})
	ctx := dsig.NewDefaultSigningContext(ks)
	ctx.Canonicalizer = dsig.MakeC14N10ExclusiveCanonicalizerWithPrefixList("")
	signed, err := ctx.SignEnveloped(el)
	require.NoError(t, err)
	return signed
}

func responseEl(o samlOpts, children ...*etree.Element) *etree.Element {
	r := etree.NewElement("samlp:Response")
	r.CreateAttr("xmlns:samlp", samlProtocolNS)
	r.CreateAttr("xmlns:saml", samlAssertionNS)
	r.CreateAttr("ID", "_resp-1")
	r.CreateAttr("Version", "2.0")
	r.CreateAttr("IssueInstant", samlTime(time.Now()))
	r.CreateAttr("Destination", o.destination)
	if o.inResponseTo != "" {
		r.CreateAttr("InResponseTo", o.inResponseTo)
	}
	r.CreateElement("saml:Issuer").SetText(o.issuer)
	r.CreateElement("samlp:Status").CreateElement("samlp:StatusCode").
		CreateAttr("Value", "urn:oasis:names:tc:SAML:2.0:status:Success")
	for _, c := range children {
		r.AddChild(c)
	}
	return r
}

func serialize(t *testing.T, el *etree.Element) []byte {
	t.Helper()
	doc := etree.NewDocument()
	doc.SetRoot(el)
	b, err := doc.WriteToBytes()
	require.NoError(t, err)
	return b
}

// post delivers the Response through the HTTP-POST binding with a fresh,
// correctly signed RelayState for acsTestRequestID.
func (f *acsFixture) post(t *testing.T, xml []byte) error {
	t.Helper()
	rs, err := newSAMLRelayState(acsTestProviderID, "app", acsTestRedirect, acsTestRequestID, acsTestCodeChallenge)
	require.NoError(t, err)
	return f.postWithRelay(t, xml, rs)
}

func (f *acsFixture) postWithRelay(t *testing.T, xml []byte, relayState string) error {
	t.Helper()
	form := url.Values{"SAMLResponse": {base64.StdEncoding.EncodeToString(xml)}, "RelayState": {relayState}}
	req := httptest.NewRequest(http.MethodPost, f.acsURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	require.NoError(t, req.ParseForm()) // as SAMLCallback does before calling the service
	_, err := f.svc.HandleSAMLResponse(context.Background(), postedSAMLResponse(t, req), relayState)
	return err
}

// signedResponse is the valid baseline: a Response carrying an Assertion
// signed by the configured IdP key.
func (f *acsFixture) signedResponse(t *testing.T, o samlOpts) []byte {
	return serialize(t, responseEl(o, f.sign(t, f.signer, assertionEl("_a-1", o))))
}

// requireAccepted: the assertion passed validation and the ACS went on to look
// up exactly nameID in the IdP's tenant.
func (f *acsFixture) requireAccepted(t *testing.T, err error, nameID string) {
	t.Helper()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "identity lookup failed", "the ACS must get past validation to the identity lookup")
	require.Equal(t, []string{nameID}, f.lookups)
}

// requireRejected: 401 and no user lookup at all.
func (f *acsFixture) requireRejected(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var unauth *apperror.UnauthorizedError
	assert.True(t, errors.As(err, &unauth), "want 401, got %T: %v", err, err)
	assert.Empty(t, f.lookups, "a rejected Response must never reach a user lookup")
}

func (f *acsFixture) expectTxRollback() {
	f.dbMock.ExpectBegin()
	f.dbMock.ExpectRollback()
}

func TestHandleSAMLResponse_SignatureAndBinding(t *testing.T) {
	t.Run("valid signed SP-initiated response is accepted with its NameID (case 1)", func(t *testing.T) {
		f := newACSFixture(t)
		f.expectTxRollback()
		f.requireAccepted(t, f.post(t, f.signedResponse(t, f.validOpts())), acsTestNameID)
	})

	t.Run("signed Response envelope around an unsigned assertion is accepted", func(t *testing.T) {
		// Control for the response-level signature path.
		f := newACSFixture(t)
		f.expectTxRollback()
		o := f.validOpts()
		resp := responseEl(o, assertionEl("_a-1", o))
		f.requireAccepted(t, f.post(t, serialize(t, f.sign(t, f.signer, resp))), acsTestNameID)
	})

	t.Run("unsigned response and assertion are rejected (case 2)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		f.requireRejected(t, f.post(t, serialize(t, responseEl(o, assertionEl("_a-1", o)))))
	})

	t.Run("assertion signed by another key is rejected (case 3)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		attacker := newSAMLTestIdP(t)
		f.requireRejected(t, f.post(t, serialize(t, responseEl(o, f.sign(t, attacker, assertionEl("_a-1", o))))))
	})

	t.Run("assertion altered after signing is rejected", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		signed := f.sign(t, f.signer, assertionEl("_a-1", o))
		signed.FindElement("./saml:Subject/saml:NameID").SetText("mallory@example.com")
		f.requireRejected(t, f.post(t, serialize(t, responseEl(o, signed))))
	})

	t.Run("unsolicited response without InResponseTo is rejected (case 6)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.inResponseTo = ""
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("InResponseTo of another AuthnRequest is rejected (case 7)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.inResponseTo = "id-someone-elses-request"
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("wrong Audience is rejected (case 8)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.audience = "https://other-sp.example/metadata"
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("wrong Recipient is rejected (case 8)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.recipient = "https://other-sp.example/acs"
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("wrong Destination is rejected (case 8)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.destination = "https://other-sp.example/acs"
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("Issuer other than the configured IdP is rejected", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.issuer = "https://evil-idp.example/entity"
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("expired assertion (NotOnOrAfter past) is rejected (case 9)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.notOnOrAfter = time.Now().Add(-10 * time.Minute)
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("not-yet-valid assertion (NotBefore beyond skew) is rejected (case 9)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.notBefore = time.Now().Add(10 * time.Minute)
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("empty NameID is rejected (case 13)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		o.nameID = ""
		f.requireRejected(t, f.post(t, f.signedResponse(t, o)))
	})

	t.Run("encrypted assertion without an SP decryption key is rejected (case 14)", func(t *testing.T) {
		f := newACSFixture(t)
		o := f.validOpts()
		enc := etree.NewElement("saml:EncryptedAssertion")
		enc.CreateAttr("xmlns:saml", samlAssertionNS)
		enc.CreateElement("xenc:EncryptedData").CreateAttr("xmlns:xenc", "http://www.w3.org/2001/04/xmlenc#")
		f.requireRejected(t, f.post(t, serialize(t, responseEl(o, enc))))
	})
}

// TestHandleSAMLResponse_XMLSignatureWrapping covers the XSW family (case 4)
// and NameID comment injection (case 5). Each forgery keeps a genuinely signed
// assertion for alice somewhere in the document and injects an unsigned one
// for mallory. The ACS must reject it, or resolve to alice — never mallory.
func TestHandleSAMLResponse_XMLSignatureWrapping(t *testing.T) {
	const victim, attacker = acsTestNameID, "mallory@example.com"

	acceptsOnlySigned := func(t *testing.T, f *acsFixture, err error) {
		t.Helper()
		assert.NotContains(t, f.lookups, attacker, "an injected, unsigned NameID was trusted")
		if len(f.lookups) > 0 {
			f.requireAccepted(t, err, victim)
			return
		}
		f.requireRejected(t, err)
	}
	forged := func(f *acsFixture) samlOpts { o := f.validOpts(); o.nameID = attacker; return o }

	t.Run("injected assertion before the signed one", func(t *testing.T) {
		f := newACSFixture(t)
		f.expectTxRollback()
		o := f.validOpts()
		signed := f.sign(t, f.signer, assertionEl("_a-1", o))
		err := f.post(t, serialize(t, responseEl(o, assertionEl("_evil", forged(f)), signed)))
		acceptsOnlySigned(t, f, err)
	})

	t.Run("injected assertion reusing the signed assertion's ID", func(t *testing.T) {
		f := newACSFixture(t)
		f.expectTxRollback()
		o := f.validOpts()
		signed := f.sign(t, f.signer, assertionEl("_a-1", o))
		err := f.post(t, serialize(t, responseEl(o, assertionEl("_a-1", forged(f)), signed)))
		acceptsOnlySigned(t, f, err)
	})

	t.Run("signed assertion hidden in Extensions, injected one in its place", func(t *testing.T) {
		f := newACSFixture(t)
		f.expectTxRollback()
		o := f.validOpts()
		signed := f.sign(t, f.signer, assertionEl("_a-1", o))
		ext := etree.NewElement("samlp:Extensions")
		ext.AddChild(signed)
		err := f.post(t, serialize(t, responseEl(o, ext, assertionEl("_evil", forged(f)))))
		acceptsOnlySigned(t, f, err)
	})

	t.Run("signed assertion nested inside the injected one", func(t *testing.T) {
		f := newACSFixture(t)
		f.expectTxRollback()
		o := f.validOpts()
		signed := f.sign(t, f.signer, assertionEl("_a-1", o))
		evil := assertionEl("_evil", forged(f))
		evil.AddChild(signed)
		err := f.post(t, serialize(t, responseEl(o, evil)))
		acceptsOnlySigned(t, f, err)
	})

	t.Run("signature moved from the assertion onto the injected one", func(t *testing.T) {
		f := newACSFixture(t)
		f.expectTxRollback()
		o := f.validOpts()
		signed := f.sign(t, f.signer, assertionEl("_a-1", o))
		sig := signed.FindElement("./ds:Signature")
		require.NotNil(t, sig)
		evil := assertionEl("_a-1", forged(f))
		evil.AddChild(sig.Copy())
		err := f.post(t, serialize(t, responseEl(o, evil)))
		acceptsOnlySigned(t, f, err)
	})

	t.Run("comment injection in NameID never truncates to the victim (case 5)", func(t *testing.T) {
		f := newACSFixture(t)
		f.expectTxRollback()
		o := f.validOpts()
		o.nameID = "placeholder"
		a := assertionEl("_a-1", o)
		nid := a.FindElement("./saml:Subject/saml:NameID")
		nid.SetText(victim)
		nid.AddChild(etree.NewComment(""))
		nid.CreateText(".evil.com")
		err := f.post(t, serialize(t, responseEl(o, f.sign(t, f.signer, a))))
		require.Error(t, err)
		require.NotContains(t, f.lookups, victim, "comment injection truncated the NameID to the victim")
		if len(f.lookups) > 0 {
			assert.Equal(t, []string{victim + ".evil.com"}, f.lookups)
		}
	})
}

// TestHandleSAMLResponse_RequiresBearerSubjectConfirmation covers GO-2026-6909:
// without a bearer SubjectConfirmation the Recipient, InResponseTo and expiry
// checks never run, so a signed assertion minted for another SP or request
// must still be rejected. Each case is signed by the trusted IdP key.
func TestHandleSAMLResponse_RequiresBearerSubjectConfirmation(t *testing.T) {
	cases := map[string]func(a *etree.Element){
		"no SubjectConfirmation": func(a *etree.Element) {
			subj := a.FindElement("./saml:Subject")
			subj.RemoveChild(subj.FindElement("./saml:SubjectConfirmation"))
		},
		"non-bearer SubjectConfirmation Method": func(a *etree.Element) {
			a.FindElement("./saml:Subject/saml:SubjectConfirmation").
				CreateAttr("Method", "urn:oasis:names:tc:SAML:2.0:cm:holder-of-key")
		},
		"SubjectConfirmation without SubjectConfirmationData": func(a *etree.Element) {
			sc := a.FindElement("./saml:Subject/saml:SubjectConfirmation")
			sc.RemoveChild(sc.FindElement("./saml:SubjectConfirmationData"))
		},
		"no Conditions": func(a *etree.Element) {
			a.RemoveChild(a.FindElement("./saml:Conditions"))
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := newACSFixture(t)
			o := f.validOpts()
			a := assertionEl("_a-1", o)
			mutate(a)
			f.requireRejected(t, f.post(t, serialize(t, responseEl(o, f.sign(t, f.signer, a)))))
		})
	}
}

func TestHandleSAMLResponse_RelayStateGates(t *testing.T) {
	t.Run("the same Response and RelayState posted twice: second is rejected (case 10)", func(t *testing.T) {
		f := newACSFixture(t)
		f.expectTxRollback()
		xml := f.signedResponse(t, f.validOpts())
		rs, err := newSAMLRelayState(acsTestProviderID, "app", acsTestRedirect, acsTestRequestID, acsTestCodeChallenge)
		require.NoError(t, err)
		f.requireAccepted(t, f.postWithRelay(t, xml, rs), acsTestNameID)

		f.lookups = nil
		f.requireRejected(t, f.postWithRelay(t, xml, rs))
	})

	t.Run("RelayState minted for SLO is not accepted at the ACS", func(t *testing.T) {
		f := newACSFixture(t)
		rs, err := newSAMLLogoutRelayState(acsTestProviderID, "app", acsTestRedirect, acsTestRequestID)
		require.NoError(t, err)
		f.requireRejected(t, f.postWithRelay(t, f.signedResponse(t, f.validOpts()), rs))
	})

	t.Run("tampered RelayState is rejected", func(t *testing.T) {
		f := newACSFixture(t)
		rs, err := newSAMLRelayState(acsTestProviderID, "app", acsTestRedirect, acsTestRequestID, acsTestCodeChallenge)
		require.NoError(t, err)
		f.requireRejected(t, f.postWithRelay(t, f.signedResponse(t, f.validOpts()), rs+"x"))
	})

	t.Run("RelayState for one IdP with a Response signed by another IdP is rejected (case 11)", func(t *testing.T) {
		f := newACSFixture(t)
		other := newSAMLTestIdP(t) // a different tenant's IdP key
		o := f.validOpts()
		f.requireRejected(t, f.post(t, serialize(t, responseEl(o, f.sign(t, other, assertionEl("_a-1", o))))))
	})

	t.Run("inactive IdP is refused before any parsing (case 12)", func(t *testing.T) {
		f := newACSFixture(t)
		repo := f.svc.idpRepo.(*mockIdentityProviderRepo)
		inner := repo.findByIdentifierFn
		repo.findByIdentifierFn = func(id string) (*IdentityProvider, error) {
			idp, err := inner(id)
			cp := *idp
			cp.Status = "inactive"
			return &cp, err
		}
		err := f.post(t, []byte("<not-even-xml"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not active")
		assert.Empty(t, f.lookups)
	})
}

// barrierSAMLStore returns from GetSession only once both callers have read, so
// concurrent check-then-set callers deterministically interleave.
type barrierSAMLStore struct {
	*fakeSAMLStore
	arrive sync.WaitGroup
}

func (b *barrierSAMLStore) GetSession(ctx context.Context, key string, dest any) error {
	err := b.fakeSAMLStore.GetSession(ctx, key, dest)
	b.arrive.Done()
	b.arrive.Wait() // both callers have read before either writes
	return err
}

// TestEnforceRelayStateSingleUse_ConcurrentReplay: two concurrent posts of the
// same RelayState must not both pass. markSAMLMessageSeen uses an atomic
// set-if-absent (SetSessionNX); the barrier proves no read-then-write remains.
func TestEnforceRelayStateSingleUse_ConcurrentReplay(t *testing.T) {
	store := &barrierSAMLStore{fakeSAMLStore: newFakeSAMLStore()}
	store.arrive.Add(2)
	svc := &federationService{samlStore: store}
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errs <- svc.enforceRelayStateSingleUse(context.Background(), "nonce-race") }()
	}
	var passed int
	for i := 0; i < 2; i++ {
		if <-errs == nil {
			passed++
		}
	}
	assert.Equal(t, 1, passed, "exactly one concurrent use of a RelayState may pass")
}

// postedSAMLResponse is the SAMLResponse field of an ACS request.
func postedSAMLResponse(t *testing.T, r *http.Request) string {
	t.Helper()
	require.NoError(t, r.ParseForm())
	return r.PostForm.Get("SAMLResponse")
}
