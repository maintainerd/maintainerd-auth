package webhook

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

const (
	maxEndpointsPerTenant = 50
)

// RateLimitAndCapMiddleware checks that a tenant hasn't exceeded the
// maximum number of webhook endpoints before allowing creation.
// Returns 429 Too Many Requests when the cap is hit.
func RateLimitAndCapMiddleware(repo WebhookEndpointRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Defensive: if the repo was not wired, do not panic — log and pass
			// through (the cap simply isn't enforced until wiring is fixed).
			if repo == nil {
				slog.ErrorContext(r.Context(), "webhook rate limit: endpoint repo not wired; cap not enforced")
				next.ServeHTTP(w, r)
				return
			}
			tenant := tenancy.FromContext(r.Context())
			if tenant == nil {
				next.ServeHTTP(w, r)
				return
			}

			count, err := repo.CountByTenantID(r.Context(), tenant.TenantID)
			if err != nil {
				slog.ErrorContext(r.Context(), "webhook rate limit: failed to count endpoints",
					"tenant_id", tenant.TenantID, "error", err)
				// Fail closed: do not allow creation when the cap cannot be verified.
				resp.Error(w, http.StatusServiceUnavailable,
					"Unable to verify webhook endpoint quota, try again later")
				return
			}

			if count >= maxEndpointsPerTenant {
				resp.Error(w, http.StatusTooManyRequests,
					"Maximum number of webhook endpoints reached for this tenant")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// ReplayHandler handles replay of webhook deliveries.
type ReplayHandler struct {
	service ReplayService
}

// NewReplayHandler creates a new ReplayHandler.
func NewReplayHandler(service ReplayService) *ReplayHandler {
	return &ReplayHandler{service: service}
}

type replayRequestDTO struct {
	EventID           string `json:"event_id"`
	WebhookEndpointID string `json:"webhook_endpoint_id,omitempty"`
	// AllEndpoints must be true to replay to every active endpoint of the tenant;
	// a body with neither it nor an endpoint id is refused (UIX-292).
	AllEndpoints bool `json:"all_endpoints,omitempty"`
}

// endpointScope resolves the endpoint a replay is scoped to. A replay is scoped
// to one endpoint unless the caller explicitly asks for all (uuid.Nil): a missing
// id must not silently re-deliver the event to every integration (UIX-292). A
// non-empty message is the 400 reason.
func (r replayRequestDTO) endpointScope() (uuid.UUID, string) {
	switch {
	case r.WebhookEndpointID == "" && !r.AllEndpoints:
		return uuid.Nil, "webhook_endpoint_id is required (or set all_endpoints to replay to every active endpoint)"
	case r.WebhookEndpointID != "" && r.AllEndpoints:
		return uuid.Nil, "webhook_endpoint_id and all_endpoints are mutually exclusive"
	case r.WebhookEndpointID == "":
		return uuid.Nil, ""
	}
	id, err := uuid.Parse(r.WebhookEndpointID)
	if err != nil {
		return uuid.Nil, "Invalid webhook_endpoint_id UUID"
	}
	return id, ""
}

// ReplayDelivery replays a specific delivery or re-triggers all deliveries for an event.
//
// POST /webhook-endpoints/replay
func (h *ReplayHandler) ReplayDelivery(w http.ResponseWriter, r *http.Request) {
	// Guards the unwired-route case (router passes a nil handler) so the method
	// value does not nil-panic when invoked.
	if h == nil {
		resp.Error(w, http.StatusServiceUnavailable, "Webhook replay is not available on this deployment")
		return
	}
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	var req replayRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	eventID, err := uuid.Parse(req.EventID)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid event_id UUID")
		return
	}

	endpointUUID, scopeErr := req.endpointScope()
	if scopeErr != "" {
		resp.Error(w, http.StatusBadRequest, scopeErr)
		return
	}

	if endpointUUID == uuid.Nil {
		// Replay to all active endpoints for the tenant
		res, err := h.service.ReplayToAll(r.Context(), tenant.TenantID, eventID)
		if err != nil {
			resp.HandleServiceError(w, r, "Failed to find endpoints", err)
			return
		}
		resp.Success(w, map[string]any{
			"replayed": res.Replayed,
			"total":    res.Total,
			"event_id": eventID.String(),
		}, "Replay completed")
		return
	}

	err = h.service.ReplayToEndpoint(r.Context(), tenant.TenantID, endpointUUID, eventID)
	if errors.Is(err, errEndpointNotFound) {
		resp.Error(w, http.StatusNotFound, "Webhook endpoint not found")
		return
	}
	if errors.Is(err, errEventNotFound) {
		resp.Error(w, http.StatusNotFound, "Event not found")
		return
	}
	if err != nil {
		resp.HandleServiceError(w, r, "Replay failed", err)
		return
	}
	resp.Success(w, nil, "Replay initiated")
}
