package client

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

func (s *clientService) CreateURI(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, uri string, uriType string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.createURI")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var createdClient *Client
	var createdURI *ClientURI
	var capturedActorID int64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txClientRepo := s.clientRepo.WithTx(tx)
		txURIRepo := s.clientURIRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		// Find the auth client by UUID and tenant
		Client, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.NewNotFound("auth client")
		}

		// Get actor user with tenant info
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

		// Validate tenant ownership
		if Client.TenantID != tenantID {
			return apperror.NewNotFound("auth client")
		}

		if err := validateClientURIWrite(Client, uriType, uri); err != nil {
			return err
		}

		// Create the URI entry
		newURI := &ClientURI{
			TenantID: tenantID,
			ClientID: Client.ClientID,
			URI:      uri,
			Type:     uriType,
		}

		createdURI, err = txURIRepo.CreateOrUpdate(ctx, newURI)
		if err != nil {
			return err
		}

		// Find the auth client updated with the new URI
		ClientCreated, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || ClientCreated == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}

		createdClient = ClientCreated

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to create client uri")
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
		Description: ptr.Ptr(fmt.Sprintf("URI added to client: %s (%s)", uri, uriType)),
	})
	s.record(ctx, tenantID, "create", "client_uri", createdURI.ClientURIUUID, auditlog.Change{After: ClientURIResponseDTO{
		ClientURIUUID: createdURI.ClientURIUUID, URI: createdURI.URI, Type: createdURI.Type,
		CreatedAt: createdURI.CreatedAt, UpdatedAt: createdURI.UpdatedAt,
	}})
	return ToClientServiceDataResult(createdClient), nil
}

// errSystemClientURIs is returned for any URI write on a seeded system client
// (auth-console, auth-identity). Their redirect URIs decide where a consent-less
// management-plane authorization code is delivered, so anyone able to add one
// could phish the console (TEN-006). The seeder and setup write these rows
// through the repository, never through this service, so they are unaffected.
const errSystemClientURIs = "system client URIs are managed by setup and cannot be changed"

// validateClientURIWrite is the registration-time check shared by CreateURI and
// UpdateURI (REST and gRPC): system clients are read-only, and each type gets the
// validation its runtime consumer needs.
func validateClientURIWrite(c *Client, uriType, uri string) error {
	if c.IsSystem {
		return apperror.NewValidation(errSystemClientURIs)
	}
	switch uriType {
	case shared.ClientURITypeRedirect, shared.ClientURITypeLogout:
		// Stricter than the runtime denylist: an absolute https URI (or http
		// loopback/localhost, or a private-use scheme for a native client) with no
		// fragment and no embedded credentials.
		if err := ValidateRegisteredRedirectURI(c.ClientType, uri); err != nil {
			return apperror.NewValidation(err.Error())
		}
	case shared.ClientURITypeCORSOrigin:
		if err := ValidateRegisteredCORSOrigin(uri); err != nil {
			return apperror.NewValidation(err.Error())
		}
	default:
		// origin_uri and login_uri had no runtime effect (TEN-022); the gRPC path
		// has no DTO, so this is where they are refused for both transports.
		return apperror.NewValidation("type must be one of: redirect_uri, logout_uri, cors_origin_uri")
	}
	return nil
}

func (s *clientService) UpdateURI(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, ClientURIUUID uuid.UUID, uri string, uriType string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.updateURI")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var updatedClient *Client
	var capturedActorID int64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txClientRepo := s.clientRepo.WithTx(tx)
		txURIRepo := s.clientURIRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		// Find the auth client by UUID and tenant
		Client, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.NewNotFound("auth client")
		}

		// Get actor user with tenant info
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

		// Validate tenant ownership
		if Client.TenantID != tenantID {
			return apperror.NewNotFound("auth client")
		}

		// Find the URI entry by UUID and tenant
		existingURI, err := txURIRepo.FindByUUIDAndTenantID(ctx, ClientURIUUID.String(), tenantID)
		if err != nil || existingURI == nil {
			return apperror.NewNotFound("URI")
		}

		// Check if the URI belongs to the auth client
		if existingURI.ClientID != Client.ClientID {
			return apperror.NewValidation("URI does not belong to the specified auth client")
		}

		if err := validateClientURIWrite(Client, uriType, uri); err != nil {
			return err
		}

		// Set new values
		existingURI.URI = uri
		existingURI.Type = uriType

		// Update
		_, err = txURIRepo.CreateOrUpdate(ctx, existingURI)
		if err != nil {
			return err
		}

		// Find the auth client updated with the new URI
		ClientUpdated, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || ClientUpdated == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}

		updatedClient = ClientUpdated

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to update client uri")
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
		Description: ptr.Ptr(fmt.Sprintf("Client URI updated: %s (%s)", uri, uriType)),
	})
	result := ToClientServiceDataResult(updatedClient)
	change := auditlog.Change{}
	if result.ClientURIs != nil {
		for _, u := range *result.ClientURIs {
			if u.ClientURIUUID == ClientURIUUID {
				change.After = ClientURIResponseDTO(u)
			}
		}
	}
	s.record(ctx, tenantID, "update", "client_uri", ClientURIUUID, change)
	return result, nil
}

func (s *clientService) DeleteURI(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, ClientURIUUID uuid.UUID, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.deleteURI")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var deletedClient *Client
	var capturedActorID int64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txClientRepo := s.clientRepo.WithTx(tx)
		txURIRepo := s.clientURIRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		// Find the auth client by UUID and tenant
		Client, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || Client == nil {
			return apperror.NewNotFound("auth client")
		}

		// Get actor user with tenant info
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

		// Validate tenant ownership
		if Client.TenantID != tenantID {
			return apperror.NewNotFound("auth client")
		}

		if Client.IsSystem {
			return apperror.NewValidation(errSystemClientURIs)
		}

		// Find the URI entry by UUID and tenant
		existingURI, err := txURIRepo.FindByUUIDAndTenantID(ctx, ClientURIUUID.String(), tenantID)
		if err != nil || existingURI == nil {
			return apperror.NewNotFound("URI")
		}

		// Check if the URI belongs to the auth client
		if existingURI.ClientID != Client.ClientID {
			return apperror.NewValidation("URI does not belong to the specified auth client")
		}

		// Delete the entry
		if err := txURIRepo.DeleteByUUIDAndTenantID(ctx, ClientURIUUID.String(), tenantID); err != nil {
			return err
		}

		deletedClient = Client

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to delete client uri")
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
		Severity:    authevent.AuthEventSeverityWarn,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Client URI deleted from client: %s", deletedClient.Name)),
	})
	s.record(ctx, tenantID, "delete", "client_uri", ClientURIUUID, auditlog.Change{Before: map[string]any{"id": ClientURIUUID.String()}})
	return ToClientServiceDataResult(deletedClient), nil
}

// replaceableURITypes are the URI types ReplaceURIs accepts, in a fixed order.
var replaceableURITypes = []string{shared.ClientURITypeRedirect, shared.ClientURITypeLogout, shared.ClientURITypeCORSOrigin}

// ReplaceURIs sets a client's URIs of the given types to exactly `uris`, in one
// transaction: every URI is validated, rows already present keep their id, the
// rest are created, and rows no longer listed are deleted. A type absent from
// the map is left untouched; an empty list clears it. Replacing
// cors_origin_uri also drops legacy origin_uri rows, which meant the same
// thing (TEN-022). One write, so a client save needs one step-up and cannot
// leave the allowlist half-applied (UIX-003).
func (s *clientService) ReplaceURIs(ctx context.Context, ClientUUID uuid.UUID, tenantID int64, uris map[string][]string, actorUserUUID uuid.UUID) (*ClientServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "client.replaceURIs")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", ClientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
	)

	var updatedClient *Client
	var capturedActorID int64

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txClientRepo := s.clientRepo.WithTx(tx)
		txURIRepo := s.clientURIRepo.WithTx(tx)
		txUserRepo := s.userRepo.WithTx(tx)

		client, err := txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || client == nil || client.TenantID != tenantID {
			return apperror.NewNotFound("auth client")
		}
		actorUser, err := txUserRepo.FindByUUID(ctx, actorUserUUID, "UserIdentities.Tenant")
		if err != nil || actorUser == nil {
			return apperror.NewNotFoundWithReason("actor user not found")
		}
		if err := ValidateTenantAccess(actorUser, &Tenant{TenantID: tenantID}); err != nil {
			return err
		}
		capturedActorID = actorUser.UserID
		if client.IsSystem {
			return apperror.NewValidation(errSystemClientURIs)
		}

		for uriType := range uris {
			if !slices.Contains(replaceableURITypes, uriType) {
				return apperror.NewValidation("type must be one of: redirect_uri, logout_uri, cors_origin_uri")
			}
		}

		for _, uriType := range replaceableURITypes {
			wanted, ok := uris[uriType]
			if !ok {
				continue
			}
			keep := map[string]bool{}
			for _, uri := range wanted {
				if err := validateClientURIWrite(client, uriType, uri); err != nil {
					return err
				}
				keep[uri] = true
			}

			existing, err := txURIRepo.FindByClientIDAndType(ctx, client.ClientID, uriType, tenantID)
			if err != nil {
				return err
			}
			if uriType == shared.ClientURITypeCORSOrigin {
				legacy, err := txURIRepo.FindByClientIDAndType(ctx, client.ClientID, shared.ClientURITypeOrigin, tenantID)
				if err != nil {
					return err
				}
				existing = append(existing, legacy...)
			}
			for _, row := range existing {
				if row.Type == uriType && keep[row.URI] {
					delete(keep, row.URI) // already present: keep the row and its id
					continue
				}
				if err := txURIRepo.DeleteByUUIDAndTenantID(ctx, row.ClientURIUUID.String(), tenantID); err != nil {
					return err
				}
			}
			for _, uri := range wanted {
				if !keep[uri] {
					continue
				}
				delete(keep, uri) // a duplicate in the request is written once
				if _, err := txURIRepo.CreateOrUpdate(ctx, &ClientURI{TenantID: tenantID, ClientID: client.ClientID, URI: uri, Type: uriType}); err != nil {
					return err
				}
			}
		}

		updatedClient, err = txClientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
		if err != nil || updatedClient == nil {
			return apperror.NewNotFoundWithReason("auth client not found")
		}
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to replace client uris")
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
		Description: ptr.Ptr(fmt.Sprintf("Client URIs replaced: %s", updatedClient.Name)),
	})
	result := ToClientServiceDataResult(updatedClient)
	s.record(ctx, tenantID, "update", "client_uri", ClientUUID, auditlog.Change{After: clientURIDTOs(result.ClientURIs)})
	return result, nil
}
