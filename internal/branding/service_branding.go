package branding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
)

// BrandingServiceDataResult is the service-layer representation of a branding
// record, decoupled from the persistence layer.
type BrandingServiceDataResult struct {
	BrandingUUID          uuid.UUID
	Name                  string
	IsSystem              bool
	IsActive              bool
	Layout                string
	CompanyName           string
	LogoLabel             string
	LogoDetail            string
	ShowLogoLabel         bool
	IdentityLogoLabel     string
	IdentityShowLogoLabel bool
	LogoURL               string
	FaviconURL            string
	SupportURL            string
	PrivacyPolicyURL      string
	TermsOfServiceURL     string
	Metadata              datatypes.JSON
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// BrandingService defines business operations on tenant branding.
type BrandingService interface {
	Get(ctx context.Context, tenantID int64) (*BrandingServiceDataResult, error)
	Update(ctx context.Context, tenantID int64, name, companyName, logoURL, faviconURL string, metadata datatypes.JSON, supportURL, privacyPolicyURL, termsOfServiceURL string) (*BrandingServiceDataResult, error)
	List(ctx context.Context, tenantID int64) ([]*BrandingServiceDataResult, error)
	Create(ctx context.Context, tenantID int64, name, companyName, logoURL, faviconURL string, metadata datatypes.JSON, supportURL, privacyPolicyURL, termsOfServiceURL string) (*BrandingServiceDataResult, error)
	UpdateByUUID(ctx context.Context, brandingUUID uuid.UUID, tenantID int64, name, companyName, logoURL, faviconURL string, metadata datatypes.JSON, supportURL, privacyPolicyURL, termsOfServiceURL string) (*BrandingServiceDataResult, error)
	Activate(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (*BrandingServiceDataResult, error)
	RestoreSystem(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (*BrandingServiceDataResult, error)
	Delete(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) error
	GetPublic(ctx context.Context, tenantID int64) (*BrandingServiceDataResult, error)
	GetPublicByID(ctx context.Context, tenantID, brandingID int64) (*BrandingServiceDataResult, error)
	GetLogoData(ctx context.Context, brandingUUID uuid.UUID) ([]byte, string, error)
	SetLogoData(ctx context.Context, brandingUUID uuid.UUID, data []byte, contentType string) error
	// BrandingIDInTenant returns the id of the tenant's live theme
	// brandingUUID, 0 when the tenant has none.
	BrandingIDInTenant(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (int64, error)
}

type brandingService struct {
	brandingRepo BrandingRepository
	audit        *auditlog.Recorder
}

// NewBrandingService creates a new BrandingService. The audit recorder is
// required: every theme change records its own audit row (ARC-002).
func NewBrandingService(brandingRepo BrandingRepository, audit *auditlog.Recorder) (BrandingService, error) {
	if audit == nil {
		return nil, errors.New("branding: branding service needs an audit recorder")
	}
	return &brandingService{brandingRepo: brandingRepo, audit: audit}, nil
}

// brandingSnapshot is the audited view of a theme: everything but the logo
// bytes, which are recorded by size only.
func brandingSnapshot(b *Branding) map[string]any {
	if b == nil {
		return nil
	}
	return map[string]any{
		"name": b.Name, "company_name": b.CompanyName, "is_system": b.IsSystem, "is_active": b.IsActive,
		"logo_url": b.LogoURL, "favicon_url": b.FaviconURL, "support_url": b.SupportURL,
		"privacy_policy_url": b.PrivacyPolicyURL, "terms_of_service_url": b.TermsOfServiceURL,
		"metadata": json.RawMessage(metadataOrNull(b.Metadata)),
	}
}

func metadataOrNull(m datatypes.JSON) []byte {
	if len(m) == 0 || !json.Valid(m) {
		return []byte("null")
	}
	return m
}

func (s *brandingService) record(ctx context.Context, tenantID int64, action string, b *Branding, change auditlog.Change) {
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "branding." + action, ResourceType: "branding",
		ResourceID: b.BrandingUUID.String(), ResourceUUID: &b.BrandingUUID, Change: change,
	})
}

func toBrandingServiceDataResult(b *Branding) *BrandingServiceDataResult {
	return &BrandingServiceDataResult{
		BrandingUUID:          b.BrandingUUID,
		Name:                  b.Name,
		IsSystem:              b.IsSystem,
		IsActive:              b.IsActive,
		Layout:                brandingLayoutOrDefault(metadataString(b.Metadata, BrandingMetadataLayout)),
		CompanyName:           b.CompanyName,
		LogoLabel:             brandingLogoLabelOrDefault(metadataString(b.Metadata, BrandingMetadataLogoLabel), b.CompanyName, b.Name),
		LogoDetail:            metadataString(b.Metadata, BrandingMetadataLogoDetail),
		ShowLogoLabel:         metadataBool(b.Metadata, BrandingMetadataShowLogoLabel, true),
		IdentityLogoLabel:     metadataString(b.Metadata, BrandingMetadataIdentityLogoLabel),
		IdentityShowLogoLabel: metadataBool(b.Metadata, BrandingMetadataIdentityShowLogoLabel, true),
		LogoURL:               b.LogoURL,
		FaviconURL:            b.FaviconURL,
		SupportURL:            b.SupportURL,
		PrivacyPolicyURL:      b.PrivacyPolicyURL,
		TermsOfServiceURL:     b.TermsOfServiceURL,
		Metadata:              b.Metadata,
		CreatedAt:             b.CreatedAt,
		UpdatedAt:             b.UpdatedAt,
	}
}

// metadataString reads a string value from branding metadata.
func metadataString(metadata datatypes.JSON, key string) string {
	if len(metadata) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(metadata, &m); err != nil {
		return ""
	}
	value, _ := m[key].(string)
	return value
}

// metadataBool reads a boolean value from branding metadata, falling back to
// fallback when the key is absent or not a boolean.
func metadataBool(metadata datatypes.JSON, key string, fallback bool) bool {
	if len(metadata) == 0 {
		return fallback
	}
	var m map[string]any
	if err := json.Unmarshal(metadata, &m); err != nil {
		return fallback
	}
	value, ok := m[key].(bool)
	if !ok {
		return fallback
	}
	return value
}

// setMetadataString writes a string value into branding metadata, returning the
// updated payload.
func setMetadataString(metadata datatypes.JSON, key, value string) datatypes.JSON {
	m := map[string]any{}
	if len(metadata) > 0 {
		_ = json.Unmarshal(metadata, &m)
	}
	m[key] = value
	out, err := json.Marshal(m)
	if err != nil {
		return metadata
	}
	return datatypes.JSON(out)
}

func brandingLogoLabelOrDefault(label, companyName, name string) string {
	if label != "" {
		return label
	}
	if companyName != "" {
		return companyName
	}
	if name != "" {
		return name
	}
	return "Maintainerd-Auth"
}

func brandingLayoutOrDefault(layout string) string {
	if layout == "" {
		return shared.BrandingLayoutCentered
	}
	return layout
}

func validateBrandingLayout(layout string) error {
	switch layout {
	case shared.BrandingLayoutCentered, shared.BrandingLayoutFullPage, shared.BrandingLayoutSplit:
		return nil
	default:
		return apperror.NewValidation("layout must be centered, full_page, or split")
	}
}

// Get retrieves the active branding for a tenant, falling back to the system
// branding if no custom active record exists.
func (s *brandingService) Get(ctx context.Context, tenantID int64) (*BrandingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "branding.get")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	b, err := s.brandingRepo.FindActive(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get branding failed")
		return nil, err
	}
	if b == nil {
		// No custom theme and no system theme: only possible before seeding.
		return nil, apperror.NewNotFoundWithReason("branding not found")
	}

	span.SetStatus(codes.Ok, "")
	return toBrandingServiceDataResult(b), nil
}

// Update is used to upsert a custom (non-system) branding record. If no custom
// record exists, one is created. The system branding record cannot be modified
// through this method.
func (s *brandingService) Update(ctx context.Context, tenantID int64, name, companyName, logoURL, faviconURL string, metadata datatypes.JSON, supportURL, privacyPolicyURL, termsOfServiceURL string) (*BrandingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "branding.update")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	branding, err := s.brandingRepo.FindByTenantID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	if branding != nil && branding.IsSystem {
		return nil, apperror.NewValidation("system branding cannot be modified — create a custom branding instead")
	}

	before := brandingSnapshot(branding)
	isNew := branding == nil
	if isNew {
		branding = &Branding{TenantID: tenantID}
	}

	branding.Name = name
	branding.CompanyName = companyName
	branding.LogoURL = logoURL
	branding.FaviconURL = faviconURL
	if metadata != nil {
		branding.Metadata = metadata
	}
	branding.SupportURL = supportURL
	branding.PrivacyPolicyURL = privacyPolicyURL
	branding.TermsOfServiceURL = termsOfServiceURL

	updated := branding
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if isNew {
			updated, err = s.brandingRepo.Create(ctx, branding)
		} else {
			_, err = s.brandingRepo.UpdateByID(ctx, branding.BrandingID, brandingEditColumns(branding, true, metadata != nil))
		}
		if err != nil {
			return err
		}
		s.record(ctx, tenantID, "update", updated, auditlog.Change{Before: before, After: brandingSnapshot(updated)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update branding failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toBrandingServiceDataResult(updated), nil
}

// Activate sets a specific branding record as the active one for the tenant.
// Deactivates all other non-system records for the tenant first, then activates
// the requested one. The system branding record cannot be activated/deactivated
// through this method (it auto-activates as fallback).
func (s *brandingService) Activate(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (*BrandingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "branding.activate")
	defer span.End()

	b, err := s.brandingRepo.FindByUUID(ctx, brandingUUID)
	if err != nil || b == nil || b.TenantID != tenantID {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("branding not found"))
	}

	// Any branding can be activated — including system themes (e.g. light/dark);
	// activating one deactivates the rest so exactly one is active.
	b.IsActive = true
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.brandingRepo.DeactivateAll(ctx, tenantID); err != nil {
			return err
		}
		if _, err := s.brandingRepo.UpdateByID(ctx, b.BrandingID, map[string]any{"is_active": true}); err != nil {
			return err
		}
		s.record(ctx, tenantID, "activate", b, auditlog.Change{After: map[string]any{"is_active": true}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "activate branding failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toBrandingServiceDataResult(b), nil
}

// RestoreSystem resets a seeded system theme to its canonical defaults while
// preserving tenant ownership, system status, active state, and UUID.
func (s *brandingService) RestoreSystem(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (*BrandingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "branding.restore_system")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	b, err := s.brandingRepo.FindByUUID(ctx, brandingUUID)
	if err != nil || b == nil || b.TenantID != tenantID {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("branding not found"))
	}
	if !b.IsSystem {
		return nil, apperror.NewValidation("only system branding themes can be restored")
	}

	defaultTheme, ok := systemBrandingThemeDefaultByName(b.Name)
	if !ok {
		return nil, apperror.NewValidation("system branding theme does not have a seeded default")
	}

	before := brandingSnapshot(b)
	b.CompanyName = "Maintainerd"
	b.LogoURL = ""
	b.LogoData = nil
	b.LogoContentType = ""
	b.FaviconURL = ""
	b.SupportURL = ""
	b.PrivacyPolicyURL = ""
	b.TermsOfServiceURL = ""
	b.Metadata = datatypes.JSON([]byte(defaultTheme.Metadata))

	cols := brandingEditColumns(b, false, true)
	cols["logo_data"] = nil
	cols["logo_content_type"] = ""
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.brandingRepo.UpdateByID(ctx, b.BrandingID, cols); err != nil {
			return err
		}
		s.record(ctx, tenantID, "restore_system", b, auditlog.Change{Before: before, After: brandingSnapshot(b)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "restore branding failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	return toBrandingServiceDataResult(b), nil
}

func systemBrandingThemeDefaultByName(name string) (SystemBrandingThemeDefault, bool) {
	normalizedName := strings.ToLower(strings.TrimSpace(name))
	for _, theme := range SystemBrandingThemeDefaults() {
		if theme.Name == normalizedName {
			return theme, true
		}
	}
	return SystemBrandingThemeDefault{}, false
}

// Delete removes a non-system branding record. The system branding cannot be
// deleted.
func (s *brandingService) Delete(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) error {
	ctx, span := tracer.Start(ctx, "branding.delete")
	defer span.End()

	b, err := s.brandingRepo.FindByUUID(ctx, brandingUUID)
	// The tenant scope comes before the is_system check, or another tenant's
	// system branding answers differently from a missing one (TST-013).
	if err != nil || b == nil || b.TenantID != tenantID {
		return apperror.OnMiss(err, apperror.NewNotFoundWithReason("branding not found"))
	}
	if b.IsSystem {
		return apperror.NewValidation("system branding cannot be deleted")
	}

	return s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.brandingRepo.DeleteByUUID(ctx, brandingUUID); err != nil {
			return err
		}
		s.record(ctx, tenantID, "delete", b, auditlog.Change{Before: brandingSnapshot(b)})
		if !b.IsActive {
			return nil
		}
		// Every page now shows the built-in theme; the list must say so.
		system, err := s.brandingRepo.FindSystem(ctx, tenantID)
		if err != nil || system == nil {
			return err
		}
		if _, err := s.brandingRepo.UpdateByID(ctx, system.BrandingID, map[string]any{"is_active": true}); err != nil {
			return err
		}
		s.record(ctx, tenantID, "activate", system, auditlog.Change{After: map[string]any{"is_active": true}})
		return nil
	})
}

// GetPublic returns the active branding for public (unauthenticated) consumption.
func (s *brandingService) GetPublic(ctx context.Context, tenantID int64) (*BrandingServiceDataResult, error) {
	return s.Get(ctx, tenantID)
}

// GetPublicByID returns a specific tenant-owned branding record for public
// consumption. It is used when a public client has an attached theme.
func (s *brandingService) GetPublicByID(ctx context.Context, tenantID, brandingID int64) (*BrandingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "branding.get_public_by_id")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID), attribute.Int64("branding.id", brandingID))

	// Public/theming read: deliberately excludes the logo bytes. The response
	// carries logo_url and the browser fetches the image separately, so pulling
	// 256 KB here would be read and discarded on every login page render.
	b, err := s.brandingRepo.FindPublicByID(ctx, brandingID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get branding by id failed")
		return nil, err
	}
	if b == nil || b.TenantID != tenantID {
		return nil, apperror.NewNotFoundWithReason("branding not found")
	}

	span.SetStatus(codes.Ok, "")
	return toBrandingServiceDataResult(b), nil
}

func (s *brandingService) GetLogoData(ctx context.Context, brandingUUID uuid.UUID) ([]byte, string, error) {
	b, err := s.brandingRepo.FindByUUID(ctx, brandingUUID)
	if err != nil || b == nil {
		return nil, "", apperror.OnMiss(err, apperror.NewNotFound("branding"))
	}
	return b.LogoData, b.LogoContentType, nil
}

func (s *brandingService) SetLogoData(ctx context.Context, brandingUUID uuid.UUID, data []byte, contentType string) error {
	b, err := s.brandingRepo.FindByUUID(ctx, brandingUUID)
	if err != nil || b == nil {
		return apperror.OnMiss(err, apperror.NewNotFound("branding"))
	}

	allowedTypes := map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}
	if !allowedTypes[contentType] {
		return apperror.NewValidation("logo must be PNG, JPEG, or WebP")
	}

	const maxSize = 256 * 1024
	if len(data) > maxSize {
		return apperror.NewValidation("logo must be under 256 KB")
	}

	b.LogoData = data
	b.LogoContentType = contentType
	b.LogoURL = fmt.Sprintf("/public/branding/%s/logo", brandingUUID.String())

	return s.audit.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.brandingRepo.UpdateByID(ctx, b.BrandingID, map[string]any{
			"logo_data": b.LogoData, "logo_content_type": b.LogoContentType, "logo_url": b.LogoURL,
		}); err != nil {
			return err
		}
		s.record(ctx, b.TenantID, "set_logo", b, auditlog.Change{After: map[string]any{
			"logo_url": b.LogoURL, "content_type": contentType, "size": len(data),
		}})
		return nil
	})
}

// List returns every branding record (themes) for a tenant.
func (s *brandingService) List(ctx context.Context, tenantID int64) ([]*BrandingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "branding.list")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	rows, err := s.brandingRepo.FindAllByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	out := make([]*BrandingServiceDataResult, 0, len(rows))
	for i := range rows {
		out = append(out, toBrandingServiceDataResult(&rows[i]))
	}
	return out, nil
}

// Create adds a new custom branding theme for a tenant (never active or system
// on creation — activate it explicitly). The hosted-login layout is read from
// metadata and defaults to centered when absent.
func (s *brandingService) Create(ctx context.Context, tenantID int64, name, companyName, logoURL, faviconURL string, metadata datatypes.JSON, supportURL, privacyPolicyURL, termsOfServiceURL string) (*BrandingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "branding.create")
	defer span.End()
	span.SetAttributes(attribute.Int64("tenant.id", tenantID))

	layout := metadataString(metadata, BrandingMetadataLayout)
	if layout == "" {
		layout = shared.BrandingLayoutCentered
		metadata = setMetadataString(metadata, BrandingMetadataLayout, layout)
	}
	if err := validateBrandingLayout(layout); err != nil {
		return nil, err
	}

	name = strings.TrimSpace(name)
	if err := s.ensureNameFree(ctx, tenantID, name, 0); err != nil {
		return nil, err
	}

	b := &Branding{
		TenantID:          tenantID,
		Name:              name,
		CompanyName:       companyName,
		LogoURL:           logoURL,
		FaviconURL:        faviconURL,
		SupportURL:        supportURL,
		PrivacyPolicyURL:  privacyPolicyURL,
		TermsOfServiceURL: termsOfServiceURL,
	}
	if metadata != nil {
		b.Metadata = metadata
	}

	var created *Branding
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if created, err = s.brandingRepo.Create(ctx, b); err != nil {
			return err
		}
		s.record(ctx, tenantID, "create", created, auditlog.Change{After: brandingSnapshot(created)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "create branding failed")
		return nil, err
	}
	return toBrandingServiceDataResult(created), nil
}

// UpdateByUUID updates a specific branding theme. System themes can be edited
// (e.g. tweak colors) but never deleted. is_active/is_system are not changed
// here — activation is a separate action.
func (s *brandingService) UpdateByUUID(ctx context.Context, brandingUUID uuid.UUID, tenantID int64, name, companyName, logoURL, faviconURL string, metadata datatypes.JSON, supportURL, privacyPolicyURL, termsOfServiceURL string) (*BrandingServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "branding.update_by_uuid")
	defer span.End()

	b, err := s.brandingRepo.FindByUUID(ctx, brandingUUID)
	if err != nil || b == nil || b.TenantID != tenantID {
		return nil, apperror.OnMiss(err, apperror.NewNotFoundWithReason("branding not found"))
	}

	if layout := metadataString(metadata, BrandingMetadataLayout); layout != "" {
		if err := validateBrandingLayout(layout); err != nil {
			return nil, err
		}
	}

	before := brandingSnapshot(b)
	if !b.IsSystem {
		name = strings.TrimSpace(name)
		// Keeping the current name (in any letter case) is not a rename, so a
		// theme that predates the uniqueness rule can still be edited.
		if !strings.EqualFold(name, strings.TrimSpace(b.Name)) {
			if err := s.ensureNameFree(ctx, tenantID, name, b.BrandingID); err != nil {
				return nil, err
			}
		}
		b.Name = name
	}
	b.CompanyName = companyName
	b.LogoURL = logoURL
	b.FaviconURL = faviconURL
	if metadata != nil {
		b.Metadata = metadata
	}
	b.SupportURL = supportURL
	b.PrivacyPolicyURL = privacyPolicyURL
	b.TermsOfServiceURL = termsOfServiceURL

	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.brandingRepo.UpdateByID(ctx, b.BrandingID, brandingEditColumns(b, !b.IsSystem, metadata != nil)); err != nil {
			return err
		}
		s.record(ctx, tenantID, "update", b, auditlog.Change{Before: before, After: brandingSnapshot(b)})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "update branding failed")
		return nil, err
	}
	return toBrandingServiceDataResult(b), nil
}

// ensureNameFree refuses a theme name the tenant already uses, in any letter
// case, system themes included (PLT-053). exceptID is the theme being renamed.
func (s *brandingService) ensureNameFree(ctx context.Context, tenantID int64, name string, exceptID int64) error {
	themes, err := s.brandingRepo.FindAllByTenantID(ctx, tenantID)
	if err != nil {
		return err
	}
	for i := range themes {
		if themes[i].BrandingID != exceptID && strings.EqualFold(strings.TrimSpace(themes[i].Name), name) {
			return apperror.NewConflict("a branding named \"" + name + "\" already exists")
		}
	}
	return nil
}

// brandingEditColumns is the column set a theme edit writes. Writing only these
// (not the whole row read earlier) keeps a concurrent logo upload or activation
// from being reverted by a stale copy (DAT-013).
func brandingEditColumns(b *Branding, withName, withMetadata bool) map[string]any {
	cols := map[string]any{
		"company_name":         b.CompanyName,
		"logo_url":             b.LogoURL,
		"favicon_url":          b.FaviconURL,
		"support_url":          b.SupportURL,
		"privacy_policy_url":   b.PrivacyPolicyURL,
		"terms_of_service_url": b.TermsOfServiceURL,
	}
	if withName {
		cols["name"] = b.Name
	}
	if withMetadata {
		cols["metadata"] = b.Metadata
	}
	return cols
}

// BrandingIDInTenant implements BrandingService.
func (s *brandingService) BrandingIDInTenant(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (int64, error) {
	return s.brandingRepo.FindIDByUUID(ctx, brandingUUID, tenantID)
}
