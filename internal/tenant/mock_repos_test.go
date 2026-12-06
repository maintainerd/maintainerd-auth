package tenant

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type mockTenantRepo struct {
	// db, when set, lets DeleteCascade write through the transaction ctx carries.
	db                *gorm.DB
	findAllFn         func(preloads ...string) ([]Tenant, error)
	findByUUIDFn      func(id any, preloads ...string) (*Tenant, error)
	findByIDFn        func(id any, preloads ...string) (*Tenant, error)
	updateByIDFn      func(id, data any) (*Tenant, error)
	findByNameFn      func(name string) (*Tenant, error)
	findSystemFn      func() (*Tenant, error)
	findPaginatedFn   func(filter TenantRepositoryGetFilter) (*PaginationResult[Tenant], error)
	createFn          func(e *Tenant) (*Tenant, error)
	createOrUpdateFn  func(e *Tenant) (*Tenant, error)
	setStatusByUUIDFn func(tenantUUID uuid.UUID, status string) error
	deleteByUUIDFn    func(id any) error
	slugNamedFn       func(slug string) (bool, error)
	slugReservedFn    func(slug string, tenantID int64, since time.Time) (bool, error)
	released          []string // slugs ReleaseSlug recorded
}

func (m *mockTenantRepo) ReleaseSlug(_ context.Context, slug string, tenantID int64) error {
	m.released = append(m.released, slug)
	return nil
}
func (m *mockTenantRepo) SlugReservedForOther(_ context.Context, slug string, tenantID int64, since time.Time) (bool, error) {
	if m.slugReservedFn != nil {
		return m.slugReservedFn(slug, tenantID, since)
	}
	return false, nil
}
func (m *mockTenantRepo) PolicyReferencesSlug(_ context.Context, slug string) (bool, error) {
	if m.slugNamedFn != nil {
		return m.slugNamedFn(slug)
	}
	return false, nil
}
func (m *mockTenantRepo) Create(_ context.Context, e *Tenant) (*Tenant, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockTenantRepo) FindAll(_ context.Context, p ...string) ([]Tenant, error) {
	if m.findAllFn != nil {
		return m.findAllFn(p...)
	}
	return nil, nil
}
func (m *mockTenantRepo) FindByUUIDs(ids []string, p ...string) ([]Tenant, error) {
	return nil, nil
}
func (m *mockTenantRepo) FindByID(_ context.Context, id any, p ...string) (*Tenant, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id, p...)
	}
	tenantID, _ := id.(int64)
	return &Tenant{TenantID: tenantID}, nil
}
func (m *mockTenantRepo) UpdateByUUID(id, data any) (*Tenant, error) { return nil, nil }
func (m *mockTenantRepo) UpdateByID(_ context.Context, id, data any) (*Tenant, error) {
	if m.updateByIDFn != nil {
		return m.updateByIDFn(id, data)
	}
	return nil, nil
}
func (m *mockTenantRepo) DeleteByID(id any) error                   { return nil }
func (m *mockTenantRepo) AnyExists(_ context.Context) (bool, error) { return false, nil }
func (m *mockTenantRepo) Paginate(_ map[string]any, _, _ int, _ ...string) (*PaginationResult[Tenant], error) {
	return nil, nil
}

func (m *mockTenantRepo) FindByUUID(_ context.Context, id any, p ...string) (*Tenant, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id, p...)
	}
	return nil, nil
}
func (m *mockTenantRepo) CreateOrUpdate(_ context.Context, e *Tenant) (*Tenant, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockTenantRepo) FindByName(_ context.Context, name string) (*Tenant, error) {
	if m.findByNameFn != nil {
		return m.findByNameFn(name)
	}
	return nil, nil
}
func (m *mockTenantRepo) FindSystem(_ context.Context) (*Tenant, error) {
	if m.findSystemFn != nil {
		return m.findSystemFn()
	}
	return &Tenant{TenantID: 999, IsSystem: true}, nil
}
func (m *mockTenantRepo) FindPaginated(_ context.Context, f TenantRepositoryGetFilter) (*PaginationResult[Tenant], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(f)
	}
	return &PaginationResult[Tenant]{}, nil
}
func (m *mockTenantRepo) SetStatusByUUID(_ context.Context, id uuid.UUID, s string) error {
	if m.setStatusByUUIDFn != nil {
		return m.setStatusByUUIDFn(id, s)
	}
	return nil
}
func (m *mockTenantRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}

// DeleteCascade writes through the transaction ctx carries, as the real one does.
func (m *mockTenantRepo) DeleteCascade(ctx context.Context, tenantID int64, cascadeModels []any) error {
	if m.db == nil {
		return nil
	}
	for _, model := range cascadeModels {
		if err := database.Conn(ctx, m.db).Where("tenant_id = ?", tenantID).Delete(model).Error; err != nil {
			return err
		}
	}
	return nil
}

type mockTenantMemberRepo struct {
	findByTenantMemberUUIDFn func(uuid.UUID) (*TenantMember, error)
	findByTenantAndUserFn    func(tenantID int64, userID int64) (*TenantMember, error)
	findByTenantFn           func(TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error)
	findAllByUserFn          func(userID int64) ([]TenantMember, error)
	findOwnerByTenantIDFn    func(tenantID int64) (*TenantMember, error)
	createFn                 func(*TenantMember) (*TenantMember, error)
	createOrUpdateFn         func(*TenantMember) (*TenantMember, error)
	deleteByUUIDFn           func(any) error
}

func (m *mockTenantMemberRepo) CreateOrUpdate(_ context.Context, e *TenantMember) (*TenantMember, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}
func (m *mockTenantMemberRepo) FindAll(_ ...string) ([]TenantMember, error) { return nil, nil }
func (m *mockTenantMemberRepo) FindByUUID(_ any, _ ...string) (*TenantMember, error) {
	return nil, nil
}
func (m *mockTenantMemberRepo) FindByUUIDs(_ []string, _ ...string) ([]TenantMember, error) {
	return nil, nil
}
func (m *mockTenantMemberRepo) FindByID(_ any, _ ...string) (*TenantMember, error) {
	return nil, nil
}
func (m *mockTenantMemberRepo) UpdateByUUID(_, _ any) (*TenantMember, error) { return nil, nil }
func (m *mockTenantMemberRepo) UpdateByID(_, _ any) (*TenantMember, error)   { return nil, nil }
func (m *mockTenantMemberRepo) DeleteByID(_ any) error                       { return nil }
func (m *mockTenantMemberRepo) Paginate(_ map[string]any, _, _ int, _ ...string) (*PaginationResult[TenantMember], error) {
	return nil, nil
}
func (m *mockTenantMemberRepo) FindAllByUser(_ context.Context, uID int64) ([]TenantMember, error) {
	if m.findAllByUserFn != nil {
		return m.findAllByUserFn(uID)
	}
	return nil, nil
}

func (m *mockTenantMemberRepo) FindByTenantMemberUUID(_ context.Context, id uuid.UUID) (*TenantMember, error) {
	if m.findByTenantMemberUUIDFn != nil {
		return m.findByTenantMemberUUIDFn(id)
	}
	return nil, nil
}
func (m *mockTenantMemberRepo) FindByTenantAndUser(_ context.Context, tID, uID int64) (*TenantMember, error) {
	if tID == 999 && uID == 99 {
		return &TenantMember{TenantID: tID, UserID: uID, Role: shared.TenantRoleMember}, nil
	}
	if m.findByTenantAndUserFn != nil {
		return m.findByTenantAndUserFn(tID, uID)
	}
	return nil, nil
}
func (m *mockTenantMemberRepo) FindByTenant(_ context.Context, filter TenantMemberRepositoryListFilter) (*PaginationResult[TenantMember], error) {
	if m.findByTenantFn != nil {
		return m.findByTenantFn(filter)
	}
	return &PaginationResult[TenantMember]{}, nil
}
func (m *mockTenantMemberRepo) Create(_ context.Context, e *TenantMember) (*TenantMember, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockTenantMemberRepo) DeleteByUUID(_ context.Context, id any) error {
	if m.deleteByUUIDFn != nil {
		return m.deleteByUUIDFn(id)
	}
	return nil
}
func (m *mockTenantMemberRepo) FindOwnerByTenantID(_ context.Context, tenantID int64) (*TenantMember, error) {
	if m.findOwnerByTenantIDFn != nil {
		return m.findOwnerByTenantIDFn(tenantID)
	}
	return nil, nil
}

type mockTenantSettingRepo struct {
	findByTenantIDFn func(int64) (*TenantSetting, error)
	createFn         func(*TenantSetting) (*TenantSetting, error)
	createOrUpdateFn func(*TenantSetting) (*TenantSetting, error)
	mergeConfigFn    func(tenantID int64, column string, patch []byte) (*TenantSetting, error)
}

func (m *mockTenantSettingRepo) MergeConfig(ctx context.Context, tid int64, column string, patch []byte) (*TenantSetting, error) {
	if m.mergeConfigFn != nil {
		return m.mergeConfigFn(tid, column, patch)
	}
	return m.FindByTenantID(ctx, tid)
}
func (m *mockTenantSettingRepo) FindAll(_ ...string) ([]TenantSetting, error) { return nil, nil }
func (m *mockTenantSettingRepo) FindByUUID(_ any, _ ...string) (*TenantSetting, error) {
	return nil, nil
}
func (m *mockTenantSettingRepo) FindByUUIDs(_ []string, _ ...string) ([]TenantSetting, error) {
	return nil, nil
}
func (m *mockTenantSettingRepo) FindByID(_ any, _ ...string) (*TenantSetting, error) {
	return nil, nil
}
func (m *mockTenantSettingRepo) UpdateByUUID(_, _ any) (*TenantSetting, error) { return nil, nil }
func (m *mockTenantSettingRepo) UpdateByID(_, _ any) (*TenantSetting, error)   { return nil, nil }
func (m *mockTenantSettingRepo) DeleteByUUID(_ any) error                      { return nil }
func (m *mockTenantSettingRepo) DeleteByID(_ any) error                        { return nil }
func (m *mockTenantSettingRepo) Paginate(_ map[string]any, _, _ int, _ ...string) (*PaginationResult[TenantSetting], error) {
	return nil, nil
}
func (m *mockTenantSettingRepo) FindByTenantID(_ context.Context, tid int64) (*TenantSetting, error) {
	if m.findByTenantIDFn != nil {
		return m.findByTenantIDFn(tid)
	}
	return nil, nil
}
func (m *mockTenantSettingRepo) Create(_ context.Context, e *TenantSetting) (*TenantSetting, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockTenantSettingRepo) CreateOrUpdate(_ context.Context, e *TenantSetting) (*TenantSetting, error) {
	if m.createOrUpdateFn != nil {
		return m.createOrUpdateFn(e)
	}
	return e, nil
}

type mockTenantSettingService struct {
	getFn                     func(int64) (*TenantSettingServiceDataResult, error)
	getRateLimitConfigFn      func(int64) (map[string]any, error)
	getAuditConfigFn          func(int64) (map[string]any, error)
	getMaintenanceConfigFn    func(int64) (map[string]any, error)
	updateRateLimitConfigFn   func(int64, map[string]any) (*TenantSettingServiceDataResult, error)
	updateAuditConfigFn       func(int64, map[string]any) (*TenantSettingServiceDataResult, error)
	updateMaintenanceConfigFn func(int64, map[string]any) (*TenantSettingServiceDataResult, error)
}

func (m *mockTenantSettingService) Get(_ context.Context, tid int64) (*TenantSettingServiceDataResult, error) {
	if m.getFn != nil {
		return m.getFn(tid)
	}
	return nil, nil
}
func (m *mockTenantSettingService) GetRateLimitConfig(_ context.Context, tid int64) (map[string]any, error) {
	if m.getRateLimitConfigFn != nil {
		return m.getRateLimitConfigFn(tid)
	}
	return nil, nil
}
func (m *mockTenantSettingService) GetAuditConfig(_ context.Context, tid int64) (map[string]any, error) {
	if m.getAuditConfigFn != nil {
		return m.getAuditConfigFn(tid)
	}
	return nil, nil
}
func (m *mockTenantSettingService) GetMaintenanceConfig(_ context.Context, tid int64) (map[string]any, error) {
	if m.getMaintenanceConfigFn != nil {
		return m.getMaintenanceConfigFn(tid)
	}
	return nil, nil
}
func (m *mockTenantSettingService) UpdateRateLimitConfig(_ context.Context, tid int64, cfg map[string]any) (*TenantSettingServiceDataResult, error) {
	if m.updateRateLimitConfigFn != nil {
		return m.updateRateLimitConfigFn(tid, cfg)
	}
	return nil, nil
}
func (m *mockTenantSettingService) UpdateAuditConfig(_ context.Context, tid int64, cfg map[string]any) (*TenantSettingServiceDataResult, error) {
	if m.updateAuditConfigFn != nil {
		return m.updateAuditConfigFn(tid, cfg)
	}
	return nil, nil
}
func (m *mockTenantSettingService) UpdateMaintenanceConfig(_ context.Context, tid int64, cfg map[string]any) (*TenantSettingServiceDataResult, error) {
	if m.updateMaintenanceConfigFn != nil {
		return m.updateMaintenanceConfigFn(tid, cfg)
	}
	return nil, nil
}
