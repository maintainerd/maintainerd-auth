package idp

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// idpCallbackURL returns the OAuth2/OIDC redirect URI to register in the upstream
// provider for this IdP. It MUST match the URL the broker actually sends
// (internal/oauth buildBrokerCallbackURL): APP_PUBLIC_HOSTNAME +
// /api/v1/oauth/callback/{identifier}. Empty for SAML (which uses an ACS URL,
// not this OAuth callback) or when the identifier is unknown.
func idpCallbackURL(providerType, identifier string) string {
	if identifier == "" || providerType == shared.IDPTypeSAML {
		return ""
	}
	return strings.TrimRight(config.AppPublicHostname, "/") + "/api/v1/oauth/callback/" + url.PathEscape(identifier)
}

type IdentityProviderHandler struct {
	idpService  IdentityProviderService
	auditLogger auditlog.ManagementAuditLogger
}

func NewIdentityProviderHandler(idpService IdentityProviderService) *IdentityProviderHandler {
	return &IdentityProviderHandler{idpService: idpService}
}

func (h *IdentityProviderHandler) SetAuditLogger(l auditlog.ManagementAuditLogger) { h.auditLogger = l }

// redactedSecretPlaceholder replaces the plaintext client secret in audit
// payloads so it is never persisted to the audit log.
const redactedSecretPlaceholder = "***REDACTED***"

// redactUpdateSecret returns a copy of the update request safe to record in the
// audit "Changes" payload: the write-only client secret is masked when present.
// The persisted value is unaffected — the service already applies write-only
// secret semantics.
func redactUpdateSecret(req IdentityProviderUpdateRequestDTO) IdentityProviderUpdateRequestDTO {
	if req.ProviderClientSecret != "" {
		req.ProviderClientSecret = redactedSecretPlaceholder
	}
	return req
}

func (h *IdentityProviderHandler) logAudit(r *http.Request, tenantID int64, actorUserID *int64, action, resourceType, resourceID string, resourceUUID *uuid.UUID, changes, outcome string) {
	if h.auditLogger == nil {
		return
	}
	_ = h.auditLogger.Log(r.Context(), auditlog.LogEntry{
		TenantID:     tenantID,
		ActorUserID:  actorUserID,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		ResourceUUID: resourceUUID,
		Changes:      changes,
		Outcome:      outcome,
	})
}

// Get identity provider with pagination
func (h *IdentityProviderHandler) Get(w http.ResponseWriter, r *http.Request) {
	// Get tenant from context
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	// Parse query parameters
	q := r.URL.Query()

	// Parse pagination

	// Parse bools safely
	var isDefault, isSystem *bool
	if v := q.Get("is_default"); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err == nil {
			isDefault = &parsed
		}
	}
	if v := q.Get("is_system"); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err == nil {
			isSystem = &parsed
		}
	}

	// Parse status (comma-separated values)
	var status []string
	if statusParam := q.Get("status"); statusParam != "" {
		status = strings.Split(strings.ReplaceAll(statusParam, " ", ""), ",")
	}

	// Parse provider (comma-separated values)
	var provider []string
	if providerParam := q.Get("provider"); providerParam != "" {
		provider = strings.Split(strings.ReplaceAll(providerParam, " ", ""), ",")
	}

	// Build request DTO
	reqParams := IdentityProviderFilterDTO{
		Search:               ptr.PtrOrNil(q.Get("search")),
		Name:                 ptr.PtrOrNil(q.Get("name")),
		DisplayName:          ptr.PtrOrNil(q.Get("display_name")),
		Provider:             provider,
		ProviderType:         ptr.PtrOrNil(q.Get("provider_type")),
		Identifier:           ptr.PtrOrNil(q.Get("identifier")),
		Status:               status,
		IsDefault:            isDefault,
		IsSystem:             isSystem,
		PaginationRequestDTO: pagination.ParseQuery(r),
	}

	if err := reqParams.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Build permission filter
	idpFilter := IdentityProviderServiceGetFilter{
		Search:       reqParams.Search,
		Name:         reqParams.Name,
		DisplayName:  reqParams.DisplayName,
		Provider:     reqParams.Provider,
		ProviderType: reqParams.ProviderType,
		Identifier:   reqParams.Identifier,
		TenantID:     tenant.TenantID,
		Status:       reqParams.Status,
		IsDefault:    reqParams.IsDefault,
		IsSystem:     reqParams.IsSystem,
		Page:         reqParams.Page,
		Limit:        reqParams.Limit,
		SortBy:       reqParams.SortBy,
		SortOrder:    reqParams.SortOrder,
	}

	// Fetch permissions
	result, err := h.idpService.Get(r.Context(), idpFilter)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch identity providers", err)
		return
	}

	// Map results to DTO (list response without config and tenant)
	rows := make([]IdentityProviderResponseDTO, len(result.Data))
	for i, r := range result.Data {
		rows[i] = toIdpListResponseDTO(r)
	}

	// Build response data
	response := PaginatedResponseDTO[IdentityProviderResponseDTO]{
		Rows:       rows,
		Total:      result.Total,
		Page:       result.Page,
		Limit:      result.Limit,
		TotalPages: result.TotalPages,
	}

	resp.Success(w, response, "Identity providers fetched successfully")
}

// Get identity provider by UUID
func (h *IdentityProviderHandler) GetByUUID(w http.ResponseWriter, r *http.Request) {
	// Get tenant context
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	idpUUID, err := uuid.Parse(chi.URLParam(r, "identity_provider_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid identity provider UUID")
		return
	}

	idp, err := h.idpService.GetByUUID(r.Context(), idpUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Identity provider not found", err)
		return
	}

	dtoRes := toIdpDetailResponseDTO(*idp)

	resp.Success(w, dtoRes, "Identity provider fetched successfully")
}

// Create identity provider
func (h *IdentityProviderHandler) Create(w http.ResponseWriter, r *http.Request) {
	// Get authentication context
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	var req IdentityProviderCreateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	idp, err := h.idpService.Create(r.Context(), IdentityProviderCreateInput{
		Name:                 req.Name,
		DisplayName:          req.DisplayName,
		Provider:             req.Provider,
		ProviderType:         req.ProviderType,
		Issuer:               req.Issuer,
		ProviderClientID:     req.ProviderClientID,
		ProviderClientSecret: req.ProviderClientSecret,
		AllowJITProvisioning: req.AllowJITProvisioning,
		AllowRegistration:    req.AllowRegistration,
		AllowTokenFederation: req.AllowTokenFederation,
		AllowTokenExchange:   req.AllowTokenExchange,
		AllowedAudiences:     req.AllowedAudiences,
		EmailDomains:         req.EmailDomains,
		Config:               req.Config,
		Status:               req.Status,
		TenantUUID:           tenant.TenantUUID.String(),
		TenantID:             tenant.TenantID,
		ActorUserUUID:        user.UserUUID,
	})
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to create identity provider", err)
		return
	}

	dtoRes := toIdpDetailResponseDTO(*idp)

	changesJSON, _ := json.Marshal(map[string]any{"after": dtoRes})
	idpUUIDVal := idp.IdentityProviderUUID
	h.logAudit(r, tenant.TenantID, &user.UserID, "identity_provider.create", "identity_provider", idpUUIDVal.String(), &idpUUIDVal, string(changesJSON), "success")

	resp.Created(w, dtoRes, "Identity provider created successfully")
}

// Update identity provider
func (h *IdentityProviderHandler) Update(w http.ResponseWriter, r *http.Request) {
	// Get authentication context
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	idpUUID, err := uuid.Parse(chi.URLParam(r, "identity_provider_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid identity provider UUID")
		return
	}

	var req IdentityProviderUpdateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	idp, err := h.idpService.Update(r.Context(), IdentityProviderUpdateInput{
		IdpUUID:              idpUUID,
		Name:                 req.Name,
		DisplayName:          req.DisplayName,
		Provider:             req.Provider,
		ProviderType:         req.ProviderType,
		Issuer:               req.Issuer,
		ProviderClientID:     req.ProviderClientID,
		ProviderClientSecret: req.ProviderClientSecret,
		AllowJITProvisioning: req.AllowJITProvisioning,
		AllowRegistration:    req.AllowRegistration,
		AllowTokenFederation: req.AllowTokenFederation,
		AllowTokenExchange:   req.AllowTokenExchange,
		AllowedAudiences:     req.AllowedAudiences,
		EmailDomains:         req.EmailDomains,
		Config:               req.Config,
		Status:               req.Status,
		TenantID:             tenant.TenantID,
		ActorUserUUID:        user.UserUUID,
	})
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update identity provider", err)
		return
	}

	dtoRes := toIdpDetailResponseDTO(*idp)

	// Never write the plaintext client secret to the audit log. The service
	// already handles the write-only secret semantics for persistence; here we
	// only scrub the "Changes" payload that gets recorded.
	changesJSON, _ := json.Marshal(map[string]any{"update": redactUpdateSecret(req), "after": dtoRes})
	h.logAudit(r, tenant.TenantID, &user.UserID, "identity_provider.update", "identity_provider", idpUUID.String(), &idpUUID, string(changesJSON), "success")

	resp.Success(w, dtoRes, "Identity provider updated successfully")
}

// Set identity provider status
func (h *IdentityProviderHandler) SetStatus(w http.ResponseWriter, r *http.Request) {
	// Get authentication context
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	idpUUID, err := uuid.Parse(chi.URLParam(r, "identity_provider_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid identity provider UUID")
		return
	}

	// Parse and validate request body
	var req IdentityProviderStatusUpdateDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	idp, err := h.idpService.SetStatusByUUID(r.Context(), idpUUID, req.Status, tenant.TenantID, user.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update identity provider", err)
		return
	}

	dtoRes := toIdpDetailResponseDTO(*idp)

	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"status": req.Status}})
	h.logAudit(r, tenant.TenantID, &user.UserID, "identity_provider.set_status", "identity_provider", idpUUID.String(), &idpUUID, string(changesJSON), "success")

	resp.Success(w, dtoRes, "Identity provider status updated successfully")
}

// Delete identity provider
func (h *IdentityProviderHandler) Delete(w http.ResponseWriter, r *http.Request) {
	// Get authentication context
	tenant := middleware.AuthFromRequest(r).Tenant
	if tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")
		return
	}

	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "User not found in context")
		return
	}

	idpUUID, err := uuid.Parse(chi.URLParam(r, "identity_provider_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid identity provider UUID")
		return
	}

	idp, err := h.idpService.DeleteByUUID(r.Context(), idpUUID, tenant.TenantID, user.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to delete identity provider", err)
		return
	}

	dtoRes := toIdpDetailResponseDTO(*idp)

	changesJSON, _ := json.Marshal(map[string]any{"before": map[string]any{"id": idpUUID.String()}})
	h.logAudit(r, tenant.TenantID, &user.UserID, "identity_provider.delete", "identity_provider", idpUUID.String(), &idpUUID, string(changesJSON), "success")

	resp.Success(w, dtoRes, "Identity provider deleted successfully")
}

// Convert identity provider result to list DTO (without config and tenant)
func toIdpListResponseDTO(r IdentityProviderServiceDataResult) IdentityProviderResponseDTO {
	return IdentityProviderResponseDTO{
		IdentityProviderUUID: r.IdentityProviderUUID,
		Name:                 r.Name,
		DisplayName:          r.DisplayName,
		Provider:             r.Provider,
		ProviderType:         r.ProviderType,
		Identifier:           r.Identifier,
		CallbackURL:          idpCallbackURL(r.ProviderType, r.Identifier),
		Issuer:               r.Issuer,
		ProviderClientID:     r.ProviderClientID,
		AllowJITProvisioning: r.AllowJITProvisioning,
		AllowTokenFederation: r.AllowTokenFederation,
		AllowTokenExchange:   r.AllowTokenExchange,
		EmailDomains:         emailDomainsOrEmpty(r.EmailDomains),
		Status:               r.Status,
		IsDefault:            r.IsDefault,
		IsSystem:             r.IsSystem,
		CreatedAt:            r.CreatedAt,
		UpdatedAt:            r.UpdatedAt,
	}
}

// Convert identity provider result to detail DTO (with config and tenant). The
// secret is never present in the result (the column is not selected on reads),
// so no redaction is required here.
func toIdpDetailResponseDTO(r IdentityProviderServiceDataResult) IdentityProviderDetailResponseDTO {
	result := IdentityProviderDetailResponseDTO{
		IdentityProviderUUID: r.IdentityProviderUUID,
		Name:                 r.Name,
		DisplayName:          r.DisplayName,
		Provider:             r.Provider,
		ProviderType:         r.ProviderType,
		Identifier:           r.Identifier,
		CallbackURL:          idpCallbackURL(r.ProviderType, r.Identifier),
		Issuer:               r.Issuer,
		ProviderClientID:     r.ProviderClientID,
		AllowJITProvisioning: r.AllowJITProvisioning,
		AllowRegistration:    r.AllowRegistration,
		AllowTokenFederation: r.AllowTokenFederation,
		AllowTokenExchange:   r.AllowTokenExchange,
		AllowedAudiences:     emailDomainsOrEmpty(r.AllowedAudiences),
		EmailDomains:         emailDomainsOrEmpty(r.EmailDomains),
		Config:               r.Config,
		Status:               r.Status,
		IsDefault:            r.IsDefault,
		IsSystem:             r.IsSystem,
		CreatedAt:            r.CreatedAt,
		UpdatedAt:            r.UpdatedAt,
	}

	if r.Tenant != nil {
		result.Tenant = &TenantResponseDTO{
			TenantUUID:  r.Tenant.TenantUUID,
			Name:        r.Tenant.Name,
			Description: r.Tenant.Description,
			// Tenant identifier was dropped; the DNS-safe name is the slug.
			Identifier: r.Tenant.Name,
			Status:     r.Tenant.Status,

			CreatedAt: r.Tenant.CreatedAt,
			UpdatedAt: r.Tenant.UpdatedAt,
		}
	}

	return result
}

// emailDomainsOrEmpty guarantees a non-nil slice so the JSON field renders as []
// rather than null.
func emailDomainsOrEmpty(domains []string) []string {
	if domains == nil {
		return []string{}
	}
	return domains
}
