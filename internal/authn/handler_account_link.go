package authn

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// AccountLinkHandler handles the social-login account-linking confirmation
// endpoint on the public port (8081).
type AccountLinkHandler struct {
	service AccountLinkRequestService
}

// NewAccountLinkHandler creates a new AccountLinkHandler.
func NewAccountLinkHandler(service AccountLinkRequestService) *AccountLinkHandler {
	return &AccountLinkHandler{service: service}
}

// AccountLinkConfirmResponseDTO is the JSON response of a successful confirmation.
type AccountLinkConfirmResponseDTO struct {
	UUID         string `json:"account_link_request_id"`
	Provider     string `json:"provider"`
	Status       string `json:"status"`
	LinkedUserID string `json:"-"`
}

// Confirm finalizes a pending account-link request. The caller must be
// authenticated as the existing account being linked (re-auth gate).
//
// POST /account-link/{token}/confirm
func (h *AccountLinkHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	token := chi.URLParam(r, "token")
	if err := validateAccountLinkToken(token); err != nil {
		resp.ValidationError(w, err)
		return
	}

	result, err := h.service.Confirm(r.Context(), token, cookie.BrokerBindingValue(r), auth.User.UserID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to confirm account link", err)
		return
	}

	resp.Success(w, AccountLinkConfirmResponseDTO{
		UUID:     result.UUID,
		Provider: result.ProviderName,
		Status:   "confirmed",
	}, "Account linked successfully")
}

// AccountLinkDescriptionDTO is what the confirmation page shows about the
// upstream identity.
type AccountLinkDescriptionDTO struct {
	Provider     string `json:"provider"`
	ProviderName string `json:"provider_name,omitempty"`
	Email        string `json:"email,omitempty"`
	DisplayName  string `json:"display_name,omitempty"`
	ExpiresAt    string `json:"expires_at"`
}

// Describe returns the pending link's upstream identity to the browser that
// started the sign-in (its broker binding cookie), so the link URL carries no
// email or provider (IDP-003). No session is needed: the page shows it before
// the user signs in to the existing account.
//
// GET /account-link/{token}
func (h *AccountLinkHandler) Describe(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if err := validateAccountLinkToken(token); err != nil {
		resp.ValidationError(w, err)
		return
	}
	d, err := h.service.Describe(r.Context(), token, cookie.BrokerBindingValue(r))
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to read account link", err)
		return
	}
	resp.Success(w, AccountLinkDescriptionDTO{
		Provider:     d.Provider,
		ProviderName: d.ProviderName,
		Email:        d.Email,
		DisplayName:  d.DisplayName,
		ExpiresAt:    d.ExpiresAt.UTC().Format(time.RFC3339),
	}, "")
}
