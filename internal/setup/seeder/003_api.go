package seeder

import (
	"errors"
	"fmt"
	"log/slog"

	model "github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"gorm.io/gorm"
)

func SeedAPI(db *gorm.DB, tenantID, serviceID int64) (*model.API, error) {
	var existing model.API
	err := db.Where("name = ? AND tenant_id = ?", "auth", tenantID).First(&existing).Error

	if err == nil {
		slog.InfoContext(db.Statement.Context, "API 'auth' already exists, skipping")
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("failed to check existing API: %w", err)
	}

	apiIdentifier, err := crypto.GenerateIdentifier(12)
	if err != nil {
		return nil, fmt.Errorf("failed to generate identifier: %w", err)
	}

	api := &model.API{
		TenantID:    tenantID,
		Name:        "auth",
		DisplayName: "Auth API",
		Description: "API for authentication",
		Identifier:  fmt.Sprintf("api-%s", apiIdentifier),
		Status:      "active",
		IsSystem:    true,
		ServiceID:   serviceID,
	}

	if err := db.Create(api).Error; err != nil {
		return nil, fmt.Errorf("failed to seed API: %w", err)
	}

	slog.InfoContext(db.Statement.Context, "Auth API seeded successfully")
	return api, nil
}
