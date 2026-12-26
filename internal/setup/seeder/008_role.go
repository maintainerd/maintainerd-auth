package seeder

import (
	"errors"
	"log/slog"

	"github.com/google/uuid"
	model "github.com/maintainerd/maintainerd-auth/internal/iam"
	"gorm.io/gorm"
)

func SeedRoles(db *gorm.DB, tenantID int64) (map[string]model.Role, error) {
	// Define roles in order of creation (registered first, then super-admin)
	roleDefinitions := []struct {
		key  string
		role model.Role
	}{
		{
			key: "registered",
			role: model.Role{
				RoleUUID:    uuid.New(),
				Name:        "registered",
				Description: "Basic registered user with account access permissions",
				TenantID:    tenantID,
				Status:      "active",
				IsDefault:   true, // registered is the default role assigned to all users
				IsSystem:    true, // registered is a system role
			},
		},
		{
			key: "super-admin",
			role: model.Role{
				RoleUUID:    uuid.New(),
				Name:        "super-admin",
				Description: "Full system access with all permissions",
				TenantID:    tenantID,
				Status:      "active",
				IsDefault:   false, // super-admin is not the default role
				IsSystem:    true,  // super-admin is a system role
			},
		},
	}

	roleMap := make(map[string]model.Role)

	// Process roles in order to ensure registered is created first
	for _, roleDef := range roleDefinitions {
		var existing model.Role
		err := db.
			Where("name = ? AND tenant_id = ?", roleDef.role.Name, tenantID).
			First(&existing).Error

		if err == nil {
			slog.InfoContext(db.Statement.Context, "Role already exists, skipping", "name", roleDef.role.Name, "id", existing.RoleID)
			roleMap[roleDef.key] = existing
			continue
		}

		if !errors.Is(err, gorm.ErrRecordNotFound) {
			slog.ErrorContext(db.Statement.Context, "Error checking role", "name", roleDef.role.Name, "error", err)
			return nil, err
		}

		if err := db.Create(&roleDef.role).Error; err != nil {
			slog.ErrorContext(db.Statement.Context, "Failed to seed role", "name", roleDef.role.Name, "error", err)
			return nil, err
		}

		slog.InfoContext(db.Statement.Context, "Role seeded", "name", roleDef.role.Name, "id", roleDef.role.RoleID)
		roleMap[roleDef.key] = roleDef.role
	}

	return roleMap, nil
}
