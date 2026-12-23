package oauth

import (
	"context"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

// frontchannelParticipantsQuery finds the front-channel logout URIs of the
// relying parties a session authenticated to (they hold a code or refresh
// token minted from it), as participantsQuery does for back-channel logout.
const frontchannelParticipantsQuery = `SELECT DISTINCT c.frontchannel_logout_uri
FROM (
	SELECT client_id FROM oauth_refresh_tokens WHERE user_session_uuid = ?
	UNION
	SELECT client_id FROM oauth_authorization_codes WHERE user_session_uuid = ?
) t
JOIN clients c ON c.client_id = t.client_id
WHERE c.frontchannel_logout_uri IS NOT NULL AND c.frontchannel_logout_uri <> ''
  AND c.status = 'active' AND c.deleted_at IS NULL`

// FrontchannelLogoutURIs implements OAuthSessionService (OpenID Connect
// Front-Channel Logout 1.0 §2-§4). It is called before EndSession ends the
// session. Each URI carries iss and sid, so an RP can tell which session to
// end (Keycloak's "front channel logout session required", on by default).
func (s *oauthSessionService) FrontchannelLogoutURIs(ctx context.Context, req OAuthEndSessionRequestDTO) []string {
	if s.db == nil || req.IDTokenHint == "" {
		return nil
	}
	claims, err := oauthSessionValidateIDTokenHint(ctx, req.IDTokenHint)
	if err != nil || claims["token_type"] != jwt.TokenTypeID {
		return nil
	}
	if !s.clientInRequestTenant(ctx, idTokenAudience(claims)) {
		return nil // another tenant's hint ends nothing here (MTN-023)
	}
	sid, _ := claims["sid"].(string)
	sessionUUID, err := uuid.Parse(sid)
	if err != nil {
		return nil
	}
	var raw []string
	if err := s.db.WithContext(ctx).Raw(frontchannelParticipantsQuery, sessionUUID, sessionUUID).Scan(&raw).Error; err != nil {
		return nil
	}
	issuer := strings.TrimRight(config.AppPublicHostname, "/")
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		// Same rule as back-channel delivery: https, http only on loopback.
		if !isDeliverableLogoutURI(r) {
			continue
		}
		u, err := url.Parse(strings.TrimSpace(r))
		if err != nil {
			continue
		}
		q := u.Query()
		q.Set("iss", issuer)
		q.Set("sid", sid)
		u.RawQuery = q.Encode()
		out = append(out, u.String())
	}
	return out
}
