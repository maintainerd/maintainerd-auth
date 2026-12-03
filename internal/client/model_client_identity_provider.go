package client

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ClientIdentityProvider enables an identity provider connection for a client.
// Clients model downstream OAuth apps; identity providers model upstream login
// systems. This join controls which login options the hosted identity app shows.
type ClientIdentityProvider struct {
	ClientIdentityProviderID   int64     `gorm:"column:client_identity_provider_id;primaryKey"`
	ClientIdentityProviderUUID uuid.UUID `gorm:"column:client_identity_provider_uuid"`
	TenantID                   int64     `gorm:"column:tenant_id;not null"`
	ClientID                   int64     `gorm:"column:client_id;not null"`
	IdentityProviderID         int64     `gorm:"column:identity_provider_id;not null"`
	IsDefault                  bool      `gorm:"column:is_default;default:false"`
	// Enabled: pointer so an explicit false persists. As a non-pointer bool with
	// a `default:` tag, GORM omitted the zero value on INSERT and the DB default
	// (TRUE) won — so a connection staged as disabled came up live, making an
	// untested federated login path an accepted login method immediately.
	Enabled      *bool `gorm:"column:enabled;default:true"`
	DisplayOrder int   `gorm:"column:display_order;default:0"`
	// AllowTokenExchange lets this client exchange this provider's tokens at
	// /federation/token (IDP-015). Off by default.
	AllowTokenExchange bool      `gorm:"column:allow_token_exchange;not null;default:false"`
	CreatedBy          *int64    `gorm:"column:created_by"`
	UpdatedBy          *int64    `gorm:"column:updated_by"`
	CreatedAt          time.Time `gorm:"column:created_at;not null;autoCreateTime"`
	UpdatedAt          time.Time `gorm:"column:updated_at;not null;autoUpdateTime"`
	DeletedAt          gorm.DeletedAt

	Client           *Client           `gorm:"foreignKey:ClientID;references:ClientID"`
	IdentityProvider *IdentityProvider `gorm:"foreignKey:IdentityProviderID;references:IdentityProviderID"`
}

func (ClientIdentityProvider) TableName() string {
	return "client_identity_providers"
}

func (cip *ClientIdentityProvider) BeforeCreate(tx *gorm.DB) error {
	if cip.ClientIdentityProviderUUID == uuid.Nil {
		cip.ClientIdentityProviderUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}
