package oauth

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

type OAuthIntrospectionGRPCHandler struct {
	authv1.UnimplementedOAuthIntrospectionServiceServer
	svc OAuthTokenService
}

func NewOAuthIntrospectionGRPCHandler(svc OAuthTokenService) *OAuthIntrospectionGRPCHandler {
	return &OAuthIntrospectionGRPCHandler{svc: svc}
}

func (h *OAuthIntrospectionGRPCHandler) Introspect(ctx context.Context, req *authv1.IntrospectRequest) (*authv1.IntrospectResponse, error) {
	// The caller is the client of the bearer the gRPC interceptor verified.
	// Passing no client at all failed client authentication, so every token
	// came back inactive (TOK-007).
	clientID := ""
	if claims := middleware.JWTClaimsFromContext(ctx); claims != nil {
		clientID = claims.ClientID
	}
	result, oerr := h.svc.IntrospectAsClient(ctx, OAuthIntrospectRequestDTO{
		Token:         req.GetToken(),
		TokenTypeHint: req.GetTokenTypeHint(),
	}, clientID)
	// An unknown or foreign token is already Active:false (RFC 7662 §2.2). An
	// error is the caller's or the server's fault, answered with the same class
	// the REST twin answers (ARC-006), not disguised as an inactive token.
	if oerr != nil {
		return nil, apperror.ToGRPCError(oerr)
	}
	return &authv1.IntrospectResponse{
		Active:        result.Active,
		Scope:         result.Scope,
		OauthClientId: result.ClientID,
		Username:      result.Username,
		TokenType:     result.TokenType,
		Exp:           result.Exp,
		Iat:           result.Iat,
		Sub:           result.Sub,
		Aud:           result.Aud,
		Iss:           result.Iss,
		Jti:           result.Jti,
	}, nil
}
