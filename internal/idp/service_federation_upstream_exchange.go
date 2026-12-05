package idp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	oidclib "github.com/coreos/go-oidc/v3/oidc"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// RFC 8693 token type URIs an upstream subject_token may carry (IDP-029).
const (
	UpstreamTokenTypeAccessToken = "urn:ietf:params:oauth:token-type:access_token" // #nosec G101 -- a protocol identifier or name, not a credential
	UpstreamTokenTypeJWT         = "urn:ietf:params:oauth:token-type:jwt"          // #nosec G101 -- a protocol identifier or name, not a credential
	UpstreamTokenTypeIDToken     = "urn:ietf:params:oauth:token-type:id_token"     // #nosec G101 -- a protocol identifier or name, not a credential
)

// UpstreamTokenExchangeInput is an RFC 8693 exchange at /oauth/token of a token
// issued by a configured identity provider (`subject_issuer` = its identifier),
// requested by a client the token endpoint has already authenticated. This is
// Keycloak's external-to-internal token exchange.
type UpstreamTokenExchangeInput struct {
	ProviderIdentifier string
	SubjectToken       string
	SubjectTokenType   string
	ClientID           string
	Audience           string
	Resource           string
}

// ExchangeUpstreamToken validates an upstream access token (or ID token)
// against the provider's configuration and issues our tokens for its user. It
// is gated exactly like /federation/token: the provider's allow_token_exchange
// and the client's connection permission (IDP-015).
func (s *federationService) ExchangeUpstreamToken(ctx context.Context, in UpstreamTokenExchangeInput) (*LoginResponseDTO, error) {
	var accessToken bool
	switch in.SubjectTokenType {
	case UpstreamTokenTypeAccessToken, UpstreamTokenTypeJWT:
		accessToken = true
	case UpstreamTokenTypeIDToken:
	default:
		return nil, apperror.NewValidation("unsupported subject_token_type for an upstream token")
	}
	return s.exchangeExternalToken(ctx, FederationTokenRequestDTO{
		ProviderIdentifier: in.ProviderIdentifier,
		ExternalToken:      in.SubjectToken,
		ClientID:           in.ClientID,
		Audience:           in.Audience,
		Resource:           in.Resource,
	}, accessToken, true)
}

var idpValidateUpstreamAccessToken = (*federationService).validateUpstreamAccessToken

// validateUpstreamAccessToken checks an upstream ACCESS token as a resource
// server would (RFC 9068, RFC 7662), not as an ID token: its audience must be
// one of the provider's access_token_audiences (never forced to be our
// upstream client id), and an ID token is refused. A JWT is verified with the
// provider's JWKS; anything else is introspected at the provider.
func (s *federationService) validateUpstreamAccessToken(ctx context.Context, idp *IdentityProvider, cfg OIDCProviderConfig, raw string) (map[string]any, error) {
	if len(cfg.AccessTokenAudiences) == 0 {
		return nil, fmt.Errorf("no access_token_audiences are configured for this provider")
	}
	var claims map[string]any
	var err error
	if strings.Count(raw, ".") == 2 {
		claims, err = s.verifyUpstreamJWTAccessToken(ctx, idp.IssuerOrEmpty(), raw)
	} else {
		claims, err = s.introspectUpstreamToken(ctx, idp, raw)
	}
	if err != nil {
		return nil, err
	}
	accepted := func(aud string) bool {
		for _, a := range cfg.AccessTokenAudiences {
			if a == aud {
				return true
			}
		}
		return false
	}
	if !validateAudience(claims, accepted) {
		return nil, fmt.Errorf("access token audience is not accepted")
	}
	return claims, nil
}

func (s *federationService) verifyUpstreamJWTAccessToken(ctx context.Context, issuer, raw string) (map[string]any, error) {
	octx := oidclib.ClientContext(ctx, idpHTTPClientFactory())
	provider, err := s.getOrDiscoverProvider(octx, issuer)
	if err != nil {
		return nil, fmt.Errorf("OIDC discovery failed for %s: %w", issuer, err)
	}
	// Signature (provider JWKS), iss and exp; aud is checked by the caller
	// against the accepted access-token audiences.
	tok, err := provider.Verifier(&oidclib.Config{SkipClientIDCheck: true, Now: oidcSkewedNow()}).Verify(octx, raw)
	if err != nil {
		return nil, fmt.Errorf("token verification failed: %w", err)
	}
	var claims map[string]any
	if err := tok.Claims(&claims); err != nil {
		return nil, fmt.Errorf("token claims unreadable: %w", err)
	}
	var header struct {
		Typ string `json:"typ"`
	}
	if seg, decErr := base64.RawURLEncoding.DecodeString(strings.SplitN(raw, ".", 2)[0]); decErr == nil {
		_ = json.Unmarshal(seg, &header)
	}
	if !isUpstreamAccessToken(header.Typ, claims) {
		return nil, fmt.Errorf("token is not an access token")
	}
	return claims, nil
}

// isUpstreamAccessToken tells an access token from an ID token by the markers
// providers use: RFC 9068 `typ: at+jwt`, Cognito `token_use`, Keycloak's
// `typ: Bearer` claim, Okta/Entra `scp`, Auth0/RFC 9068 `scope`. An ID token
// marker (`nonce`, `at_hash`) always loses.
func isUpstreamAccessToken(headerTyp string, claims map[string]any) bool {
	if _, ok := claims["nonce"]; ok {
		return false
	}
	if _, ok := claims["at_hash"]; ok {
		return false
	}
	if use, ok := claims["token_use"].(string); ok {
		return use == "access"
	}
	if t := strings.ToLower(headerTyp); t == "at+jwt" || t == "application/at+jwt" {
		return true
	}
	if t, _ := claims["typ"].(string); strings.EqualFold(t, "Bearer") {
		return true
	}
	_, scp := claims["scp"]
	_, scope := claims["scope"]
	return scp || scope
}

// introspectUpstreamToken asks the provider about an opaque access token (RFC
// 7662), authenticating with the provider's client credentials. The endpoint
// comes only from discovery: the client secret goes there, so it is never an
// admin-supplied URL (as for token_endpoint). An `aud`-less answer is matched
// on its `client_id`.
func (s *federationService) introspectUpstreamToken(ctx context.Context, idp *IdentityProvider, raw string) (map[string]any, error) {
	var endpoint string
	if idp.IssuerOrEmpty() != "" {
		octx := oidclib.ClientContext(ctx, idpHTTPClientFactory())
		if provider, err := s.getOrDiscoverProvider(octx, idp.IssuerOrEmpty()); err == nil {
			var meta struct {
				IntrospectionEndpoint string `json:"introspection_endpoint"`
			}
			_ = provider.Claims(&meta)
			endpoint = meta.IntrospectionEndpoint
		}
	}
	if endpoint == "" {
		return nil, fmt.Errorf("opaque access token and no introspection endpoint for this provider")
	}
	secret, err := idp.DecryptedProviderClientSecretStrict()
	if err != nil {
		return nil, fmt.Errorf("provider client secret unusable: %w", err)
	}
	form := url.Values{"token": {raw}, "token_type_hint": {"access_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("introspection request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(url.QueryEscape(idp.ProviderClientIDOrEmpty()), url.QueryEscape(secret))
	resp, err := idpHTTPClientFactory().Do(req)
	if err != nil {
		return nil, fmt.Errorf("introspection failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("introspection failed: status %d", resp.StatusCode)
	}
	var claims map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&claims); err != nil {
		return nil, fmt.Errorf("introspection response unreadable: %w", err)
	}
	if active, _ := claims["active"].(bool); !active {
		return nil, fmt.Errorf("token is not active")
	}
	if exp, ok := claims["exp"].(float64); ok && time.Unix(int64(exp), 0).Before(time.Now()) {
		return nil, fmt.Errorf("token is expired")
	}
	if iss, ok := claims["iss"].(string); ok && idp.IssuerOrEmpty() != "" && strings.TrimRight(iss, "/") != strings.TrimRight(idp.IssuerOrEmpty(), "/") {
		return nil, fmt.Errorf("token issuer mismatch")
	}
	if _, hasAud := claims["aud"]; !hasAud {
		if cid, _ := claims["client_id"].(string); cid != "" {
			claims["aud"] = cid
		}
	}
	return claims, nil
}
