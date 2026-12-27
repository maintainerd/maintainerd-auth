package notifier

import (
	"encoding/json"
	"net/http"

	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// SMSConfigHandler handles tenant SMS delivery configuration endpoints.
type SMSConfigHandler struct {
	smsConfigService SMSConfigService
}

// NewSMSConfigHandler creates a new SMSConfigHandler.
func NewSMSConfigHandler(smsConfigService SMSConfigService) *SMSConfigHandler {
	return &SMSConfigHandler{smsConfigService: smsConfigService}
}

// Get retrieves the SMS config for the authenticated tenant.
//
// GET /sms-config
func (h *SMSConfigHandler) Get(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	result, err := h.smsConfigService.Get(r.Context(), tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to get SMS config", err)
		return
	}

	resp.Success(w, toSMSConfigResponseDTO(result), "SMS config retrieved successfully")
}

// Status reports whether SMS delivery is configured for the authenticated
// tenant (lightweight, exposes no secrets).
//
// GET /sms-config/status
func (h *SMSConfigHandler) Status(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	result, err := h.smsConfigService.GetStatus(r.Context(), tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to get SMS config status", err)
		return
	}

	resp.Success(w, ConfigStatusResponseDTO{
		Configured: result.Configured,
		Provider:   result.Provider,
		Status:     result.Status,
	}, "SMS config status retrieved successfully")
}

// Update upserts the SMS config for the authenticated tenant.
//
// PUT /sms-config
func (h *SMSConfigHandler) Update(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	var req SMSConfigUpdateRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}

	req.Trim()
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	result, err := h.smsConfigService.Update(
		r.Context(), tenant.TenantID, SMSConfigInput{
			Provider: req.Provider, AccountSID: req.AccountSID, AuthToken: req.AuthToken,
			FromNumber: req.FromNumber, SenderID: req.SenderID, Region: req.Region,
			DailySendLimit: req.DailySendLimit, TestMode: req.TestMode,
		})
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to update SMS config", err)
		return
	}

	resp.Success(w, toSMSConfigResponseDTO(result), "SMS config updated successfully")
}

func toSMSConfigResponseDTO(sc *SMSConfigServiceDataResult) SMSConfigResponseDTO {
	return SMSConfigResponseDTO{
		SMSConfigID:      sc.SMSConfigUUID.String(),
		Provider:         sc.Provider,
		AccountSID:       sc.AccountSID,
		FromNumber:       sc.FromNumber,
		SenderID:         sc.SenderID,
		Region:           sc.Region,
		TestMode:         sc.TestMode,
		DailySendLimit:   sc.DailySendLimit,
		Status:           sc.Status,
		AllowedProviders: allowedSMSProviders(),
		CreatedAt:        sc.CreatedAt,
		UpdatedAt:        sc.UpdatedAt,
	}
}
