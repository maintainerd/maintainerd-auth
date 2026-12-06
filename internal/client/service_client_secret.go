package client

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// RotateSecret generates a new client secret, hashes it, and keeps the previous
// hash valid for gracePeriodHours (0 = revoke immediately). Returns the new
// plaintext secret exactly once — it cannot be retrieved again.
func (s *clientService) RotateSecret(ctx context.Context, clientUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID, gracePeriodHours int) (string, error) {
	ctx, span := tracer.Start(ctx, "client.rotateSecret")
	defer span.End()
	span.SetAttributes(
		attribute.String("client.uuid", clientUUID.String()),
		attribute.Int64("tenant.id", tenantID),
		attribute.Int("grace_period_hours", gracePeriodHours),
	)

	// The cap lived only in the HTTP DTO, and the gRPC handler validates nothing —
	// so a rotation with grace_period_hours = 876000 kept the compromised previous
	// secret accepted by the token endpoint for a century while the tenant saw a
	// successful rotation and a client.secret_rotated event and believed the
	// credential was revoked. Enforcing it here covers every transport.
	if gracePeriodHours < 0 || gracePeriodHours > maxSecretGracePeriodHours {
		span.SetStatus(codes.Error, "grace period out of range")
		return "", apperror.NewValidation(fmt.Sprintf(
			"grace_period_hours must be between 0 and %d (7 days)", maxSecretGracePeriodHours))
	}

	var plaintextSecret string
	var capturedActorID int64
	var rotatedClientName string

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		client, err := s.clientRepo.FindByUUIDAndTenantIDForUpdate(txCtx, clientUUID, tenantID)
		if err != nil {
			return err
		}
		if client == nil {
			return apperror.NewNotFound("auth client")
		}

		// Rotating a credential is the most sensitive mutation in this domain, so
		// the actor is resolved and checked against the tenant like every other one.
		actorUser, err := s.userRepo.FindByUUID(txCtx, actorUserUUID, "UserIdentities.Tenant")
		if err != nil || actorUser == nil {
			return apperror.NewNotFoundWithReason("actor user not found")
		}
		if err := validateActorTenant(txCtx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
			return err
		}
		capturedActorID = actorUser.UserID
		rotatedClientName = client.Name

		// Rotating a system client's secret would break the console or login UI,
		// which are configured with the seeded value.
		if client.IsSystem {
			return apperror.NewValidation("system auth client secret cannot be rotated")
		}

		// A public client has no secret to rotate, and minting one would imply a
		// credential it cannot protect.
		if IsPublicClientType(client.ClientType) {
			return apperror.NewValidation("a " + client.ClientType + " client has no client secret to rotate")
		}

		rawSecret, err := generateClientIdentifier(64)
		if err != nil {
			return err
		}
		newHash, err := hashClientSecret(txCtx, rawSecret)
		if err != nil {
			return err
		}
		// Only client_secret_jwt needs a reversible copy — it HMACs the assertion
		// with the secret, so the server must hold the plaintext. Every other method
		// verifies against the bcrypt hash, so keeping an AES-recoverable copy for
		// them was a second, weaker credential store with no consumer. Rotating a
		// client that has moved OFF client_secret_jwt clears the stale copy.
		var newEncrypted *string
		if client.TokenEndpointAuthMethod == TokenAuthMethodClientSecretJWT {
			enc, err := encryptClientSecret(rawSecret, crypto.AtRestContext(crypto.PurposeClientSecret, client.TenantID))
			if err != nil {
				return err
			}
			newEncrypted = &enc
		}
		plaintextSecret = rawSecret

		// Move current hash to previous for the grace window.
		client.PreviousSecretHash = client.SecretHash
		client.PreviousSecretEncrypted = client.SecretEncrypted
		if gracePeriodHours > 0 {
			exp := time.Now().Add(time.Duration(gracePeriodHours) * time.Hour)
			client.PreviousSecretExpiresAt = &exp
		} else {
			client.PreviousSecretHash = nil
			client.PreviousSecretEncrypted = nil
			client.PreviousSecretExpiresAt = nil
		}
		client.SecretHash = &newHash
		client.SecretEncrypted = newEncrypted

		_, err = s.clientRepo.CreateOrUpdate(txCtx, client)
		if err != nil {
			return err
		}
		// Emit client.secret_rotated inside the transaction
		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, tx, event.NewIntegrationEvent(
				event.EventTypeClientSecretRotated, 1, tenantID,
			).SetSubject(&client.ClientUUID, "client")); emitErr != nil {
				return emitErr
			}
		}
		s.record(txCtx, tenantID, "rotate_secret", "client", clientUUID, auditlog.Change{After: map[string]any{"secret_rotated": true, "grace_period_hours": gracePeriodHours}})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to rotate client secret")
		return "", err
	}

	span.SetStatus(codes.Ok, "")
	// A credential rotation with no audit record would be invisible after the
	// fact — the one mutation where that matters most.
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &capturedActorID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzAdmin,
		Severity:    authevent.AuthEventSeverityWarn,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(fmt.Sprintf("Client secret rotated: %s (grace %dh)", rotatedClientName, gracePeriodHours)),
	})
	return plaintextSecret, nil
}

// assertClientSecretJWTHasKeyMaterial refuses an update that moves a client onto
// client_secret_jwt when the server holds no reversible copy of its secret.
//
// client_secret_jwt verifies the assertion by HMAC-ing it with the secret, so the
// server needs the plaintext (oauth/authentication.go clientSecretJWTSecrets reads
// secret_encrypted). That column is written only by Create and RotateSecret — the
// two moments the server actually holds the plaintext — and only for clients already
// on this method. A client created as client_secret_basic therefore has it NULL, and
// before this check the switch succeeded and left a client whose every token request
// failed "client has no registered secret", with nothing in its config to explain it.
//
// Refusing is chosen over minting a secret here: an auto-mint would silently replace
// a credential the operator's deployed client is still using, and they would learn
// about it from the outage rather than from the API. The switch is therefore a
// create-time decision — the error says so rather than pointing at rotate-secret,
// which cannot help: rotate keys the encrypted copy off the CURRENTLY stored method,
// so rotating a client_secret_basic client still writes nothing.
//
// Switching AWAY from client_secret_jwt deliberately leaves secret_encrypted in
// place (only a rotation clears it), which is what makes the reverse switch back
// onto the method safe — hence the check is on the stored copy, not on the previous
// method alone.
func assertClientSecretJWTHasKeyMaterial(c *Client, previousAuthMethod string) error {
	if c.TokenEndpointAuthMethod != TokenAuthMethodClientSecretJWT {
		return nil
	}
	if previousAuthMethod == TokenAuthMethodClientSecretJWT || c.SecretEncrypted != nil {
		return nil
	}
	return apperror.NewValidation(
		"token_endpoint_auth_method cannot be changed to client_secret_jwt: this client's secret was issued " +
			"under a method that keeps only a one-way hash, so the server cannot sign or verify its assertions. " +
			"Create a client with token_endpoint_auth_method=client_secret_jwt instead")
}
