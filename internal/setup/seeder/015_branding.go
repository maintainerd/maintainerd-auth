package seeder

import (
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Branding struct {
	BrandingID        int64          `gorm:"column:branding_id;primaryKey;autoIncrement"`
	BrandingUUID      uuid.UUID      `gorm:"column:branding_uuid;type:uuid;uniqueIndex;not null"`
	TenantID          int64          `gorm:"column:tenant_id;not null"`
	Name              string         `gorm:"column:name;type:varchar(100)"`
	IsSystem          bool           `gorm:"column:is_system;not null;default:false"`
	IsActive          bool           `gorm:"column:is_active;not null;default:false"`
	CompanyName       string         `gorm:"column:company_name;type:varchar(255)"`
	LogoURL           string         `gorm:"column:logo_url;type:text"`
	FaviconURL        string         `gorm:"column:favicon_url;type:text"`
	SupportURL        string         `gorm:"column:support_url;type:text"`
	PrivacyPolicyURL  string         `gorm:"column:privacy_policy_url;type:text"`
	TermsOfServiceURL string         `gorm:"column:terms_of_service_url;type:text"`
	Metadata          datatypes.JSON `gorm:"column:metadata;type:jsonb;default:'{}'"`
	CreatedAt         time.Time      `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt         time.Time      `gorm:"column:updated_at;autoUpdateTime"`
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Branding) TableName() string { return "branding" }

type systemBrandingTheme struct {
	name     string
	metadata string
	active   bool
}

// SystemBrandingThemeDefault exposes the canonical seeded system branding
// payloads for restore operations.
type SystemBrandingThemeDefault struct {
	Name     string
	Metadata string
	Active   bool
}

type legacySystemBrandingTheme struct {
	name            string
	replacementName string
	metadata        string
}

func systemBrandingThemes() []systemBrandingTheme {
	defaults := shared.SystemBrandingThemeDefaults()
	themes := make([]systemBrandingTheme, 0, len(defaults))
	for _, theme := range defaults {
		themes = append(themes, systemBrandingTheme{
			name:     theme.Name,
			metadata: theme.Metadata,
			active:   theme.Active,
		})
	}
	return themes
}

func SystemBrandingThemeDefaults() []SystemBrandingThemeDefault {
	themes := systemBrandingThemes()
	defaults := make([]SystemBrandingThemeDefault, 0, len(themes))
	for _, theme := range themes {
		defaults = append(defaults, SystemBrandingThemeDefault{
			Name:     theme.name,
			Metadata: theme.metadata,
			Active:   theme.active,
		})
	}
	return defaults
}

func legacySystemBrandingThemes() []legacySystemBrandingTheme {
	return []legacySystemBrandingTheme{
		{name: "maintainerd-light", replacementName: "light", metadata: systemBrandingMetadata("light")},
		{name: "maintainerd-dark", replacementName: "dark", metadata: systemBrandingMetadata("dark")},
	}
}

// systemBrandingMetadata is the current shared default for a system theme name;
// shared.SystemBrandingThemeDefaults is the only palette definition (UIX-211).
func systemBrandingMetadata(name string) string {
	for _, theme := range shared.SystemBrandingThemeDefaults() {
		if theme.Name == name {
			return theme.Metadata
		}
	}
	return ""
}

// RefreshSystemBranding moves every tenant's unedited system themes to the
// current defaults. A system theme an admin edited, and every tenant-created
// theme, is left byte-identical (see shared.OutdatedSystemBrandingDefault).
// It is idempotent and runs at startup, so a palette change reaches existing
// tenants, not only new ones.
func RefreshSystemBranding(db *gorm.DB) error {
	var rows []Branding
	if err := db.Where("is_system = ? AND name IN ?", true, []string{"default", "light", "dark"}).Find(&rows).Error; err != nil {
		return err
	}
	refreshed := 0
	for i := range rows {
		ok, err := refreshSystemBrandingRow(db, &rows[i])
		if err != nil {
			return err
		}
		if ok {
			refreshed++
		}
	}
	slog.Info("System branding refresh", "refreshed", refreshed, "kept", len(rows)-refreshed)
	return nil
}

func refreshSystemBrandingRow(db *gorm.DB, row *Branding) (bool, error) {
	current, ok := shared.OutdatedSystemBrandingDefault(row.Name, row.Metadata)
	if !row.IsSystem || !ok {
		return false, nil
	}
	if err := db.Model(row).Update("metadata", datatypes.JSON([]byte(current))).Error; err != nil {
		return false, err
	}
	slog.Info("Refreshed unedited system branding to the current default", "tenant_id", row.TenantID, "name", row.Name)
	return true, nil
}

func SeedBranding(db *gorm.DB, tenantID int64) error {
	// Immutable system themes: default (active), light, and dark. The active one
	// is the loaded style; admins can switch between them or add their own.
	// Idempotent — seeded by name.
	if err := normalizeLegacySystemBranding(db, tenantID); err != nil {
		return err
	}

	hasActive, err := tenantHasActiveBranding(db, tenantID)
	if err != nil {
		return err
	}

	for _, t := range systemBrandingThemes() {
		var existing Branding
		err := db.Where("tenant_id = ? AND name = ?", tenantID, t.name).First(&existing).Error
		if err == nil {
			if _, err := refreshSystemBrandingRow(db, &existing); err != nil {
				return err
			}
			if t.active && !hasActive && !existing.IsActive {
				if err := db.Model(&existing).Update("is_active", true).Error; err != nil {
					return err
				}
				hasActive = true
			}
			slog.Info("System branding already seeded", "tenant_id", tenantID, "name", t.name)
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		isActive := t.active && !hasActive
		b := Branding{
			BrandingUUID: uuid.New(),
			TenantID:     tenantID,
			Name:         t.name,
			CompanyName:  "Maintainerd",
			IsSystem:     true,
			IsActive:     isActive,
			Metadata:     datatypes.JSON([]byte(t.metadata)),
		}
		if err := db.Create(&b).Error; err != nil {
			return err
		}
		if isActive {
			hasActive = true
		}
		slog.Info("Seeded system branding", "tenant_id", tenantID, "name", t.name)
	}

	return nil
}

func normalizeLegacySystemBranding(db *gorm.DB, tenantID int64) error {
	for _, legacy := range legacySystemBrandingThemes() {
		var existing Branding
		err := db.Where(
			"tenant_id = ? AND name = ? AND is_system = ?",
			tenantID,
			legacy.name,
			true,
		).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return err
		}

		var replacement Branding
		err = db.Where(
			"tenant_id = ? AND name = ? AND is_system = ?",
			tenantID,
			legacy.replacementName,
			true,
		).First(&replacement).Error
		if err == nil {
			if existing.IsActive {
				return db.Model(&existing).Update("is_active", false).Error
			}
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		if err := db.Model(&existing).Updates(map[string]any{
			"name":      legacy.replacementName,
			"is_active": false,
			"metadata":  datatypes.JSON([]byte(legacy.metadata)),
		}).Error; err != nil {
			return err
		}
		slog.Info(
			"Normalized legacy system branding",
			"tenant_id",
			tenantID,
			"name",
			legacy.name,
			"replacement",
			legacy.replacementName,
		)
	}
	return nil
}

func tenantHasActiveBranding(db *gorm.DB, tenantID int64) (bool, error) {
	var count int64
	if err := db.Model(&Branding{}).
		Where("tenant_id = ? AND is_active = ?", tenantID, true).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}
