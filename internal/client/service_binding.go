package client

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// boundService is the Client.Service relation a response preloads to render
// the binding (ARC-004 row 21); the binding itself is resolved through
// ServiceReader.
type boundService struct {
	ServiceID   int64     `gorm:"column:service_id"`
	ServiceUUID uuid.UUID `gorm:"column:service_uuid"`
	TenantID    int64     `gorm:"column:tenant_id"`
	Name        string    `gorm:"column:name"`
	Status      string    `gorm:"column:status"`
	IsSystem    bool      `gorm:"column:is_system"`
}

func (boundService) TableName() string { return "services" }

// resolveServiceBinding turns the requested service UUID into the internal id to
// store on the client, enforcing the rules that make the binding safe.
//
// Binding a client to a service is what makes its tokens carry the `svc` claim, and
// `svc` is the principal the policy bundle and the gRPC authorizer resolve. It is
// therefore a privilege grant, not a label:
//
//   - the service must belong to the SAME tenant, or a client could authenticate as
//     another tenant's principal;
//   - the service must be ACTIVE, mirroring the exchange path, which refuses an
//     inactive principal;
//   - only an m2m client may be bound. A public client (spa, mobile) holds no
//     secret — binding one would let anyone holding the public client_id mint
//     tokens for the service. A traditional client is a user-facing app, not a
//     machine principal.
//
// Returns (nil, nil) when no binding was requested, and (nil, nil) for an explicit
// empty string, which means "unbind". What the ACTOR may bind is checked
// separately by assertServiceBindingWithinActorAuthority.
func (s *clientService) resolveServiceBinding(ctx context.Context, tenantID int64, clientType string, serviceUUID *string) (*shared.ServiceRef, error) {
	if serviceUUID == nil || *serviceUUID == "" {
		return nil, nil
	}

	if clientType != shared.ClientTypeM2M {
		return nil, apperror.NewValidation(
			"only an m2m client can act as a service: a public client cannot keep a credential, " +
				"and a traditional client is a user-facing application")
	}

	parsed, err := uuid.Parse(*serviceUUID)
	if err != nil {
		return nil, apperror.NewValidation("service_id must be a valid UUID")
	}

	if s.services == nil {
		return nil, apperror.NewInternal("could not resolve the service", nil)
	}
	service, err := s.services.ServiceInTenant(ctx, parsed, tenantID)
	if err != nil {
		return nil, err
	}
	if service == nil {
		return nil, apperror.NewNotFound("service")
	}
	if service.Status != shared.StatusActive {
		return nil, apperror.NewValidation("the service is not active")
	}

	return service, nil
}

// serviceUUIDForClient renders the bound service as its public UUID for responses.
// The join is preloaded where available; when it is not, the binding is reported as
// absent rather than leaking the internal id.
func serviceUUIDForClient(c *Client) *string {
	if c == nil || c.ServiceID == nil || c.Service == nil {
		return nil
	}
	uuidStr := c.Service.ServiceUUID.String()
	return &uuidStr
}
