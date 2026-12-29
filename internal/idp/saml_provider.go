package idp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"sync"
	"time"

	crewsaml "github.com/crewjam/saml"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	jwtlib "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	dsig "github.com/russellhaering/goxmldsig"
)

// samlRelayState is HMAC-signed and passed as the SAML RelayState parameter.
// It carries all context needed to resume the flow after the IdP redirects
// the user back to our ACS endpoint.
type samlRelayState struct {
	ProviderIdentifier string `json:"pi"`
	ClientID           string `json:"cid"`
	RedirectURI        string `json:"ruri"`
	// The tenant is intentionally NOT carried here. RelayState is HMAC-signed but
	// NOT encrypted and traverses the user's browser and the external SAML IdP, so
	// any field is readable by third parties. The tenant is re-derived server-side
	// from the provider identifier at ACS/SLO, so an internal PK never needs to
	// travel — leaving it out closes an internal-identifier disclosure.
	// RequestID is the ID of the SAML AuthnRequest this flow generated. It is
	// carried back through RelayState and fed to ParseResponse as the only
	// accepted InResponseTo value, binding the IdP's Response to the exact
	// request we issued (anti-replay / anti-injection).
	RequestID string `json:"rid"`
	Nonce     string `json:"n"`
	IssuedAt  int64  `json:"iat"`
	// Purpose pins the RelayState to one protocol exchange (SSO or SLO). Both
	// exchanges are signed with the same HMAC key and carry the same fields, so
	// without it a live SSO RelayState could be replayed at the SLO endpoint (and
	// vice versa) to drive a flow it was never issued for.
	Purpose string `json:"p"`
	// CodeChallenge is the app's PKCE S256 challenge from initiate; the ACS
	// binds the exchange code to it. It is public by design (RFC 7636).
	CodeChallenge string `json:"cc,omitempty"`
	// BrokerState is the /authorize broker session's upstream state: a SAML
	// sign-in started by idp_hint finishes at the OAuth broker callback with
	// it (IDP-017).
	BrokerState string `json:"bs,omitempty"`
}

// RelayState purposes. verifyRelayStateForPurpose rejects any mismatch, so a
// token minted for one exchange is inert in the other.
const (
	samlRelayPurposeSSO = "sso"
	samlRelayPurposeSLO = "slo"
	// samlRelayPurposeBroker: SSO started by /authorize?idp_hint (IDP-017).
	samlRelayPurposeBroker = "broker"
)

// signRelayState encodes rs as JSON, computes HMAC-SHA256 over it with the
// global HMACSecretKey, and returns "{base64url(json)}.{base64url(sig)}".
func signRelayState(rs *samlRelayState) (string, error) {
	data, err := json.Marshal(rs)
	if err != nil {
		return "", err
	}
	b64 := base64.RawURLEncoding.EncodeToString(data)
	mac := hmac.New(sha256.New, config.HMACSecretKey)
	mac.Write([]byte(b64))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return b64 + "." + sig, nil
}

// verifyRelayState verifies the HMAC and returns the decoded samlRelayState.
// It also rejects tokens older than 15 minutes.
func verifyRelayState(token string) (*samlRelayState, error) {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("malformed relay state")
	}
	b64, sig64 := parts[0], parts[1]

	mac := hmac.New(sha256.New, config.HMACSecretKey)
	mac.Write([]byte(b64))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig64), []byte(expected)) {
		return nil, fmt.Errorf("relay state signature mismatch")
	}

	data, err := base64.RawURLEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("relay state decode failed: %w", err)
	}
	var rs samlRelayState
	if err := json.Unmarshal(data, &rs); err != nil {
		return nil, fmt.Errorf("relay state unmarshal failed: %w", err)
	}
	if time.Since(time.Unix(rs.IssuedAt, 0)) > 15*time.Minute {
		return nil, fmt.Errorf("relay state expired")
	}
	return &rs, nil
}

// verifyRelayStateForPurpose verifies the RelayState and additionally requires
// it to have been issued for the given exchange. A blank purpose is rejected
// rather than treated as a wildcard: every RelayState this server mints stamps
// one, so a missing purpose means the token was not minted here or was crafted.
func verifyRelayStateForPurpose(token, purpose string) (*samlRelayState, error) {
	rs, err := verifyRelayState(token)
	if err != nil {
		return nil, err
	}
	if rs.Purpose != purpose {
		return nil, fmt.Errorf("relay state was not issued for %s", purpose)
	}
	return rs, nil
}

// parseSAMLConfig unmarshals the JSONB config column into SAMLProviderConfig.
func parseSAMLConfig(idp *IdentityProvider) (*SAMLProviderConfig, error) {
	if len(idp.Config) == 0 {
		return nil, fmt.Errorf("identity provider has no configuration")
	}
	var cfg SAMLProviderConfig
	if err := json.Unmarshal(idp.Config, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse SAML config: %w", err)
	}
	if cfg.EntityID == "" || cfg.SSOURL == "" || cfg.Certificate == "" {
		return nil, fmt.Errorf("SAML config missing required fields: entity_id, sso_url, certificate")
	}
	return &cfg, nil
}

// parsePEMCertificates decodes every certificate in a PEM string. The IdP's
// `certificate` may hold several concatenated PEM blocks: during an IdP key
// rollover both the current and the next certificate are trusted (IDP-018).
func parsePEMCertificates(pemStr string) ([]*x509.Certificate, error) {
	var certs []*x509.Certificate
	rest := []byte(pemStr)
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("failed to parse X.509 certificate: %w", err)
		}
		certs = append(certs, cert)
	}
	if len(certs) == 0 {
		return nil, fmt.Errorf("failed to decode PEM block from certificate")
	}
	return certs, nil
}

// ParsePEMCertExpiry returns the latest NotAfter among the PEM certificates:
// the provider stays usable until its last trusted certificate expires.
// Exported for use in service_provider.go.
func ParsePEMCertExpiry(pemStr string) (*time.Time, error) {
	certs, err := parsePEMCertificates(pemStr)
	if err != nil {
		return nil, err
	}
	t := certs[0].NotAfter
	for _, c := range certs[1:] {
		if c.NotAfter.After(t) {
			t = c.NotAfter
		}
	}
	return &t, nil
}

// buildIDPEntityDescriptor constructs the crewjam/saml EntityDescriptor that
// describes the remote IdP from our stored SAMLProviderConfig.
func buildIDPEntityDescriptor(cfg *SAMLProviderConfig) (*crewsaml.EntityDescriptor, error) {
	certs, err := parsePEMCertificates(cfg.Certificate)
	if err != nil {
		return nil, fmt.Errorf("invalid IdP certificate: %w", err)
	}
	x509Certs := make([]crewsaml.X509Certificate, len(certs))
	for i, c := range certs {
		x509Certs[i] = crewsaml.X509Certificate{Data: base64.StdEncoding.EncodeToString(c.Raw)}
	}

	ed := &crewsaml.EntityDescriptor{
		EntityID: cfg.EntityID,
		IDPSSODescriptors: []crewsaml.IDPSSODescriptor{{
			SSODescriptor: crewsaml.SSODescriptor{
				RoleDescriptor: crewsaml.RoleDescriptor{
					KeyDescriptors: []crewsaml.KeyDescriptor{{
						Use: "signing",
						KeyInfo: crewsaml.KeyInfo{
							X509Data: crewsaml.X509Data{
								X509Certificates: x509Certs,
							},
						},
					}},
				},
			},
			SingleSignOnServices: []crewsaml.Endpoint{
				{Binding: crewsaml.HTTPRedirectBinding, Location: cfg.SSOURL},
				{Binding: crewsaml.HTTPPostBinding, Location: cfg.SSOURL},
			},
		}},
	}
	// The IdP's Single Logout endpoint has to be part of the descriptor or
	// GetSLOBindingLocation resolves to "" and every LogoutRequest we build is
	// addressed nowhere. Only advertised when the admin configured slo_url —
	// an empty location would make us claim an SLO capability the IdP lacks.
	if cfg.SLOURL != "" {
		ed.IDPSSODescriptors[0].SingleLogoutServices = []crewsaml.Endpoint{
			{Binding: crewsaml.HTTPRedirectBinding, Location: cfg.SLOURL},
			{Binding: crewsaml.HTTPPostBinding, Location: cfg.SLOURL},
		}
	}
	return ed, nil
}

// samlSPCerts caches the SP certificate per signing kid: it is derived
// deterministically from the key, so metadata stays stable until rotation.
var samlSPCerts sync.Map // kid -> *x509.Certificate

// samlSPKeyRollover is how long a new signing key is only published as the
// "next" SP key before the SP signs with it (IDP-018). It equals the SP
// metadata's validity (MetadataValidDuration): an IdP that refreshes our
// metadata by its validUntil already trusts the key when we switch to it.
const samlSPKeyRollover = 24 * time.Hour

type samlSPKey struct {
	key  *rsa.PrivateKey
	cert *x509.Certificate
}

// samlSPKeys returns the SP keys newest first and the index of the current
// one, which signs and is the primary key. Keys before it are "next" (published
// in metadata, not yet signing); keys after it are older and still decrypt. The
// current key is the newest one published for at least samlSPKeyRollover, or
// the oldest when none is. The keys are the signing_keys rows this process
// holds (jwt.PrivateKeyRing), so they rotate with the signing-key lifecycle.
// No keys (nothing loaded) returns nil: the SP then neither signs nor decrypts.
func samlSPKeys(now time.Time) ([]samlSPKey, int, error) {
	ring := jwtlib.PrivateKeyRing()
	if len(ring) == 0 {
		key, kid := jwtlib.ActiveSigningKey()
		if key == nil {
			return nil, 0, nil
		}
		ring = []jwtlib.PrivateKeyEntry{{KID: kid, Key: key}}
	}
	keys := make([]samlSPKey, len(ring))
	current := len(ring) - 1
	for i := len(ring) - 1; i >= 0; i-- {
		cert, err := samlSPCertificate(ring[i].KID, ring[i].Key)
		if err != nil {
			return nil, 0, err
		}
		keys[i] = samlSPKey{key: ring[i].Key, cert: cert}
		if !ring[i].CreatedAt.After(now.Add(-samlSPKeyRollover)) {
			current = i
		}
	}
	return keys, current, nil
}

func samlSPCertificate(kid string, key *rsa.PrivateKey) (*x509.Certificate, error) {
	// A kid names one key in production, but a cached cert is only valid for the
	// key it was made for: a reused kid with a new key must not get the old cert.
	if c, ok := samlSPCerts.Load(kid); ok {
		if cert, ok := c.(*x509.Certificate); ok && key.PublicKey.Equal(cert.PublicKey) {
			return cert, nil
		}
	}
	sum := sha256.Sum256([]byte(kid))
	tmpl := &x509.Certificate{
		SerialNumber: new(big.Int).SetBytes(sum[:16]),
		Subject:      pkix.Name{CommonName: "maintainerd SAML SP " + kid},
		// Fixed validity: SAML peers trust the published key, not the dates.
		NotBefore: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:  time.Date(2124, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage:  x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("SAML SP certificate: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("SAML SP certificate: %w", err)
	}
	samlSPCerts.Store(kid, cert)
	return cert, nil
}

// samlSPMetadata is the SP metadata with the "next" SP keys published beside
// the current one, for both uses the current key has, so an IdP that imports
// it during a rotation keeps working when the SP switches keys.
func samlSPMetadata(sp *crewsaml.ServiceProvider) (*crewsaml.EntityDescriptor, error) {
	md := sp.Metadata()
	keys, current, err := samlSPKeys(time.Now())
	if err != nil {
		return nil, err
	}
	if len(md.SPSSODescriptors) == 0 {
		return md, nil
	}
	desc := &md.SPSSODescriptors[0]
	published := desc.KeyDescriptors
	for _, next := range keys[:current] {
		for _, kd := range published {
			kd.KeyInfo.X509Data.X509Certificates = []crewsaml.X509Certificate{{Data: base64.StdEncoding.EncodeToString(next.cert.Raw)}}
			desc.KeyDescriptors = append(desc.KeyDescriptors, kd)
		}
	}
	return md, nil
}

// parseSAMLResponse validates a posted, base64-encoded Response. It hands the
// library the XML, not the request: ParseResponse would also resolve a SAMLart
// parameter with an outbound call, a binding our metadata does not offer.
//
// It is retried with each other SP key when it fails: an IdP may encrypt the
// assertion to the "next" key it imported, or to the previous key until it
// refreshes our metadata. crewjam decrypts with sp.Key only. The first attempt's
// error is the one returned.
func parseSAMLResponse(sp *crewsaml.ServiceProvider, samlResponse string, requestIDs []string) (*crewsaml.Assertion, error) {
	raw, err := base64.StdEncoding.DecodeString(samlResponse)
	if err != nil {
		return nil, fmt.Errorf("message is not valid base64")
	}
	assertion, err := sp.ParseXMLResponse(raw, requestIDs, sp.AcsURL)
	if err == nil || sp.Key == nil {
		return assertion, err
	}
	keys, _, keyErr := samlSPKeys(time.Now())
	if keyErr != nil {
		return nil, err
	}
	primary := sp.Key
	defer func() { sp.Key = primary }()
	for _, k := range keys {
		if k.key == primary {
			continue
		}
		sp.Key = k.key
		if a, retryErr := sp.ParseXMLResponse(raw, requestIDs, sp.AcsURL); retryErr == nil {
			return a, nil
		}
	}
	return nil, err
}

// samlCurrentSPKey is the SP key pair (IDP-018): the deployment's active
// token-signing key and a certificate for it. Publishing it in metadata lets an
// IdP verify signed requests and encrypt assertions to us (crewjam decrypts
// EncryptedAssertion with sp.Key). It rotates with the signing keys, as
// Keycloak's realm key does. It is the current key of samlSPKeys: a new key signs
// only after it has been published as the "next" key for samlSPKeyRollover. Both
// are nil while the deployment has no such key.
func samlCurrentSPKey() (*rsa.PrivateKey, *x509.Certificate, error) {
	keys, current, err := samlSPKeys(time.Now())
	if err != nil || keys == nil {
		return nil, nil, err
	}
	return keys[current].key, keys[current].cert, nil
}

// samlDraftServiceProvider describes this service to an IdP that has not given
// its own values yet: most ask for ours first (IDP-059). It has no IdP metadata
// and trusts no certificate, so it only serves to print our metadata; no sign-in
// is ever built from it.
func samlDraftServiceProvider(spEntityID, acsURL, metadataURL string) (*crewsaml.ServiceProvider, error) {
	parsedACS, err := url.Parse(acsURL)
	if err != nil {
		return nil, fmt.Errorf("invalid ACS URL: %w", err)
	}
	parsedMeta, err := url.Parse(metadataURL)
	if err != nil {
		return nil, fmt.Errorf("invalid metadata URL: %w", err)
	}
	spKey, spCert, err := samlCurrentSPKey()
	if err != nil {
		return nil, err
	}
	return &crewsaml.ServiceProvider{
		EntityID:              spEntityID,
		MetadataURL:           *parsedMeta,
		AcsURL:                *parsedACS,
		AuthnNameIDFormat:     crewsaml.PersistentNameIDFormat,
		MetadataValidDuration: 24 * time.Hour,
		Key:                   spKey,
		Certificate:           spCert,
	}, nil
}

// hasSAMLIdPValues reports whether anything of the IdP was filled in yet.
func hasSAMLIdPValues(idp *IdentityProvider) bool {
	var cfg SAMLProviderConfig
	if len(idp.Config) == 0 || json.Unmarshal(idp.Config, &cfg) != nil {
		return len(idp.Config) > 0
	}
	return cfg.EntityID != "" || cfg.SSOURL != "" || cfg.Certificate != ""
}

// buildSAMLServiceProvider constructs a crewjam/saml ServiceProvider from the
// IdP config and our SP endpoint URLs.
func buildSAMLServiceProvider(cfg *SAMLProviderConfig, spEntityID, acsURL, metadataURL, sloURL string) (*crewsaml.ServiceProvider, error) {
	idpMeta, err := buildIDPEntityDescriptor(cfg)
	if err != nil {
		return nil, err
	}

	parsedACS, err := url.Parse(acsURL)
	if err != nil {
		return nil, fmt.Errorf("invalid ACS URL: %w", err)
	}
	parsedMeta, err := url.Parse(metadataURL)
	if err != nil {
		return nil, fmt.Errorf("invalid metadata URL: %w", err)
	}
	// Our SLO endpoint is only published (and only accepted as a LogoutResponse
	// Destination) when the IdP actually has an SLO endpoint to talk to. An SP
	// whose metadata advertises a SingleLogoutService it cannot complete invites
	// IdPs to start logouts that can never finish.
	var parsedSLO url.URL
	var logoutBindings []string
	if cfg.SLOURL != "" && sloURL != "" {
		p, sloErr := url.Parse(sloURL)
		if sloErr != nil {
			return nil, fmt.Errorf("invalid SLO URL: %w", sloErr)
		}
		parsedSLO = *p
		// LogoutBindings is what makes Metadata() emit the SingleLogoutService
		// entries; without it the SP metadata an IdP imports says nothing about
		// where to send a logout, and SLO never starts.
		logoutBindings = []string{crewsaml.HTTPRedirectBinding, crewsaml.HTTPPostBinding}
	}

	nameIDFmt := crewsaml.PersistentNameIDFormat
	if cfg.NameIDFormat != "" {
		nameIDFmt = crewsaml.NameIDFormat(cfg.NameIDFormat)
	}

	spKey, spCert, err := samlCurrentSPKey()
	if err != nil {
		return nil, err
	}

	sp := &crewsaml.ServiceProvider{
		EntityID:              spEntityID,
		MetadataURL:           *parsedMeta,
		AcsURL:                *parsedACS,
		SloURL:                parsedSLO,
		LogoutBindings:        logoutBindings,
		IDPMetadata:           idpMeta,
		AuthnNameIDFormat:     nameIDFmt,
		AllowIDPInitiated:     false,
		MetadataValidDuration: 24 * time.Hour,
		Key:                   spKey,
		Certificate:           spCert,
		// crewjam accepts an assertion with NO AudienceRestriction. SAML Profiles
		// §4.1.4.2 requires one naming this SP for bearer assertions (IDP-018).
		ValidateAudienceRestriction: func(a *crewsaml.Assertion) error {
			if a.Conditions != nil {
				for _, ar := range a.Conditions.AudienceRestrictions {
					if ar.Audience.Value == spEntityID {
						return nil
					}
				}
			}
			return fmt.Errorf("assertion has no AudienceRestriction for %q", spEntityID)
		},
	}
	// Trust every configured IdP certificate, each on its own (IDP-018 rollover).
	idpCerts, err := parsePEMCertificates(cfg.Certificate)
	if err != nil {
		return nil, fmt.Errorf("invalid IdP certificate: %w", err)
	}
	sp.SignatureVerifier = samlCertsVerifier(idpCerts)
	if cfg.SignAuthnRequests && spKey != nil {
		sp.SignatureMethod = dsig.RSASHA256SignatureMethod
	}
	return sp, nil
}

// samlSPURLs returns the SP entity ID, ACS URL, metadata URL and Single Logout
// URL for the given provider identifier using the configured public hostname.
func samlSPURLs(providerIdentifier string) (entityID, acsURL, metadataURL, sloURL string) {
	base := strings.TrimRight(config.AppPublicHostname, "/")
	entityID = base + "/federation/saml/metadata/" + providerIdentifier
	acsURL = base + "/federation/saml/acs/" + providerIdentifier
	metadataURL = base + "/federation/saml/metadata/" + providerIdentifier
	sloURL = base + "/federation/saml/slo/" + providerIdentifier
	return
}

// newSAMLRelayState creates a signed relay state token for the given flow params.
// requestID is the AuthnRequest ID so the ACS handler can bind the IdP Response
// to the request we issued.
func newSAMLRelayState(providerIdentifier, clientID, redirectURI, requestID, codeChallenge string) (string, error) {
	return newSAMLRelayStateForPurpose(samlRelayPurposeSSO, providerIdentifier, clientID, redirectURI, requestID, codeChallenge)
}

// newSAMLLogoutRelayState creates the RelayState for an SP-initiated Single
// Logout. redirectURI is the already-validated post-logout landing page and
// requestID is the LogoutRequest ID, so the SLO endpoint can tie the IdP's
// LogoutResponse back to the logout this server started.
func newSAMLLogoutRelayState(providerIdentifier, clientID, redirectURI, requestID string) (string, error) {
	return newSAMLRelayStateForPurpose(samlRelayPurposeSLO, providerIdentifier, clientID, redirectURI, requestID, "")
}

func newSAMLRelayStateForPurpose(purpose, providerIdentifier, clientID, redirectURI, requestID, codeChallenge string) (string, error) {
	rs := &samlRelayState{
		ProviderIdentifier: providerIdentifier,
		ClientID:           clientID,
		RedirectURI:        redirectURI,
		RequestID:          requestID,
		Nonce:              uuid.New().String(),
		IssuedAt:           time.Now().Unix(),
		Purpose:            purpose,
		CodeChallenge:      codeChallenge,
	}
	return signRelayState(rs)
}

// extractSAMLClaims maps SAML assertion attributes to IdentityMetadata using
// the configured attribute mapping (or well-known fallback names).
func extractSAMLClaims(assertion *crewsaml.Assertion, attrMapping map[string]string) IdentityMetadata {
	attrs := make(map[string]string)
	for _, stmt := range assertion.AttributeStatements {
		for _, attr := range stmt.Attributes {
			if len(attr.Values) == 0 {
				continue
			}
			v := attr.Values[0].Value
			attrs[attr.Name] = v
			if attr.FriendlyName != "" {
				attrs[attr.FriendlyName] = v
			}
		}
	}

	// Apply admin-configured mapping first.
	resolve := func(targets ...string) string {
		// Check configured mapping first.
		for src, dst := range attrMapping {
			for _, t := range targets {
				if dst == t {
					if v, ok := attrs[src]; ok {
						return v
					}
				}
			}
		}
		// Fall back to well-known attribute names.
		for _, t := range targets {
			if v, ok := attrs[t]; ok {
				return v
			}
		}
		return ""
	}

	email := resolve("email",
		"urn:oid:0.9.2342.19200300.100.1.3",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress",
		"http://schemas.xmlsoap.org/claims/EmailAddress",
	)
	givenName := resolve("given_name", "givenName", "gn",
		"urn:oid:2.5.4.42",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/givenname",
	)
	familyName := resolve("family_name", "sn", "surname",
		"urn:oid:2.5.4.4",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/surname",
	)
	displayName := resolve("name", "displayName", "cn",
		"urn:oid:2.16.840.1.113730.3.1.241",
		"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/name",
	)
	if displayName == "" && (givenName != "" || familyName != "") {
		displayName = strings.TrimSpace(givenName + " " + familyName)
	}

	return IdentityMetadata{
		Email: email,
		// EmailVerified is intentionally NOT derived from the mere presence of an
		// email attribute. A SAML IdP asserting an email address is not proof that
		// the address is owned by the subject, and treating it as verified would
		// let the merge-with-existing-user gate in provisionUser fire on an
		// unproven email. The caller (HandleSAMLResponse) sets EmailVerified only
		// when the email's domain is on the provider's configured allow-list.
		EmailVerified: false,
		Name:          displayName,
		GivenName:     givenName,
		FamilyName:    familyName,
	}
}

// samlEmailDomainAllowed reports whether the asserted email's domain is on the
// provider's configured email_domains allow-list. Only an allow-listed domain is
// treated as proof the SAML IdP is authoritative for that email, which is the
// precondition for merging into (rather than creating separately from) an
// existing local account.
func samlEmailDomainAllowed(email string, allowed []IdentityProviderEmailDomain) bool {
	domain := emailDomain(email)
	if domain == "" || len(allowed) == 0 {
		return false
	}
	for _, d := range allowed {
		if strings.EqualFold(strings.TrimSpace(d.Domain), domain) {
			return true
		}
	}
	return false
}
