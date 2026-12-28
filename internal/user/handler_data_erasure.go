package user

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// ──────────────────────────────────────────────────────────────────────────────
// DTO + validation
// ──────────────────────────────────────────────────────────────────────────────

// ErasureRequestDTO is the POST body for /users/{uuid}/erasure-requests. Every
// field is optional — when the body is empty a default request is still
// created. A user deletes their own account with DELETE /account (D1).
type ErasureRequestDTO struct {
	Reason string `json:"reason"`
}

func (r *ErasureRequestDTO) Validate() error { return nil }

// ErasureResponseDTO is the JSON representation of a data_erasure_requests row.
type ErasureResponseDTO struct {
	UUID        string `json:"uuid"`
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
	ScheduledAt string `json:"scheduled_at"`
	CreatedAt   string `json:"created_at"`
}

// ──────────────────────────────────────────────────────────────────────────────
// Handler
// ──────────────────────────────────────────────────────────────────────────────

// DataErasureHandler handles GDPR Article 17 erasure-request endpoints on the
// internal port (admin) and public port (self-service).
type DataErasureHandler struct {
	service DataErasureService
}

// NewDataErasureHandler creates a new DataErasureHandler.
func NewDataErasureHandler(service DataErasureService) *DataErasureHandler {
	return &DataErasureHandler{service: service}
}

// ──────────────────────────────────────────────────────────────────────────────
// Admin endpoint
// ──────────────────────────────────────────────────────────────────────────────

// RequestAdmin creates an erasure request for a target user on behalf of an admin.
//
// POST /users/{user_uuid}/erasure-requests
func (h *DataErasureHandler) RequestAdmin(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}

	if auth.User == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var body ErasureRequestDTO
	// Empty body is fine — a default request is created.
	if r.Body != nil && r.ContentLength > 0 {
		if derr := json.NewDecoder(r.Body).Decode(&body); derr != nil {
			resp.BadRequestBody(w)
			return
		}
	}

	result, err := h.service.RequestErasureByAdmin(r.Context(), AdminErasureInput{
		TenantID: tenant.TenantID, UserUUID: userUUID, ActorUserID: auth.User.UserID, Reason: body.Reason,
	})
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to create erasure request", err)
		return
	}

	resp.Success(w, toErasureDTO(result), "Data erasure request created successfully")
}

// GetActive returns the open erasure request of a user, or null.
//
// GET /users/{user_uuid}/erasure-requests
func (h *DataErasureHandler) GetActive(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}
	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}
	result, err := h.service.ActiveErasure(r.Context(), tenant.TenantID, userUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to read the erasure request", err)
		return
	}
	if result == nil {
		resp.Success(w, nil, "No erasure is scheduled")
		return
	}
	resp.Success(w, toErasureDTO(result), "Erasure request retrieved successfully")
}

// CancelAdmin takes back an erasure that has not started.
//
// DELETE /users/{user_uuid}/erasure-requests
func (h *DataErasureHandler) CancelAdmin(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}
	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}
	if auth.User == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	err = h.service.CancelErasureByAdmin(r.Context(), AdminErasureInput{
		TenantID: tenant.TenantID, UserUUID: userUUID, ActorUserID: auth.User.UserID,
	})
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to cancel the erasure request", err)
		return
	}
	resp.Success(w, nil, "Erasure cancelled")
}

// ──────────────────────────────────────────────────────────────────────────────
// Response mapping
// ──────────────────────────────────────────────────────────────────────────────

func toErasureDTO(r *DataErasureRequestResult) ErasureResponseDTO {
	return ErasureResponseDTO{
		UUID:        r.UUID.String(),
		Status:      r.Status,
		Reason:      r.Reason,
		ScheduledAt: r.ScheduledAt.Format("2006-01-02T15:04:05Z07:00"),
		CreatedAt:   r.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}
