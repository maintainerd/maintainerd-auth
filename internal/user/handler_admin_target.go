package user

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// readTarget finds the user an admin read names in the caller's tenant. It
// writes the response and returns nil when there is none.
func readTarget(w http.ResponseWriter, r *http.Request, targets AdminTargets, userUUID uuid.UUID) *TenantUser {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return nil
	}
	target, err := targets.FindInTenant(r.Context(), userUUID, tenant.TenantID)
	if err != nil {
		resp.HandleServiceError(w, r, "User not found", err)
		return nil
	}
	return target
}

// changeTarget is readTarget for a change: the acting admin must also be
// allowed to manage the user (IDP-005).
func changeTarget(w http.ResponseWriter, r *http.Request, targets AdminTargets, userUUID uuid.UUID) *TenantUser {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return nil
	}
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return nil
	}
	target, err := targets.FindManageable(r.Context(), userUUID, tenant.TenantID, actor.UserUUID)
	if err != nil {
		resp.HandleServiceError(w, r, "Access denied", err)
		return nil
	}
	return target
}
