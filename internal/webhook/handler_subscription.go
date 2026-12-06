package webhook

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// SubscriptionHandler manages per-endpoint event type subscriptions.
type SubscriptionHandler struct {
	service SubscriptionService
}

// NewSubscriptionHandler creates a new SubscriptionHandler.
func NewSubscriptionHandler(service SubscriptionService) *SubscriptionHandler {
	return &SubscriptionHandler{service: service}
}

type subscriptionRequestDTO struct {
	EventTypeUUID string `json:"event_type_id"`
}

type subscriptionDTO struct {
	EventTypeUUID string `json:"event_type_id"`
	EventTypeKey  string `json:"event_type_key"`
}

// ListSubscriptions returns the event type UUIDs this webhook endpoint subscribes to.
//
// GET /webhook-endpoints/{webhook_endpoint_uuid}/subscriptions
func (h *SubscriptionHandler) ListSubscriptions(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	epUUIDStr := chi.URLParam(r, "webhook_endpoint_uuid")
	epUUID, err := uuid.Parse(epUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid webhook endpoint UUID")
		return
	}

	ep, err := h.service.Endpoint(r.Context(), tenant.TenantID, epUUID)
	if err != nil {
		resp.Error(w, http.StatusNotFound, "Webhook endpoint not found")
		return
	}

	subs, err := h.service.List(r.Context(), ep)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to list subscriptions", err)
		return
	}

	result := make([]subscriptionDTO, 0, len(subs))
	for _, sub := range subs {
		result = append(result, toSubscriptionDTO(sub))
	}

	resp.Success(w, result, "Subscriptions retrieved successfully")
}

// AddSubscription adds an event type subscription to a webhook endpoint.
//
// POST /webhook-endpoints/{webhook_endpoint_uuid}/subscriptions
func (h *SubscriptionHandler) AddSubscription(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	epUUIDStr := chi.URLParam(r, "webhook_endpoint_uuid")
	epUUID, err := uuid.Parse(epUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid webhook endpoint UUID")
		return
	}

	ep, err := h.service.Endpoint(r.Context(), tenant.TenantID, epUUID)
	if err != nil {
		resp.Error(w, http.StatusNotFound, "Webhook endpoint not found")
		return
	}

	var req subscriptionRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	sub, err := h.service.Add(r.Context(), ep, req.EventTypeUUID)
	if errors.Is(err, errEventTypeNotFound) {
		resp.Error(w, http.StatusNotFound, "Event type not found")
		return
	}
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to add subscription", err)
		return
	}

	resp.Created(w, toSubscriptionDTO(*sub), "Subscription added successfully")
}

// RemoveSubscription removes an event type subscription from a webhook endpoint.
//
// DELETE /webhook-endpoints/{webhook_endpoint_uuid}/subscriptions
func (h *SubscriptionHandler) RemoveSubscription(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}

	epUUIDStr := chi.URLParam(r, "webhook_endpoint_uuid")
	epUUID, err := uuid.Parse(epUUIDStr)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid webhook endpoint UUID")
		return
	}

	ep, err := h.service.Endpoint(r.Context(), tenant.TenantID, epUUID)
	if err != nil {
		resp.Error(w, http.StatusNotFound, "Webhook endpoint not found")
		return
	}

	var req subscriptionRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	err = h.service.Remove(r.Context(), ep, req.EventTypeUUID)
	if errors.Is(err, errEventTypeNotFound) {
		resp.Error(w, http.StatusNotFound, "Event type not found")
		return
	}
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to remove subscription", err)
		return
	}

	resp.Success(w, nil, "Subscription removed")
}

func toSubscriptionDTO(s SubscriptionResult) subscriptionDTO {
	return subscriptionDTO{EventTypeUUID: s.EventTypeUUID.String(), EventTypeKey: s.EventTypeKey}
}
