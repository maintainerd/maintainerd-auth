package client

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// Get APIs assigned to auth client
func (s *clientService) GetClientAPIs(ctx context.Context, tenantID int64, ClientUUID uuid.UUID) ([]ClientAPIServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.getAPIs")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch client")
		return nil, err
	}
	if client == nil {
		span.SetStatus(codes.Error, "client not found")
		return nil, apperror.NewNotFound("client")
	}

	// Get auth client APIs from repository
	ClientAPIs, err := s.clientAPIRepo.FindByClientUUID(ctx, ClientUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch client apis")
		return nil, err
	}

	// Convert to service data results
	results := make([]ClientAPIServiceDataResult, len(ClientAPIs))
	for i, ClientAPI := range ClientAPIs {
		// Convert API to service data
		apiResult := APIServiceDataResult{
			APIUUID:     ClientAPI.API.APIUUID,
			Name:        ClientAPI.API.Name,
			DisplayName: ClientAPI.API.DisplayName,
			Description: ClientAPI.API.Description,
			Status:      ClientAPI.API.Status,
			IsSystem:    ClientAPI.API.IsSystem,
			CreatedAt:   ClientAPI.API.CreatedAt,
			UpdatedAt:   ClientAPI.API.UpdatedAt,
		}

		// Convert permissions to service data
		permissions := make([]PermissionServiceDataResult, len(ClientAPI.Permissions))
		for j, ClientPermission := range ClientAPI.Permissions {
			if ClientPermission.Permission != nil {
				permissions[j] = toPermissionServiceDataResult(ClientPermission.Permission)
			}
		}

		results[i] = ClientAPIServiceDataResult{
			ClientAPIUUID: ClientAPI.ClientAPIUUID,
			Api:           apiResult,
			Permissions:   permissions,
			CreatedAt:     ClientAPI.CreatedAt,
		}
	}

	span.SetStatus(codes.Ok, "")
	return results, nil
}

// Add APIs to auth client
func (s *clientService) AddClientAPIs(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUIDs []uuid.UUID, actorUserUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "client.addAPIs")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if _, err := s.requireActorTenantAccess(txCtx, actorUserUUID, tenantID); err != nil {
			return err
		}

		Client, err := s.clientRepo.FindByUUIDAndTenantID(txCtx, ClientUUID, tenantID)
		if err != nil {
			return err
		}
		if Client == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}

		// Process each API UUID
		for _, apiUUID := range apiUUIDs {
			// Get API
			api, err := s.apiRepo.FindByUUID(txCtx, apiUUID)
			if err != nil {
				return err
			}
			if api == nil {
				return apperror.NewNotFoundWithReason("API not found: " + apiUUID.String())
			}
			if api.TenantID != tenantID {
				return apperror.NewNotFoundWithReason("API not found: " + apiUUID.String())
			}

			// Check if relationship already exists
			existing, err := s.clientAPIRepo.FindByClientAndAPI(txCtx, Client.ClientID, api.APIID)
			if err != nil {
				return err
			}
			if existing != nil {
				return apperror.NewConflict("API already assigned to auth client: " + apiUUID.String())
			}

			// Create new auth client API relationship
			ClientAPI := &ClientAPI{
				ClientAPIUUID: uuid.New(),
				ClientID:      Client.ClientID,
				APIID:         api.APIID,
			}

			_, err = s.clientAPIRepo.Create(txCtx, ClientAPI)
			if err != nil {
				// Check if it's a unique constraint violation
				if strings.Contains(err.Error(), "uq_client_apis_client_api") {
					return apperror.NewConflict("API already assigned to auth client: " + apiUUID.String())
				}
				return err
			}
		}

		s.record(txCtx, tenantID, "add_apis", "client", ClientUUID, auditlog.Change{After: map[string]any{"api_ids": apiUUIDs}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to add apis to client")
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

// Remove API from auth client
func (s *clientService) RemoveClientAPI(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUID uuid.UUID, actorUserUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "client.removeAPI")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("api.uuid", apiUUID.String()),
	)

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if _, err := s.requireActorTenantAccess(txCtx, actorUserUUID, tenantID); err != nil {
			return err
		}

		Client, err := s.clientRepo.FindByUUIDAndTenantID(txCtx, ClientUUID, tenantID)
		if err != nil {
			return err
		}
		if Client == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}

		// Remove the API relationship (this will cascade delete permissions)
		err = s.clientAPIRepo.RemoveByClientUUIDAndAPIUUID(txCtx, ClientUUID, apiUUID)
		if err != nil {
			return err
		}

		s.record(txCtx, tenantID, "remove_api", "client", ClientUUID, auditlog.Change{After: map[string]any{"api_id": apiUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to remove api from client")
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

// Get permissions for a specific API assigned to auth client
func (s *clientService) GetClientAPIPermissions(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUID uuid.UUID) ([]PermissionServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.getAPIPermissions")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("api.uuid", apiUUID.String()),
	)

	// Resolve the client in the caller's tenant first: the unscoped pair lookup
	// ran first and answered differently for another tenant's client than for a
	// missing one, an existence oracle (MTN-020).
	Client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch client")
		return nil, err
	}
	if Client == nil {
		span.SetStatus(codes.Error, "auth client not found")
		return nil, apperror.NewNotFoundWithReason("auth client not found")
	}

	// Get auth client API relationship
	ClientAPI, err := s.clientAPIRepo.FindByClientUUIDAndAPIUUID(ctx, ClientUUID, apiUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch client api relationship")
		return nil, err
	}
	if ClientAPI == nil {
		span.SetStatus(codes.Error, "auth client API relationship not found")
		return nil, apperror.NewNotFoundWithReason("auth client API relationship not found")
	}
	// Get permissions for this auth client API
	ClientPermissions, err := s.clientPermissionRepo.FindByClientAPIID(ctx, ClientAPI.ClientAPIID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to fetch permissions")
		return nil, err
	}

	// Convert to service data results
	results := make([]PermissionServiceDataResult, len(ClientPermissions))
	for i, ClientPermission := range ClientPermissions {
		results[i] = toPermissionServiceDataResult(ClientPermission.Permission)
	}

	span.SetStatus(codes.Ok, "")
	return results, nil
}

// Add permissions to a specific API for auth client
func (s *clientService) AddClientAPIPermissions(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUID uuid.UUID, permissionUUIDs []uuid.UUID, actorUserUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "client.addAPIPermissions")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("api.uuid", apiUUID.String()),
	)

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		actorID, err := s.requireActorTenantAccess(txCtx, actorUserUUID, tenantID)
		if err != nil {
			return err
		}

		Client, err := s.clientRepo.FindByUUIDAndTenantID(txCtx, ClientUUID, tenantID)
		if err != nil {
			return err
		}
		if Client == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}

		// Get auth client API relationship
		ClientAPI, err := s.clientAPIRepo.FindByClientUUIDAndAPIUUID(txCtx, ClientUUID, apiUUID)
		if err != nil {
			return err
		}
		if ClientAPI == nil {
			return apperror.NewNotFoundWithReason("auth client API relationship not found")
		}

		// Resolve and validate the whole batch BEFORE creating any of it: the
		// escalation guard has to see every name that is about to be granted, and
		// a partially applied batch would leave the client holding some of them.
		resolved := make([]*Permission, 0, len(permissionUUIDs))
		granting := make([]shared.PermissionRef, 0, len(permissionUUIDs))
		for _, permissionUUID := range permissionUUIDs {
			// Get permission
			permission, err := s.permissionRepo.FindByUUID(txCtx, permissionUUID)
			if err != nil {
				return err
			}
			if permission == nil {
				return apperror.NewNotFoundWithReason("permission not found: " + permissionUUID.String())
			}
			if permission.TenantID != tenantID {
				return apperror.NewNotFoundWithReason("permission not found: " + permissionUUID.String())
			}
			// The permission must belong to the API being attached.
			if permission.APIID != ClientAPI.APIID {
				return apperror.NewValidation("permission does not belong to the specified API: " + permissionUUID.String())
			}

			// Check if relationship already exists
			existing, err := s.clientPermissionRepo.FindByClientAPIAndPermission(txCtx, ClientAPI.ClientAPIID, permission.PermissionID)
			if err != nil {
				return err
			}
			if existing != nil {
				return apperror.NewConflict("permission already assigned to auth client API: " + permissionUUID.String())
			}

			resolved = append(resolved, permission)
			granting = append(granting, shared.PermissionRef{ID: permission.PermissionID, Name: permission.Name})
		}

		if err := s.assertClientGrantWithinActorAuthority(txCtx, actorID, tenantID, granting); err != nil {
			return err
		}

		for i, permission := range resolved {
			// Create new auth client permission relationship
			ClientPermission := &ClientPermission{
				ClientPermissionUUID: uuid.New(),
				ClientAPIID:          ClientAPI.ClientAPIID,
				PermissionID:         permission.PermissionID,
			}

			if _, err := s.clientPermissionRepo.Create(txCtx, ClientPermission); err != nil {
				// Check if it's a unique constraint violation
				if strings.Contains(err.Error(), "uq_client_permissions_client_permission") {
					return apperror.NewConflict("permission already assigned to auth client API: " + permissionUUIDs[i].String())
				}
				return err
			}
		}

		s.record(txCtx, tenantID, "add_api_permissions", "client", ClientUUID, auditlog.Change{After: map[string]any{"api_id": apiUUID.String(), "permission_ids": permissionUUIDs}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to add permissions to client api")
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

// Remove permission from a specific API for auth client
func (s *clientService) RemoveClientAPIPermission(ctx context.Context, tenantID int64, ClientUUID uuid.UUID, apiUUID uuid.UUID, permissionUUID uuid.UUID, actorUserUUID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "client.removeAPIPermission")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.String("api.uuid", apiUUID.String()),
		attribute.String("permission.uuid", permissionUUID.String()),
	)

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if _, err := s.requireActorTenantAccess(txCtx, actorUserUUID, tenantID); err != nil {
			return err
		}

		Client, err := s.clientRepo.FindByUUIDAndTenantID(txCtx, ClientUUID, tenantID)
		if err != nil {
			return err
		}
		if Client == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}

		// Get auth client API relationship
		ClientAPI, err := s.clientAPIRepo.FindByClientUUIDAndAPIUUID(txCtx, ClientUUID, apiUUID)
		if err != nil {
			return err
		}
		if ClientAPI == nil {
			return apperror.NewNotFoundWithReason("auth client API relationship not found")
		}

		// Get permission
		permission, err := s.permissionRepo.FindByUUID(txCtx, permissionUUID)
		if err != nil {
			return err
		}
		if permission == nil {
			return apperror.NewNotFound("permission")
		}
		if permission.TenantID != tenantID {
			return apperror.NewNotFound("permission")
		}
		if permission.APIID != ClientAPI.APIID {
			return apperror.NewValidation("permission does not belong to the specified API: " + permissionUUID.String())
		}

		// Remove the permission relationship
		err = s.clientPermissionRepo.RemoveByClientAPIAndPermission(txCtx, ClientAPI.ClientAPIID, permission.PermissionID)
		if err != nil {
			return err
		}

		s.record(txCtx, tenantID, "remove_api_permission", "client", ClientUUID, auditlog.Change{After: map[string]any{"api_id": apiUUID.String(), "permission_id": permissionUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to remove permission from client api")
		return err
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

// IsClientAudience implements ClientService.
func (s *clientService) IsClientAudience(ctx context.Context, tenantID, clientID int64, target string) (bool, error) {
	count, err := s.clientAPIRepo.CountAudience(ctx, tenantID, clientID, target)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// APIDisplayName implements ClientService.
func (s *clientService) APIDisplayName(ctx context.Context, tenantID int64, identifier string) (string, error) {
	api, err := s.clientAPIRepo.FindAPIByIdentifier(ctx, tenantID, identifier)
	if err != nil || api == nil {
		return "", err
	}
	if api.DisplayName != "" {
		return api.DisplayName, nil
	}
	return api.Name, nil
}

// IsServiceAPI implements ClientService.
func (s *clientService) IsServiceAPI(ctx context.Context, tenantID, serviceID int64, identifiers []string) (bool, error) {
	count, err := s.clientAPIRepo.CountServiceAPIs(ctx, tenantID, serviceID, identifiers)
	return err == nil && count > 0, err
}

// ResolvePermissions implements ClientService.
func (s *clientService) ResolvePermissions(ctx context.Context, clientID int64, audience string) ([]string, error) {
	audience = strings.TrimSpace(audience)
	names, err := s.clientPermissionRepo.FindGrantedPermissionNames(ctx, clientID, audience)
	if err != nil {
		return nil, err
	}
	inherited, err := s.clientRoleRepo.FindInheritedPermissionNames(ctx, clientID, audience)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		seen[n] = struct{}{}
	}
	for _, n := range inherited {
		if _, ok := seen[n]; !ok {
			seen[n] = struct{}{}
			names = append(names, n)
		}
	}
	return names, nil
}

// UserPermissionNamesForAudience implements ClientService.
func (s *clientService) UserPermissionNamesForAudience(ctx context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error) {
	apiAudience = strings.TrimSpace(apiAudience)
	if userID == 0 || tenantID == 0 || apiAudience == "" {
		return nil, nil
	}
	rows, err := s.clientPermissionRepo.FindUserPermissionNamesForAudience(ctx, userID, tenantID, clientID, apiAudience)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(rows))
	names := make([]string, 0, len(rows))
	for _, name := range rows {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}
