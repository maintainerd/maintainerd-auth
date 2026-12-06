package app

import (
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type iamClientRepo struct {
	*database.BaseRepository[iam.Client]
}

func newIAMClientRepo(db *gorm.DB) iam.ClientRepository {
	return &iamClientRepo{database.NewBaseRepository[iam.Client](db, "client_uuid", "client_id")}
}

type iamTenantRepo struct {
	*database.BaseRepository[iam.Tenant]
}

func newIAMTenantRepo(db *gorm.DB) iam.TenantRepository {
	return &iamTenantRepo{database.NewBaseRepository[iam.Tenant](db, "tenant_uuid", "tenant_id")}
}
