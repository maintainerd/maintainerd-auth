package client

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

// GetConnections returns the identity provider connections enabled on a client.
func (s *clientService) GetConnections(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) ([]ClientIdentityProviderServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.getConnections")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	Client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to load auth client")
		return nil, err
	}
	if Client == nil {
		return nil, apperror.NewNotFound("auth client")
	}

	span.SetStatus(codes.Ok, "")
	result := ToClientServiceDataResult(Client)
	if result.Connections == nil {
		return []ClientIdentityProviderServiceDataResult{}, nil
	}
	return *result.Connections, nil
}

// AddConnection connects an identity provider to a client. The provider must
// belong to the same tenant, and a provider may only be connected once per
// client. Promoting the connection to default clears any existing default first
// to satisfy the single-default-per-client constraint.
func (s *clientService) AddConnection(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, identityProviderUUID uuid.UUID, isDefault bool, enabled bool, displayOrder int, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.addConnection")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var updatedClient *Client
	var capturedActorID int64
	var providerName string

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txClientRepo := s.clientRepo.WithTx(tx)
		txConnectionRepo := s.clientIdentityProviderRepo.WithTx(tx)
		txIDPRepo := s.idpRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		Client, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.NewNotFound("auth client")
		}

		actorUser, err := txUserRepo.FindByUUID(ctx, actorUserUUID, "UserIdentities.Tenant")
		if err != nil || actorUser == nil {
			return apperror.NewNotFoundWithReason("actor user not found")
		}
		// The actor must hold an identity in this tenant. Loading the actor only to
		// stamp an audit id left the middleware-supplied tenant as the sole trust
		// boundary on these mutations.
		if err := validateActorTenant(ctx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
			return err
		}
		capturedActorID = actorUser.UserID

		if Client.TenantID != tenantID {
			return apperror.NewNotFound("auth client")
		}

		identityProvider, err := txIDPRepo.FindByUUID(ctx, identityProviderUUID, "Tenant")
		if err != nil || identityProvider == nil {
			return apperror.NewNotFoundWithReason("identity provider not found")
		}
		if identityProvider.TenantID != tenantID {
			// Another tenant's provider answers like a missing one: no existence oracle (TST-013).
			return apperror.NewNotFoundWithReason("identity provider not found")
		}
		providerName = identityProvider.Name

		existing, err := txConnectionRepo.FindByClientAndProvider(ctx, Client.ClientID, identityProvider.IdentityProviderID)
		if err != nil {
			return err
		}
		if existing != nil {
			return apperror.NewValidation("identity provider is already connected to this client")
		}

		if isDefault {
			if err := s.assertSystemClientKeepsBuiltInDefault(ctx, tx, Client, 0); err != nil {
				return err
			}
			if err := txConnectionRepo.UnsetDefaultForClient(ctx, Client.ClientID, 0); err != nil {
				return err
			}
		}

		connection := &ClientIdentityProvider{
			TenantID:           tenantID,
			ClientID:           Client.ClientID,
			IdentityProviderID: identityProvider.IdentityProviderID,
			IsDefault:          isDefault,
			Enabled:            &enabled,
			DisplayOrder:       displayOrder,
			CreatedBy:          &capturedActorID,
			UpdatedBy:          &capturedActorID,
		}
		if _, err := txConnectionRepo.Create(ctx, connection); err != nil {
			return err
		}

		ClientUpdated, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || ClientUpdated == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}
		updatedClient = ClientUpdated
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to add identity provider connection")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Identity provider connected to client: %s", providerName)),
	})
	s.record(ctx, tenantID, "add_connection", "client", ClientUUID, auditlog.Change{After: map[string]any{
		"identity_provider_id": identityProviderUUID.String(), "is_default": isDefault, "enabled": enabled, "display_order": displayOrder,
	}})
	return ToClientServiceDataResult(updatedClient), nil
}

// UpdateConnection changes the enabled/default/order fields of an existing
// client→identity-provider connection.
func (s *clientService) UpdateConnection(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, connectionUUID uuid.UUID, isDefault *bool, enabled *bool, displayOrder *int, allowTokenExchange *bool, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.updateConnection")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var updatedClient *Client
	var capturedActorID int64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txClientRepo := s.clientRepo.WithTx(tx)
		txConnectionRepo := s.clientIdentityProviderRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		Client, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.NewNotFound("auth client")
		}

		actorUser, err := txUserRepo.FindByUUID(ctx, actorUserUUID, "UserIdentities.Tenant")
		if err != nil || actorUser == nil {
			return apperror.NewNotFoundWithReason("actor user not found")
		}
		// The actor must hold an identity in this tenant. Loading the actor only to
		// stamp an audit id left the middleware-supplied tenant as the sole trust
		// boundary on these mutations.
		if err := validateActorTenant(ctx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
			return err
		}
		capturedActorID = actorUser.UserID

		if Client.TenantID != tenantID {
			return apperror.NewNotFound("auth client")
		}

		connection, err := txConnectionRepo.FindByUUIDAndTenantID(ctx, connectionUUID.String(), tenantID)
		if err != nil || connection == nil {
			return apperror.NewNotFound("identity provider connection")
		}
		if connection.ClientID != Client.ClientID {
			return apperror.NewValidation("identity provider connection does not belong to the specified auth client")
		}

		// Omitted means unchanged: fall back to the connection's current values so a
		// partial payload cannot silently demote the default or reset the ordering.
		wantEnabled := connection.Enabled == nil || *connection.Enabled
		if enabled != nil {
			wantEnabled = *enabled
		}
		wantDefault := connection.IsDefault
		if isDefault != nil {
			wantDefault = *isDefault
		}
		wantOrder := connection.DisplayOrder
		if displayOrder != nil {
			wantOrder = *displayOrder
		}

		if err := s.assertConnectionMutationKeepsClientUsable(ctx,
			tx, Client.ClientID, connection, wantEnabled, wantDefault, false,
		); err != nil {
			return err
		}

		// Clear any other default before promoting this connection.
		if wantDefault {
			if err := s.assertSystemClientKeepsBuiltInDefault(ctx, tx, Client, connection.ClientIdentityProviderID); err != nil {
				return err
			}
			if err := txConnectionRepo.UnsetDefaultForClient(ctx, Client.ClientID, connection.ClientIdentityProviderID); err != nil {
				return err
			}
		}

		connection.IsDefault = wantDefault
		connection.Enabled = &wantEnabled
		connection.DisplayOrder = wantOrder
		if allowTokenExchange != nil {
			connection.AllowTokenExchange = *allowTokenExchange
		}
		connection.UpdatedBy = &capturedActorID
		if _, err := txConnectionRepo.CreateOrUpdate(ctx, connection); err != nil {
			return err
		}

		ClientUpdated, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || ClientUpdated == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}
		updatedClient = ClientUpdated
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update identity provider connection")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserContexts(ctx, tenantID)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Identity provider connection updated for client: %s", updatedClient.Name)),
	})
	// nil means "unchanged", so it is kept as null like the request had it.
	s.record(ctx, tenantID, "update_connection", "client", ClientUUID, auditlog.Change{After: map[string]any{
		"connection_id": connectionUUID.String(), "is_default": isDefault, "enabled": enabled,
		"display_order": displayOrder, "allow_token_exchange": allowTokenExchange,
	}})
	return ToClientServiceDataResult(updatedClient), nil
}

// RemoveConnection detaches an identity provider from a client. The built-in
// (system) provider connection cannot be removed so the in-house
// username/password login always remains available.
func (s *clientService) RemoveConnection(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, connectionUUID uuid.UUID, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.removeConnection")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var updatedClient *Client
	var capturedActorID int64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txClientRepo := s.clientRepo.WithTx(tx)
		txConnectionRepo := s.clientIdentityProviderRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		Client, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.NewNotFound("auth client")
		}

		actorUser, err := txUserRepo.FindByUUID(ctx, actorUserUUID, "UserIdentities.Tenant")
		if err != nil || actorUser == nil {
			return apperror.NewNotFoundWithReason("actor user not found")
		}
		// The actor must hold an identity in this tenant. Loading the actor only to
		// stamp an audit id left the middleware-supplied tenant as the sole trust
		// boundary on these mutations.
		if err := validateActorTenant(ctx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
			return err
		}
		capturedActorID = actorUser.UserID

		if Client.TenantID != tenantID {
			return apperror.NewNotFound("auth client")
		}

		connection, err := txConnectionRepo.FindByUUIDAndTenantID(ctx, connectionUUID.String(), tenantID)
		if err != nil || connection == nil {
			return apperror.NewNotFound("identity provider connection")
		}
		if connection.ClientID != Client.ClientID {
			return apperror.NewValidation("identity provider connection does not belong to the specified auth client")
		}
		if err := s.assertConnectionMutationKeepsClientUsable(ctx,
			tx, Client.ClientID, connection, false, false, true,
		); err != nil {
			return err
		}

		if err := txConnectionRepo.DeleteByUUIDAndTenantID(ctx, connectionUUID.String(), tenantID); err != nil {
			return err
		}

		ClientUpdated, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || ClientUpdated == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}
		updatedClient = ClientUpdated
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to remove identity provider connection")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserContexts(ctx, tenantID)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityWarn,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Identity provider connection removed from client: %s", updatedClient.Name)),
	})
	s.record(ctx, tenantID, "remove_connection", "client", ClientUUID, auditlog.Change{After: map[string]any{"connection_id": connectionUUID.String()}})
	return ToClientServiceDataResult(updatedClient), nil
}
