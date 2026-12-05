package iam

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// errDelegatedDecision answers a decision request about another tenant.
const errDelegatedDecision = "cross-tenant decisions are not supported: the decision is always evaluated in the caller's tenant; omit tenant_id"

// AuthorizationHandler exposes service-to-service bundle distribution and PDP checks.
type AuthorizationHandler struct {
	service ServiceAuthorizationService
}

func NewAuthorizationHandler(service ServiceAuthorizationService) *AuthorizationHandler {
	return &AuthorizationHandler{service: service}
}

func (h *AuthorizationHandler) PolicyBundle(w http.ResponseWriter, r *http.Request) {
	identity, ok := serviceIdentityFromRequest(r)
	if !ok {
		resp.Error(w, http.StatusUnauthorized, "Service token required")
		return
	}

	bundle, etag, err := h.service.PolicyBundle(r.Context(), identity)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to resolve policy bundle", err)
		return
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "max-age=30")
	resp.Success(w, bundle, "Policy bundle fetched successfully")
}

func (h *AuthorizationHandler) Authorize(w http.ResponseWriter, r *http.Request) {
	var req AuthzRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	// A resource that claims the MRN scheme but cannot be parsed is a malformed
	// QUESTION, refused as a validation error before any evaluation. It must
	// never fall through to legacy flat-string matching: the "mrn:" prefix is a
	// commitment to the MRN grammar, and matching a half-formed MRN under glob
	// semantics would answer a question the caller did not ask. (The evaluator
	// refuses these too — this is the transport-level half of failing closed.)
	if trimmed := strings.TrimSpace(req.Resource); mrn.IsMRN(trimmed) {
		if _, err := mrn.Parse(trimmed); err != nil {
			resp.Error(w, http.StatusBadRequest, "Requested resource is not a valid MRN", err.Error())
			return
		}
	}
	// The caller supplies only the QUESTION (action + resource). Principal and
	// tenant are taken from the signed token and overwrite whatever the body said.
	//
	// This route runs JWTAuthMiddleware only — no UserContextMiddleware — so
	// AuthFromRequest().Tenant was always nil and the previous conditional override
	// never fired. Both fields were therefore mass-assignable from the request body,
	// letting any valid token probe allow/deny against any principal in any tenant.
	claims := middleware.JWTClaimsFromRequest(r)
	if claims == nil {
		resp.Error(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	// A delegated token's answer must be bounded by the delegating user, whom
	// this route does not resolve; gRPC Authorize does (IAM-019).
	if claims.Actor != "" {
		resp.Error(w, http.StatusForbidden, "Delegated (act) tokens are decided by gRPC Authorize, which bounds the answer by the delegating user")
		return
	}
	bodyPrincipal, bodyTenantID := strings.TrimSpace(req.Principal), req.TenantID
	req.Principal = authorizationPrincipal(claims)
	req.TenantID = claims.TenantID
	if scope := tenancy.FromContext(r.Context()); scope != nil {
		req.TenantID = scope.TenantID
	}
	// Another tenant is never answerable (IAM-009); the question stays in the
	// caller's tenant.
	if bodyTenantID != 0 && bodyTenantID != req.TenantID {
		resp.Error(w, http.StatusBadRequest, errDelegatedDecision)
		return
	}
	if req.Principal == "" {
		resp.Error(w, http.StatusForbidden, "This token has no principal to authorize")
		return
	}
	if req.TenantID == 0 {
		// A tenant-less decision would be evaluated against whichever tenant's
		// policies happened to be found first.
		resp.Error(w, http.StatusForbidden, "This token is not bound to a tenant")
		return
	}
	caller := req.Principal
	principal, err := decisionQueryPrincipal(r.Context(), h.service, claims, caller, bodyPrincipal, req.PrincipalType, req.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Authorization decision could not be evaluated", err)
		return
	}
	req.Principal = principal

	decision := h.service.Authorize(r.Context(), req)
	if decision.Unavailable {
		resp.Error(w, http.StatusServiceUnavailable, "Authorization decision could not be evaluated")
		return
	}
	auditDecisionQuery(r.Context(), caller, req, decision)
	resp.Success(w, decision, "Authorization decision evaluated")
}

// permDecisionQuery lets a caller ask the PDP about ANOTHER principal (IAM-008),
// the AWS iam:SimulatePrincipalPolicy / Verified Permissions model: asking is
// itself a PDP decision on the caller's own policy, for the target principal's
// MRN (mrn:auth:<tenant>::service/<name>), so a policy can scope who may be
// asked about.
const permDecisionQuery = "policy:decision:query"

var (
	errDecisionQueryForbidden = apperror.NewForbidden("this caller may not query decisions for that principal (needs " + permDecisionQuery + " on its MRN)")
	errDecisionUnavailable    = apperror.NewServiceUnavailable("Authorization decision could not be evaluated")
)

// decisionQueryPrincipal resolves whose question this is. Empty or the caller's
// own name is the caller. Another service principal of the same tenant is
// answered only when the caller holds permDecisionQuery on that principal's
// MRN; a delegated (act) token never asks about others.
//
// A user principal (principalType "user", requested = the user uuid) is always
// another principal: it needs permDecisionQuery on mrn:auth:<tenant>::user/<uuid>.
func decisionQueryPrincipal(ctx context.Context, svc ServiceAuthorizationService, claims *middleware.JWTClaims, caller, requested, principalType string, tenantID int64) (string, error) {
	requested = strings.TrimSpace(requested)
	resourceType := "service/"
	switch principalType {
	case "", PrincipalTypeService:
		if requested == "" || requested == caller {
			return caller, nil
		}
	case PrincipalTypeUser:
		u, err := uuid.Parse(requested)
		if err != nil {
			return "", apperror.NewValidation("a user principal must be the user's uuid")
		}
		requested, resourceType = u.String(), "user/"
	default:
		return "", apperror.NewValidation("principal_type must be \"service\" or \"user\"")
	}
	if claims.Actor != "" {
		return "", errDecisionQueryForbidden
	}
	resource := mrn.MRN{Service: "auth", Tenant: claims.ProviderID, ResourcePath: resourceType + requested}.String()
	if _, err := mrn.Parse(resource); err != nil {
		return "", apperror.NewValidation("principal cannot be addressed as an MRN: " + err.Error())
	}
	q := svc.Authorize(ctx, AuthzRequest{Principal: caller, Action: permDecisionQuery, Resource: resource, TenantID: tenantID})
	if q.Unavailable {
		return "", errDecisionUnavailable
	}
	if !q.Allowed {
		return "", errDecisionQueryForbidden
	}
	return requested, nil
}

// auditDecisionQuery records a decision asked about another principal: who
// asked, about whom, and the answer.
func auditDecisionQuery(ctx context.Context, caller string, req AuthzRequest, d Decision) {
	if req.Principal == caller {
		return
	}
	// tenant_id is an int64, so it cannot carry CR/LF; the strings are sanitised.
	slog.InfoContext(ctx, "pdp decision queried for another principal",
		"caller", logging.Sanitize(caller), "principal", logging.Sanitize(req.Principal),
		"principal_type", logging.Sanitize(req.PrincipalType), "action", logging.Sanitize(req.Action),
		"resource", logging.Sanitize(req.Resource), "tenant_id", req.TenantID, "allowed", d.Allowed,
		"matched_statements", d.MatchedStatements, "policy_version", d.PolicyVersion)
}

// requireSelfAudience admits only a token the client asked for itself
// (aud == client_id). A token minted for another API (RFC 8707) is that API's
// credential; accepting it here would let the API replay it as the caller.
// Same rule as the gRPC surface and RequireManagementClient.
func requireSelfAudience(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c := middleware.JWTClaimsFromRequest(r); c == nil || c.Audience == "" || c.Audience != c.ClientID {
			resp.Error(w, http.StatusUnauthorized, "This token was issued for another audience")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authorizationPrincipal is the token's `svc` claim, the one service-principal
// derivation (the gRPC interceptor uses the same). `sub` is never a fallback: on
// a service token it is the client identifier, and reading it as a service name
// handed a client the policies of any service that happened to share its name.
func authorizationPrincipal(claims *middleware.JWTClaims) string {
	return claims.Service
}

func serviceIdentityFromRequest(r *http.Request) (ServiceIdentity, bool) {
	claims := middleware.JWTClaimsFromRequest(r)
	// Delegated tokens (act) get no bundle; see serviceIdentityFromContext.
	if claims == nil || claims.Actor != "" {
		return ServiceIdentity{}, false
	}
	serviceName := authorizationPrincipal(claims)
	if serviceName == "" {
		return ServiceIdentity{}, false
	}
	identity := ServiceIdentity{ServiceName: serviceName, ClientID: claims.ClientID}
	// Tenant comes from the signed `tenant_id` claim. This route does not run
	// UserContextMiddleware, so AuthFromRequest().Tenant is nil here and relying on
	// it left the tenant at 0 — which selected the unscoped principal lookup.
	identity.TenantID = claims.TenantID
	if scope := tenancy.FromContext(r.Context()); scope != nil {
		identity.TenantID = scope.TenantID
	}
	return identity, true
}
