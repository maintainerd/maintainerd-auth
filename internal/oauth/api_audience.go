package oauth

import (
	"context"
	"net/url"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// newOAuthInvalidTarget builds the RFC 8707 §2 / RFC 8693 §2.2.2 `invalid_target`
// error. It is not in apperror's constructor set because only the audience path
// raises it.
func newOAuthInvalidTarget(description string) *apperror.OAuthError {
	return &apperror.OAuthError{
		Code:        "invalid_target",
		Description: description,
		StatusCode:  400,
	}
}

// resolveRequestedAudience turns the caller's `audience` / `resource` parameters
// into the `aud` claim of the token about to be minted.
//
// Every access token used to be stamped with aud = the requesting client's own
// identifier, which made the apis / client_apis / api_permissions model
// unreachable: a resource server that correctly rejects a token whose `aud` is
// not its own identifier (RFC 9068 §4, RFC 7519 §4.1.3) could never be handed a
// usable token, so operators were pushed to disable audience checking entirely.
//
// The empty return value means "the caller named no resource"; the caller keeps
// its own default. Anything the caller DID name must resolve to an API that is
// (a) registered in the caller's own tenant, (b) active and not soft-deleted,
// and (c) linked to this client through client_apis. Every other outcome —
// including a nil checker or a query error — is invalid_target, because an audience
// that cannot be verified must never be minted onto a token: `aud` is what a
// resource server trusts to decide the token was meant for it.
func resolveRequestedAudience(ctx context.Context, audiences ClientAudienceChecker, client *Client, audience, resource string) (string, *apperror.OAuthError) {
	target, oerr := normalizeRequestedTarget(audience, resource)
	if oerr != nil {
		return "", oerr
	}
	if target == "" {
		return "", nil
	}

	if client == nil {
		return "", newOAuthInvalidTarget("the requested audience could not be verified")
	}
	if oerr := VerifyClientAudience(ctx, audiences, client.TenantID, client.ClientID, target); oerr != nil {
		return "", oerr
	}
	return target, nil
}

// derefAudience reads a stored, already-verified audience; nil is the client.
func derefAudience(a *string) string {
	if a == nil {
		return ""
	}
	return *a
}

// ResolveClientAudience is resolveRequestedAudience for the federation token
// endpoints (internal/idp, through an internal/app adapter), so both token
// builders apply one audience rule. It returns "" when nothing was requested.
func ResolveClientAudience(ctx context.Context, audiences ClientAudienceChecker, tenantID, clientID int64, audience, resource string) (string, error) {
	target, oerr := resolveRequestedAudience(ctx, audiences, &Client{TenantID: tenantID, ClientID: clientID}, audience, resource)
	if oerr != nil {
		return "", apperror.NewValidation(oerr.Description)
	}
	return target, nil
}

// AudienceRule is the one audience rule as a value that other domains' ports
// take as is (federation.ClientAudienceVerifier, idp.TokenAudienceResolver's
// ResolveAudience); internal/app wires it with the client domain's checker.
type AudienceRule struct{ Audiences ClientAudienceChecker }

// VerifyClientAudience is the package's VerifyClientAudience with a plain error.
func (r AudienceRule) VerifyClientAudience(ctx context.Context, tenantID, clientID int64, target string) error {
	if oerr := VerifyClientAudience(ctx, r.Audiences, tenantID, clientID, target); oerr != nil {
		return oerr
	}
	return nil
}

// ResolveAudience is ResolveClientAudience.
func (r AudienceRule) ResolveAudience(ctx context.Context, tenantID, clientID int64, audience, resource string) (string, error) {
	return ResolveClientAudience(ctx, r.Audiences, tenantID, clientID, audience, resource)
}

// normalizeRequestedTarget collapses the caller's `audience` (RFC 8693 §2.1) and
// `resource` (RFC 8707 §2) parameters into the single target they must agree on,
// or reports invalid_target. An empty target with a nil error means the caller
// named none.
//
// This is the only parser for "what target did the caller ask for", on either
// token-exchange leg. The credentialed RFC 8693 leg reaches it through
// resolveRequestedAudience; the keyless workload-identity leg reaches it in
// OAuthTokenExchangeHandler.Exchange, which normalizes before the federation
// exchanger is handed a target at all — so the federation domain never sees a
// raw caller parameter and has no reason to parse one. Two parsers would be two
// different answers, and the looser one is the one an attacker uses.
func normalizeRequestedTarget(audience, resource string) (string, *apperror.OAuthError) {
	audience = strings.TrimSpace(audience)
	resource = strings.TrimSpace(resource)

	if resource != "" {
		// RFC 8707 §2: `resource` MUST be an absolute URI without a fragment.
		u, err := url.Parse(resource)
		if err != nil || !u.IsAbs() || u.Fragment != "" {
			return "", newOAuthInvalidTarget("resource must be an absolute URI without a fragment")
		}
	}

	target := audience
	switch {
	case target == "":
		target = resource
	case resource != "" && resource != audience:
		// Honouring one and dropping the other would silently mint a token for a
		// resource the caller did not ask for.
		return "", newOAuthInvalidTarget("audience and resource must not name different targets")
	}

	return target, nil
}

// VerifyClientAudience reports whether `target` is an audience this client may
// be issued a token for: a registered API that is (a) in the client's own
// tenant, (b) active and not soft-deleted, and (c) linked to the client through
// client_apis.
//
// It is the ONE audience rule. The keyless workload-identity path delegates to it
// through federation.ClientAudienceVerifier (wired in internal/app), both when a
// federation is written and at mint time; federation.resolveWorkloadAudience only
// checks that a caller-requested target equals the federation's audience.
// API identifiers are unique across tenants (MTN-002); resource servers still
// check tenant_id as well as aud, because every tenant shares one issuer.
func VerifyClientAudience(ctx context.Context, audiences ClientAudienceChecker, tenantID, clientID int64, target string) *apperror.OAuthError {
	// A blank target or a missing checker is not "no restriction": it is an
	// audience nobody checked, and stamping it would tell a resource server the
	// token was meant for it on no evidence at all.
	if strings.TrimSpace(target) == "" || audiences == nil {
		return newOAuthInvalidTarget("the requested audience could not be verified")
	}

	linked, err := audiences.IsClientAudience(ctx, tenantID, clientID, target)
	if err != nil {
		return newOAuthInvalidTarget("the requested audience could not be verified")
	}
	if !linked {
		return newOAuthInvalidTarget("the requested audience is not an API this client may request a token for")
	}
	return nil
}
