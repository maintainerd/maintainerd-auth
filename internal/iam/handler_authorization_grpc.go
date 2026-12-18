package iam

import (
	"context"
	"strings"

	authv1 "github.com/maintainerd/maintainerd-auth/api/gen/maintainerd/auth/v1"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

type AuthorizationGRPCHandler struct {
	authv1.UnimplementedAuthorizationServiceServer
	authorizationService ServiceAuthorizationService
}

func NewAuthorizationGRPCHandler(authorizationService ServiceAuthorizationService) *AuthorizationGRPCHandler {
	return &AuthorizationGRPCHandler{authorizationService: authorizationService}
}

func (h *AuthorizationGRPCHandler) Authorize(ctx context.Context, req *authv1.AuthorizeRequest) (*authv1.AuthorizeResponse, error) {
	// The caller supplies only the QUESTION (action + resource). Principal and
	// tenant come from the signed token, matching the REST twin — a body-supplied
	// principal lets any valid token probe allow/deny against any principal.
	//
	// The request message carries no tenant at all, so TenantID stayed 0 and
	// PolicyBundle short-circuited on its tenant guard: every call, legitimate or
	// not, answered "principal bundle unavailable".
	claims := middleware.JWTClaimsFromContext(ctx)
	if claims == nil {
		return nil, apperror.ToGRPCError(apperror.NewUnauthorized("authentication required"))
	}
	principal := authorizationPrincipal(claims)
	if principal == "" {
		return nil, apperror.ToGRPCError(apperror.NewForbidden("this token has no principal to authorize"))
	}
	tenantID := claims.TenantID
	if scope := tenancy.FromContext(ctx); scope != nil {
		tenantID = scope.TenantID
	}
	if tenantID == 0 {
		// A tenant-less decision would be evaluated against whichever tenant's
		// policies happened to be found first.
		return nil, apperror.ToGRPCError(apperror.NewForbidden("this token is not bound to a tenant"))
	}
	// Transport parity with the REST twin: a resource claiming the MRN scheme
	// that cannot be parsed is a malformed question, refused as a validation
	// error rather than evaluated — it must never fall through to legacy
	// flat-string matching.
	if trimmed := strings.TrimSpace(req.GetResource()); mrn.IsMRN(trimmed) {
		if _, err := mrn.Parse(trimmed); err != nil {
			return nil, apperror.ToGRPCError(apperror.NewValidation("requested resource is not a valid MRN: " + err.Error()))
		}
	}

	// Asking about another principal of this tenant is itself authorized
	// (IAM-008, permDecisionQuery); otherwise the answer is about the caller.
	caller := principal
	principal, err := decisionQueryPrincipal(ctx, h.authorizationService, claims, caller, req.GetPrincipal(), req.GetPrincipalType(), tenantID)
	if err != nil {
		return nil, apperror.ToGRPCError(err)
	}

	authzReq := AuthzRequest{
		Principal:     principal,
		PrincipalType: req.GetPrincipalType(),
		Action:        req.GetAction(),
		Resource:      req.GetResource(),
		TenantID:      tenantID,
	}
	decision := h.authorizationService.Authorize(ctx, authzReq)
	if decision.Unavailable {
		return nil, apperror.ToGRPCError(errDecisionUnavailable)
	}
	auditDecisionQuery(ctx, caller, authzReq, decision)
	// Delegated token (act, IAM-019): the actor service's policy decided above,
	// and the delegating user must hold the action too. The interceptor resolved
	// that user from the token; without one, deny.
	if claims.Actor != "" && decision.Allowed {
		auth := middleware.AuthFromContext(ctx)
		if auth == nil || auth.User == nil || !middleware.UserHasPermission(auth.User, req.GetAction()) {
			return &authv1.AuthorizeResponse{Allowed: false, Reason: "the delegating user does not hold this action"}, nil
		}
	}
	return &authv1.AuthorizeResponse{Allowed: decision.Allowed, Reason: decision.Reason,
		PolicyVersion: decision.PolicyVersion, MatchedStatements: decision.MatchedStatements}, nil
}

// GetMyPolicyBundle serves the calling service's bundle on the runtime surface,
// so a runtime-only instance (GRPC_ENABLED without the control plane) offers
// local evaluation next to the PDP (IAM-031).
func (h *AuthorizationGRPCHandler) GetMyPolicyBundle(ctx context.Context, req *authv1.AuthorizationServiceGetMyPolicyBundleRequest) (*authv1.AuthorizationServiceGetMyPolicyBundleResponse, error) {
	bundle, etag, notModified, err := myPolicyBundle(ctx, h.authorizationService, req.GetIfNoneMatch())
	if err != nil {
		return nil, err
	}
	return &authv1.AuthorizationServiceGetMyPolicyBundleResponse{Bundle: bundle, Etag: etag, NotModified: notModified}, nil
}
