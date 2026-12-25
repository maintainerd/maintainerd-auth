package client

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// GateClient is what the pre-auth gates and the token endpoint's DPoP nonce
// gate need to know about a client named by a presented client_id: which tenant
// owns it and the few flags the gates act on. It carries no secret and no
// tenant data beyond the owning tenant's id.
type GateClient struct {
	ClientID int64  `gorm:"column:client_id"`
	TenantID int64  `gorm:"column:tenant_id"`
	Status   string `gorm:"column:status"`
	IsSystem bool   `gorm:"column:is_system"`
	Name     string `gorm:"column:name"`
	// Tagged: untagged, GORM names it "d_po_p_required" and the gate never fires (TST-012).
	DPoPRequired bool `gorm:"column:dpop_required"`
}

// IsConsole reports whether this is the tenant's seeded admin-console client,
// the operator path the maintenance gate leaves open.
func (c GateClient) IsConsole() bool {
	return c.IsSystem && c.Name == shared.SystemClientNameAuthConsole
}

// ClientGateRepository resolves a presented client_id to its owning tenant
// before any tenant is known (MTN-005 R3, ARC-004 row 20).
type ClientGateRepository interface {
	// FindGateByIdentifier returns the live client holding the OAuth client_id,
	// whatever its status (the gates fail on the tenant's status, the DPoP
	// gate on the client's), or nil when none does.
	FindGateByIdentifier(ctx context.Context, identifier string) (*GateClient, error)
}

type clientGateRepository struct{ db *gorm.DB }

func NewClientGateRepository(db *gorm.DB) ClientGateRepository {
	return &clientGateRepository{db: db}
}

// FindGateByIdentifier is deliberately not tenant scoped: clients.identifier is
// globally unique (it is the public client_id), the caller already holds it, and
// the result is the owning tenant's id, which is the thing being resolved. It
// can reach no other tenant's row than the one the identifier names.
func (r *clientGateRepository) FindGateByIdentifier(ctx context.Context, identifier string) (*GateClient, error) {
	if identifier == "" {
		return nil, nil
	}
	var row GateClient
	err := database.Conn(ctx, r.db).Model(&Client{}).
		Select("client_id, tenant_id, status, is_system, name, dpop_required").
		Where("identifier = ?", identifier).
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}
