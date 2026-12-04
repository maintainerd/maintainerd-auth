package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

// oauthBrokerProviderResolver bridges idp.FederationService.ResolveBrokerProvider
// to the oauth.BrokerProviderResolver consumer interface.
type oauthBrokerProviderResolver struct {
	federation idp.FederationService
}

func (r *oauthBrokerProviderResolver) ResolveBrokerProvider(ctx context.Context, idpIdentifier string) (*oauth.BrokerProvider, error) {
	info, err := r.federation.ResolveBrokerProvider(ctx, idpIdentifier)
	if err != nil {
		return nil, err
	}
	return &oauth.BrokerProvider{
		AuthorizationEndpoint: info.AuthorizationEndpoint,
		ClientID:              info.ClientID,
		Scopes:                info.Scopes,
	}, nil
}

func (r *oauthBrokerProviderResolver) BrokerSAMLRequestURL(ctx context.Context, idpIdentifier, brokerState string) (string, error) {
	return r.federation.BrokerSAMLRequestURL(ctx, idpIdentifier, brokerState)
}

// oauthBrokerCallbackResolver bridges idp.FederationService.ResolveBrokerUser
// to the oauth.BrokerCallbackResolver consumer interface.
type oauthBrokerCallbackResolver struct {
	federation idp.FederationService
}

func (r *oauthBrokerCallbackResolver) ResolveBrokerUser(ctx context.Context, idpID int64, code, pkceVerifier, nonce, redirectURI string, clientID int64, mfaPending bool) (*oauth.BrokerResolvedUser, error) {
	info, err := r.federation.ResolveBrokerUser(ctx, idpID, code, pkceVerifier, nonce, redirectURI, clientID, mfaPending)
	if err != nil {
		return nil, err
	}
	return &oauth.BrokerResolvedUser{
		UserID:              info.UserID,
		UserUUID:            info.UserUUID,
		IdentitySub:         info.IdentitySub,
		SessionID:           info.SessionID,
		UpstreamSID:         info.UpstreamSID,
		AccountLinkToken:    info.AccountLinkToken,
		AccountLinkProvider: info.AccountLinkProvider,
		AccountLinkEmail:    info.AccountLinkEmail,
	}, nil
}

// oauthBrokerMFAChallenger bridges authn.LoginService.FederatedMFAChallenge to
// the oauth.BrokerMFAChallenger consumer interface (OAU-006).
type oauthBrokerMFAChallenger struct {
	login authn.LoginService
}

func (c *oauthBrokerMFAChallenger) FederatedMFAChallenge(ctx context.Context, userID int64, clientUUID uuid.UUID, tenantID int64, identityProviderID int64, upstreamSID string) (*oauth.BrokerMFAChallenge, error) {
	resp, err := c.login.FederatedMFAChallenge(ctx, userID, clientUUID, tenantID, identityProviderID, upstreamSID)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.MFAChallengeToken == nil {
		return nil, apperror.NewInternal("federated MFA challenge was not issued", nil)
	}
	return &oauth.BrokerMFAChallenge{
		Token:          *resp.MFAChallengeToken,
		AllowedMethods: resp.MFAAllowedMethods,
		TOTPDigits:     resp.MFATOTPDigits,
	}, nil
}

// accountLinkVerifierAdapter bridges authn.AccountLinkRequestRepository to the
// oauth.AccountLinkVerifier consumer interface.
type accountLinkVerifierAdapter struct {
	repo authn.AccountLinkRequestRepository
}

func (a *accountLinkVerifierAdapter) FindConfirmedLink(ctx context.Context, token string) (int64, bool, error) {
	req, err := a.repo.FindByToken(ctx, token)
	if err != nil || req == nil {
		return 0, false, err
	}
	// Must be confirmed AND still within its TTL. A confirmed-but-expired token
	// was previously usable indefinitely; treat an expired confirmation as not
	// found so a stale capability cannot be redeemed.
	if req.Status != "confirmed" || req.IsExpired() {
		return 0, false, nil
	}
	return req.ExistingUserID, true, nil
}

// BindLinkToBrowser stores the broker sign-in's binding hash on the pending
// link request (IDP-003).
func (a *accountLinkVerifierAdapter) BindLinkToBrowser(ctx context.Context, token, bindingHash string) error {
	return a.repo.BindToBrowser(ctx, token, bindingHash)
}

// ConsumeConfirmedLink marks a confirmed link token used so it is single-use at
// the broker-resume step. Returns true when THIS call performed the transition
// (RowsAffected 1); false means it was already used/expired — the caller treats
// that as a replay and refuses.
func (a *accountLinkVerifierAdapter) ConsumeConfirmedLink(ctx context.Context, token string) (bool, error) {
	req, err := a.repo.FindByToken(ctx, token)
	if err != nil || req == nil {
		return false, err
	}
	affected, err := a.repo.MarkUsed(ctx, req.AccountLinkRequestID, time.Now())
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

// oauthUpstreamTokenExchanger bridges idp.FederationService.ExchangeUpstreamToken
// to the oauth.UpstreamTokenExchanger consumer interface (IDP-029).
type oauthUpstreamTokenExchanger struct {
	federation idp.FederationService
}

func (e *oauthUpstreamTokenExchanger) ExchangeUpstreamToken(ctx context.Context, in oauth.UpstreamTokenExchangeInput) (*oauth.UpstreamTokenExchangeResult, error) {
	res, err := e.federation.ExchangeUpstreamToken(ctx, idp.UpstreamTokenExchangeInput{
		ProviderIdentifier: in.ProviderIdentifier,
		SubjectToken:       in.SubjectToken,
		SubjectTokenType:   in.SubjectTokenType,
		ClientID:           in.ClientID,
		Audience:           in.Audience,
		Resource:           in.Resource,
	})
	if err != nil {
		return nil, err
	}
	return &oauth.UpstreamTokenExchangeResult{AccessToken: res.AccessToken, ExpiresIn: res.ExpiresIn}, nil
}
