package oauth

import (
	"context"
	"log/slog"
	"time"

	clientpkg "github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
)

// withReadableSettings reads the tenant's security settings before an operation
// that decides whether MFA and PKCE are required, and fails when it cannot: the
// policies below fall back to defaults that require neither (PLT-055). Later
// reads through the returned ctx reuse the row.
func withReadableSettings(ctx context.Context, repo secpolicy.SecuritySettingRepository, client *Client) (context.Context, *apperror.OAuthError) {
	ctx = secpolicy.WithSettingsReadMemo(ctx)
	if repo == nil || client == nil {
		return ctx, nil
	}
	if _, err := repo.FindByTenantID(ctx, client.TenantID); err != nil {
		slog.ErrorContext(ctx, "the tenant's security settings could not be read; the request is refused", "tenant_id", client.TenantID, "error", err)
		return ctx, apperror.NewOAuthServerError("an unexpected error occurred")
	}
	return ctx, nil
}

// checkPKCEPolicy validates the request's PKCE against the tenant's policy. The
// returned ctx carries the settings it read (withReadableSettings).
func checkPKCEPolicy(ctx context.Context, repo secpolicy.SecuritySettingRepository, client *Client, challenge, method string) (context.Context, *apperror.OAuthError) {
	ctx, oerr := withReadableSettings(ctx, repo, client)
	if oerr != nil {
		return ctx, oerr
	}
	return ctx, validateOAuthPKCE(challenge, method, oauthEffectiveTokenPolicy(ctx, repo, client).RequirePKCE)
}

func oauthEffectiveSessionPolicy(ctx context.Context, repo secpolicy.SecuritySettingRepository, client *Client) secpolicy.EffectiveSessionPolicy {
	var sessionConfig map[string]any
	var mfaConfig map[string]any

	if repo != nil && client != nil && client.TenantID > 0 {
		if setting, err := repo.FindByTenantID(ctx, client.TenantID); err == nil && setting != nil {
			sessionConfig = jsonutil.JSONToMap(setting.SessionConfig)
			mfaConfig = jsonutil.JSONToMap(setting.MFAConfig)
		}
	}

	policy, err := secpolicy.ResolveEffectiveSessionPolicy(sessionConfig, mfaConfig, oauthClientOverrides(client))
	if err != nil {
		slog.WarnContext(ctx, "oauth: session policy resolution failed, falling back to defaults", "error", err)
		policy, _ = secpolicy.ResolveEffectiveSessionPolicy(nil, nil, oauthClientOverrides(client))
	}
	return policy
}

func oauthEffectiveTokenPolicy(ctx context.Context, repo secpolicy.SecuritySettingRepository, client *Client) secpolicy.EffectiveTokenPolicy {
	var tokenConfig map[string]any

	if repo != nil && client != nil && client.TenantID > 0 {
		if setting, err := repo.FindByTenantID(ctx, client.TenantID); err == nil && setting != nil {
			tokenConfig = jsonutil.JSONToMap(setting.TokenConfig)
		}
	}

	policy, err := secpolicy.ResolveEffectiveTokenPolicy(tokenConfig, oauthClientOverrides(client))
	if err != nil {
		slog.WarnContext(ctx, "oauth: token policy resolution failed, falling back to defaults", "error", err)
		policy, _ = secpolicy.ResolveEffectiveTokenPolicy(nil, oauthClientOverrides(client))
	}
	// clock_skew_leeway_seconds is advisory for external resource servers only;
	// this server validates its own tokens with a fixed small leeway and never a
	// per-tenant global. See platformjwt.tokenValidationLeeway.
	return policy
}

func oauthClientOverrides(client *Client) secpolicy.SecuritySettingClientOverrides {
	if client == nil {
		return secpolicy.SecuritySettingClientOverrides{}
	}
	return secpolicy.SecuritySettingClientOverrides{
		AccessTokenTTL:         client.AccessTokenTTL,
		RefreshTokenTTL:        client.RefreshTokenTTL,
		SessionIdleTimeout:     client.SessionIdleTimeout,
		SessionAbsoluteTimeout: client.SessionAbsoluteTimeout,
		RequiredACR:            client.RequiredACR,
		RequirePKCE:            client.RequirePKCE,
		PublicClient:           isPublicOAuthClient(client),
	}
}

// isPublicOAuthClient reports whether a client presents no credential at the
// token endpoint, either because its type cannot hold one (SPA, native/mobile)
// or because it is registered with token_endpoint_auth_method "none".
//
// Both conditions matter independently: the type is what the registry validates
// against, but authenticateOAuthClient short-circuits on the auth method, and a
// client configured "none" performs no credential check at redemption whatever
// its declared type. Either way the authorization code is the only secret in the
// flow, so PKCE has to be mandatory (RFC 9700 §2.1.1).
func isPublicOAuthClient(client *Client) bool {
	if client == nil {
		return false
	}
	return clientpkg.IsPublicClientType(client.ClientType) ||
		client.TokenEndpointAuthMethod == TokenAuthMethodNone
}

// oauthAccessTokenOptions is the base for every access token an OAuth token
// endpoint issues. It marks the token as handed to a client, so the token can
// never act as the user's hosted login session (OAU-001).
// userRoles are the user's role names for the `roles` claim; nil when there is
// no user (client_credentials) or none is loaded.
func oauthAccessTokenOptions(ctx context.Context, repo secpolicy.SecuritySettingRepository, client *Client, userRoles []string) *jwt.AccessTokenOptions {
	opts := &jwt.AccessTokenOptions{ExtraClaims: map[string]any{middleware.OAuthIssuedClaim: true}}
	sessionPolicy := oauthEffectiveSessionPolicy(ctx, repo, client)
	tokenPolicy := oauthEffectiveTokenPolicy(ctx, repo, client)
	if sessionPolicy.AccessTokenTTLSeconds > 0 {
		opts.AccessTokenTTL = time.Duration(sessionPolicy.AccessTokenTTLSeconds) * time.Second
	}
	if tokenPolicy.SigningAlgorithm != "" {
		opts.SigningAlgorithm = tokenPolicy.SigningAlgorithm
	}
	for _, claim := range tokenPolicy.AdditionalAccessTokenClaims {
		switch claim {
		// tenant_id is not policy-driven on access tokens: the minter stamps it
		// on every one (ARC-022).
		case "roles":
			// Offered in the console and on by default, but never stamped on
			// an access token before (TOK-022). Same source as the ID token.
			if len(userRoles) > 0 {
				opts.ExtraClaims["roles"] = userRoles
			}
		}
	}
	return opts
}

func oauthAccessTokenExpiresIn(ctx context.Context, repo secpolicy.SecuritySettingRepository, client *Client) int64 {
	policy := oauthEffectiveSessionPolicy(ctx, repo, client)
	if policy.AccessTokenTTLSeconds > 0 {
		return int64(policy.AccessTokenTTLSeconds)
	}
	return int64(jwt.AccessTokenTTL.Seconds())
}
