package dashboard

import (
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetSummary(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	tenant := tenancy.FromContext(r.Context())
	if auth == nil || tenant == nil {
		resp.Error(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	summary, err := h.service.GetSummary(r.Context(), tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to fetch dashboard summary", err)
		return
	}

	resp.Success(w, summary, "Dashboard summary fetched successfully")
}
