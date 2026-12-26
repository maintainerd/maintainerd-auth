package seeder

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	model "github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func SeedIdentityProviders(db *gorm.DB, tenantID int64) (*model.IdentityProvider, error) {
	var existing model.IdentityProvider

	// Check if a default identity provider already exists
	err := db.
		Where("name = ? AND tenant_id = ?", "maintainerd", tenantID).
		First(&existing).Error

	if err == nil {
		slog.InfoContext(db.Statement.Context, "Default identity provider already exists, skipping", "id", existing.IdentityProviderID)
		return &existing, nil
	}

	if !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.ErrorContext(db.Statement.Context, "Error checking default identity provider", "error", err)
		return nil, err
	}

	idpIdentifier, err := crypto.GenerateIdentifier(15)
	if err != nil {
		return nil, fmt.Errorf("failed to generate identifier: %w", err)
	}

	// Create a new default identity provider
	provider := model.IdentityProvider{
		IdentityProviderUUID: uuid.New(),
		Name:                 "maintainerd",
		DisplayName:          "Built-in Authentication System",
		Provider:             "maintainerd",
		ProviderType:         shared.IDPTypeSystem,
		Identifier:           idpIdentifier,
		// Explicit: the model no longer relies on a GORM column default (IDP-042).
		AllowRegistration: true,
		Config: datatypes.JSON([]byte(`{
			"allow_registration": true,
			"allow_login": true,
			"allow_password_reset": true,
			"require_email_verify": false,
			"require_phone_verify": false,
			"require_mfa": false,
			"allow_mfa_enrollment": true,
			"session_timeout_min": 60,
			"refresh_timeout_min": 1440,
			"max_login_attempts": 5,
			"lockout_duration_min": 15
		}`)),
		TenantID:  tenantID,
		Status:    "active",
		IsDefault: true,
		IsSystem:  true,
	}

	if err := db.Create(&provider).Error; err != nil {
		slog.ErrorContext(db.Statement.Context, "Failed to seed default identity provider", "error", err)
		return nil, err
	}

	slog.InfoContext(db.Statement.Context, "Default identity provider seeded", "id", provider.IdentityProviderID)
	return &provider, nil
}
