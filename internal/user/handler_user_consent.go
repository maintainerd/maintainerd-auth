package user

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

type UserConsentHandler struct {
	consentService UserConsentService
	userService    UserService
	userRepo       UserRepository
}

func NewUserConsentHandler(consentService UserConsentService, userService UserService, userRepo UserRepository) *UserConsentHandler {
	return &UserConsentHandler{
		consentService: consentService,
		userService:    userService,
		userRepo:       userRepo,
	}
}

type RecordConsentRequestDTO struct {
	ConsentType   string `json:"consent_type"`
	PolicyVersion string `json:"policy_version"`
}

func (r *RecordConsentRequestDTO) Validate() error {
	if r.ConsentType == "" {
		return errConsentTypeRequired
	}
	// Trimmed first: a whitespace-only version can never match a policy document
	// (IDP-045). The limit counts characters, as the VARCHAR(50) column does,
	// not bytes (IDP-047).
	r.PolicyVersion = strings.TrimSpace(r.PolicyVersion)
	if r.PolicyVersion == "" {
		return errPolicyVersionRequired
	}
	if validation.RuneLength(1, 50).Validate(r.PolicyVersion) != nil { // user_consents.policy_version VARCHAR(50)
		return errPolicyVersionTooLong
	}
	if !validConsentType(r.ConsentType) {
		return errInvalidConsentType
	}
	return nil
}

func validConsentType(t string) bool {
	switch t {
	case "terms_of_service", "privacy_policy", "data_processing":
		return true
	}
	return false
}

func consentDTOs(consents []UserConsent) []UserConsentResponseDTO {
	dtos := make([]UserConsentResponseDTO, 0, len(consents))
	for _, c := range consents {
		dto := UserConsentResponseDTO{
			UUID:          c.UserConsentUUID.String(),
			ConsentType:   c.ConsentType,
			PolicyVersion: c.PolicyVersion,
			Accepted:      c.Accepted,
			CreatedAt:     c.CreatedAt.Format("2006-01-02T15:04:05Z"),
		}
		if c.IPAddress != nil {
			dto.IPAddress = *c.IPAddress
		}
		if c.UserAgent != nil {
			dto.UserAgent = *c.UserAgent
		}
		dtos = append(dtos, dto)
	}
	return dtos
}

type UserConsentResponseDTO struct {
	UUID          string `json:"uuid"`
	ConsentType   string `json:"consent_type"`
	PolicyVersion string `json:"policy_version"`
	Accepted      bool   `json:"accepted"`
	IPAddress     string `json:"ip_address,omitempty"`
	UserAgent     string `json:"user_agent,omitempty"`
	CreatedAt     string `json:"created_at"`
}

// RecordConsent records a user's consent to a policy (self-service).
//
// POST /me/consent
func (h *UserConsentHandler) RecordConsent(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req RecordConsentRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	clientIP := middleware.ClientIPFromContext(r.Context())
	userAgent := r.UserAgent()

	if err := h.consentService.Grant(r.Context(), auth.User.UserID, tenant.TenantID, req.ConsentType, req.PolicyVersion, clientIP, userAgent); err != nil {
		resp.Error(w, http.StatusInternalServerError, "Failed to record consent")
		return
	}

	resp.Success(w, map[string]string{"status": "recorded"}, "Consent recorded successfully")
}

// GetUserConsents returns all consents for a user (admin).
//
// GET /users/{user_uuid}/consents
func (h *UserConsentHandler) GetUserConsents(w http.ResponseWriter, r *http.Request) {
	userUUID := chi.URLParam(r, "user_uuid")
	if userUUID == "" {
		resp.Error(w, http.StatusBadRequest, "Missing user_uuid")
		return
	}

	if _, err := uuid.Parse(userUUID); err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user_uuid format")
		return
	}

	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	// Tenant isolation: another tenant's user reads as not found.
	u, ok := findTenantUser(r.Context(), h.userRepo, userUUID, tenant.TenantID)
	if !ok {
		resp.Error(w, http.StatusNotFound, "User not found")
		return
	}

	consents, err := h.consentService.FindByUserID(r.Context(), u.UserID)
	if err != nil {
		resp.Error(w, http.StatusInternalServerError, "Failed to retrieve consents")
		return
	}

	dtos := consentDTOs(consents)
	resp.Success(w, dtos, "User consents fetched successfully")
}

type WithdrawConsentRequestDTO struct {
	ConsentType string `json:"consent_type"`
}

// WithdrawUserConsent records a withdrawal of a user's consent (admin). The
// original grant is preserved; a withdrawal row is appended (GDPR Art. 7(3)).
//
// POST /users/{user_uuid}/consents/withdraw
func (h *UserConsentHandler) WithdrawUserConsent(w http.ResponseWriter, r *http.Request) {
	userUUID := chi.URLParam(r, "user_uuid")
	if _, err := uuid.Parse(userUUID); err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user_uuid format")
		return
	}

	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	var req WithdrawConsentRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}
	if !validConsentType(req.ConsentType) {
		resp.Error(w, http.StatusBadRequest, "Invalid consent_type")
		return
	}

	// Tenant isolation: another tenant's user reads as not found.
	u, ok := findTenantUser(r.Context(), h.userRepo, userUUID, tenant.TenantID)
	if !ok {
		resp.Error(w, http.StatusNotFound, "User not found")
		return
	}

	clientIP := middleware.ClientIPFromContext(r.Context())
	userAgent := r.UserAgent()
	var actorUserID *int64
	if authUser := middleware.AuthFromRequest(r).User; authUser != nil {
		actorUserID = &authUser.UserID
	}
	// The admin is recorded as the actor, so the ledger shows who withdrew.
	if err := h.consentService.Withdraw(r.Context(), ConsentWithdrawal{
		UserID: u.UserID, UserUUID: u.UserUUID, TenantID: tenant.TenantID, ActorUserID: actorUserID,
		ConsentType: req.ConsentType, IPAddress: clientIP, UserAgent: userAgent,
	}); err != nil {
		resp.Error(w, http.StatusInternalServerError, "Failed to withdraw consent")
		return
	}

	resp.Success(w, nil, "Consent withdrawn successfully")
}

// GetMyConsents lists the caller's own consent ledger (self-service).
//
// GET /account/consents
func (h *UserConsentHandler) GetMyConsents(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	if auth.User == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	consents, err := h.consentService.FindByUserID(r.Context(), auth.User.UserID)
	if err != nil {
		resp.Error(w, http.StatusInternalServerError, "Failed to retrieve consents")
		return
	}
	resp.Success(w, consentDTOs(consents), "Consents fetched successfully")
}

// WithdrawMyConsent withdraws one of the caller's own consents. Withdrawal
// must be as easy as giving consent (GDPR Art. 7(3)), so it sits next to
// POST /account/consent rather than behind an admin (IDP-031).
//
// POST /account/consents/withdraw
func (h *UserConsentHandler) WithdrawMyConsent(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth.User == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var req WithdrawConsentRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if !validConsentType(req.ConsentType) {
		resp.Error(w, http.StatusBadRequest, "Invalid consent_type")
		return
	}
	clientIP := middleware.ClientIPFromContext(r.Context())
	if err := h.consentService.Withdraw(r.Context(), ConsentWithdrawal{
		UserID: auth.User.UserID, TenantID: tenant.TenantID,
		ConsentType: req.ConsentType, IPAddress: clientIP, UserAgent: r.UserAgent(),
	}); err != nil {
		resp.Error(w, http.StatusInternalServerError, "Failed to withdraw consent")
		return
	}
	resp.Success(w, nil, "Consent withdrawn successfully")
}
