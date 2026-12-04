package app

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/federation"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// federation.ExchangeAuditor ← oauth.OAuthTokenExchangeRepository
//
// The federation package records every successful workload token exchange in
// oauth_token_exchanges (section 3.20) via this adapter, so it never imports
// the oauth domain.
// ---------------------------------------------------------------------------

type federationExchangeAuditor struct {
	repo oauth.OAuthTokenExchangeRepository
}

func newFederationExchangeAuditor(repo oauth.OAuthTokenExchangeRepository) *federationExchangeAuditor {
	return &federationExchangeAuditor{repo: repo}
}

func (a *federationExchangeAuditor) RecordExchange(ctx context.Context, entry federation.ExchangeAuditEntry) error {
	if a.repo == nil {
		return nil
	}
	return a.repo.Record(ctx, &oauth.OAuthTokenExchange{
		TenantID:           entry.TenantID,
		ActorClientID:      entry.ActorClientID,
		SubjectTokenType:   entry.SubjectTokenType,
		RequestedTokenType: entry.RequestedTokenType,
		ExchangeType:       entry.ExchangeType,
		Scope:              entry.Scopes,
		IssuedJTI:          entry.IssuedJTI,
		IPAddress:          entry.IPAddress,
	})
}

// ---------------------------------------------------------------------------
// federation.ClientAudienceVerifier ← oauth.VerifyClientAudience
// ---------------------------------------------------------------------------

type federationAudienceVerifier struct{ db *gorm.DB }

func (v federationAudienceVerifier) VerifyClientAudience(tenantID, clientID int64, target string) error {
	if oerr := oauth.VerifyClientAudience(v.db, tenantID, clientID, target); oerr != nil {
		return oerr
	}
	return nil
}

// ---------------------------------------------------------------------------
// federation.AccessTokenLifetime ← secpolicy.ResolveEffectiveSessionPolicy
// ---------------------------------------------------------------------------

type federationAccessTokenLifetime struct {
	repo secpolicy.SecuritySettingRepository
}

func (l federationAccessTokenLifetime) AccessTokenTTLSeconds(ctx context.Context, tenantID int64, clientTTL *int) int {
	var session, mfa map[string]any
	if setting, err := l.repo.FindByTenantID(ctx, tenantID); err == nil && setting != nil {
		session = jsonutil.JSONToMap(setting.SessionConfig)
		mfa = jsonutil.JSONToMap(setting.MFAConfig)
	}
	overrides := secpolicy.SecuritySettingClientOverrides{AccessTokenTTL: clientTTL}
	policy, err := secpolicy.ResolveEffectiveSessionPolicy(session, mfa, overrides)
	if err != nil {
		policy, _ = secpolicy.ResolveEffectiveSessionPolicy(nil, nil, overrides)
	}
	return policy.AccessTokenTTLSeconds
}

// ---------------------------------------------------------------------------
// oauth.WorkloadIdentityExchanger ← federation.WorkloadIdentityFederationService
//
// The oauth token endpoint delegates workload identity federation exchanges to
// the federation service through this adapter, so the oauth domain never
// imports the federation domain.
// ---------------------------------------------------------------------------

type oauthWorkloadIdentityExchanger struct {
	service federation.WorkloadIdentityFederationService
}

func newOAuthWorkloadIdentityExchanger(service federation.WorkloadIdentityFederationService) *oauthWorkloadIdentityExchanger {
	return &oauthWorkloadIdentityExchanger{service: service}
}

func (a *oauthWorkloadIdentityExchanger) ExchangeWorkloadToken(ctx context.Context, in oauth.WorkloadTokenExchangeInput) (*oauth.WorkloadTokenExchangeResult, *apperror.OAuthError) {
	result, oerr := a.service.ExchangeWorkloadToken(ctx, federation.WorkloadExchangeInput{
		ClientID:     in.ClientID,
		SubjectToken: in.SubjectToken,
		Scope:        in.Scope,
		Audience:     in.Audience,
		Resource:     in.Resource,
		IPAddress:    in.IPAddress,
	})
	if oerr != nil {
		return nil, oerr
	}
	if result == nil {
		return nil, nil
	}
	return &oauth.WorkloadTokenExchangeResult{
		AccessToken:     result.AccessToken,
		IssuedTokenType: result.IssuedTokenType,
		TokenType:       result.TokenType,
		ExpiresIn:       result.ExpiresIn,
		Scope:           result.Scope,
	}, nil
}
