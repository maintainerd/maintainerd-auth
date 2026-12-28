package branding

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
)

// captureAuditLogger keeps every audit row a service writes.
type captureAuditLogger struct{ entries []auditlog.LogEntry }

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	return nil
}

func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

// discardAudit is the recorder of tests that do not look at audit rows.
func discardAudit() *auditlog.Recorder {
	rec, err := auditlog.NewRecorder(&captureAuditLogger{}, nil)
	if err != nil {
		panic(err)
	}
	return rec
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func auditChanges(t *testing.T, e auditlog.LogEntry) map[string]map[string]any {
	t.Helper()
	var c map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(e.Changes), &c))
	return c
}

func TestNewBrandingServices_RequireAnAuditRecorder(t *testing.T) {
	_, err := NewBrandingService(&mockBrandingRepo{}, nil)
	require.Error(t, err)
	_, err = NewEmailTemplateService(&mockEmailTemplateRepo{}, nil, nil)
	require.Error(t, err)
	_, err = NewSMSTemplateService(&mockSMSTemplateRepo{}, nil, nil)
	require.Error(t, err)
}

func TestBrandingService_RecordsAudit(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()
	existing := func() *Branding {
		return &Branding{BrandingID: 4, BrandingUUID: id, TenantID: 9, Name: "custom", CompanyName: "Old Co", LogoData: []byte("png-bytes")}
	}

	t.Run("create", func(t *testing.T) {
		rec, logs := testAudit(t)
		svc := must(NewBrandingService(&mockBrandingRepo{}, rec))
		_, err := svc.Create(ctx, 9, "custom", "Acme", "", "", nil, "", "", "")
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, "branding.create", e.Action)
		assert.Equal(t, "branding", e.ResourceType)
		assert.Equal(t, int64(9), e.TenantID)
		assert.Equal(t, "Acme", auditChanges(t, e)["after"]["company_name"])
	})

	t.Run("update by uuid keeps before and after", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockBrandingRepo{findByUUIDFn: func(uuid.UUID) (*Branding, error) { return existing(), nil }}
		svc := must(NewBrandingService(repo, rec))
		_, err := svc.UpdateByUUID(ctx, id, 9, "custom", "New Co", "", "", nil, "", "", "")
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, "branding.update", e.Action)
		assert.Equal(t, id.String(), e.ResourceID)
		c := auditChanges(t, e)
		assert.Equal(t, "Old Co", c["before"]["company_name"])
		assert.Equal(t, "New Co", c["after"]["company_name"])
		assert.NotContains(t, e.Changes, "png-bytes")
	})

	t.Run("delete", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockBrandingRepo{findByUUIDFn: func(uuid.UUID) (*Branding, error) { return existing(), nil }}
		svc := must(NewBrandingService(repo, rec))
		require.NoError(t, svc.Delete(ctx, id, 9))
		require.Len(t, logs.entries, 1)
		assert.Equal(t, "branding.delete", logs.entries[0].Action)
		assert.Equal(t, "custom", auditChanges(t, logs.entries[0])["before"]["name"])
	})

	t.Run("activate", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockBrandingRepo{findByUUIDFn: func(uuid.UUID) (*Branding, error) { return existing(), nil }}
		svc := must(NewBrandingService(repo, rec))
		_, err := svc.Activate(ctx, id, 9)
		require.NoError(t, err)
		require.Len(t, logs.entries, 1)
		assert.Equal(t, "branding.activate", logs.entries[0].Action)
	})

	t.Run("logo upload records the size, not the bytes", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockBrandingRepo{findByUUIDFn: func(uuid.UUID) (*Branding, error) { return existing(), nil }}
		svc := must(NewBrandingService(repo, rec))
		require.NoError(t, svc.SetLogoData(ctx, id, []byte("new-logo-bytes"), "image/png"))
		require.Len(t, logs.entries, 1)
		e := logs.entries[0]
		assert.Equal(t, "branding.set_logo", e.Action)
		assert.Equal(t, int64(9), e.TenantID)
		assert.NotContains(t, e.Changes, "new-logo-bytes")
		assert.EqualValues(t, len("new-logo-bytes"), auditChanges(t, e)["after"]["size"])
	})

	t.Run("a refused or failed write records nothing", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockBrandingRepo{
			findByUUIDFn: func(uuid.UUID) (*Branding, error) { b := existing(); b.IsSystem = true; return b, nil },
		}
		svc := must(NewBrandingService(repo, rec))
		require.Error(t, svc.Delete(ctx, id, 9))
		require.Error(t, svc.Delete(ctx, id, 10)) // another tenant's theme

		failing := &mockBrandingRepo{
			findByUUIDFn: func(uuid.UUID) (*Branding, error) { return existing(), nil },
			updateByIDFn: func(_, _ any) (*Branding, error) { return nil, errors.New("db down") },
		}
		svc = must(NewBrandingService(failing, rec))
		_, err := svc.UpdateByUUID(ctx, id, 9, "custom", "X", "", "", nil, "", "", "")
		require.Error(t, err)
		assert.Empty(t, logs.entries)
	})
}

func TestTemplateServices_RecordAudit(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()

	t.Run("email template update and status", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockEmailTemplateRepo{
			findByUUIDAndTenantIDFn: func(uuid.UUID, int64, ...string) (*EmailTemplate, error) {
				return &EmailTemplate{EmailTemplateUUID: id, Name: "welcome", Subject: "Old", Status: "active"}, nil
			},
			updateByUUIDFn: func(_, data any) (*EmailTemplate, error) { return data.(*EmailTemplate), nil },
		}
		svc := must(NewEmailTemplateService(repo, nil, rec))
		_, err := svc.Update(ctx, id, 2, "New", "<p>hi</p>", nil, "active")
		require.NoError(t, err)
		_, err = svc.UpdateStatus(ctx, id, 2, "inactive")
		require.NoError(t, err)

		require.Len(t, logs.entries, 2)
		assert.Equal(t, "email_template.update", logs.entries[0].Action)
		assert.Equal(t, int64(2), logs.entries[0].TenantID)
		c := auditChanges(t, logs.entries[0])
		assert.Equal(t, "Old", c["before"]["subject"])
		assert.Equal(t, "New", c["after"]["subject"])
		assert.Equal(t, "email_template.set_status", logs.entries[1].Action)
		c = auditChanges(t, logs.entries[1])
		assert.Equal(t, "active", c["before"]["status"])
		assert.Equal(t, "inactive", c["after"]["status"])
	})

	t.Run("email template system rows are refused without a row", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockEmailTemplateRepo{findByUUIDAndTenantIDFn: func(uuid.UUID, int64, ...string) (*EmailTemplate, error) {
			return &EmailTemplate{EmailTemplateUUID: id, IsSystem: true}, nil
		}}
		svc := must(NewEmailTemplateService(repo, nil, rec))
		_, err := svc.Delete(ctx, id, 2)
		require.Error(t, err)
		assert.Empty(t, logs.entries)
	})

	t.Run("sms template create and delete", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockSMSTemplateRepo{
			findByUUIDAndTenantIDFn: func(string, int64) (*SMSTemplate, error) {
				return &SMSTemplate{SMSTemplateUUID: id, Name: "otp", Message: "code {{code}}"}, nil
			},
		}
		svc := must(NewSMSTemplateService(repo, nil, rec))
		_, err := svc.Create(ctx, 2, "otp", nil, "code {{code}}", "active")
		require.NoError(t, err)
		_, err = svc.Delete(ctx, id, 2)
		require.NoError(t, err)

		require.Len(t, logs.entries, 2)
		assert.Equal(t, "sms_template.create", logs.entries[0].Action)
		assert.Equal(t, "sms_template.delete", logs.entries[1].Action)
		assert.Equal(t, id.String(), logs.entries[1].ResourceID)
		assert.Equal(t, "otp", auditChanges(t, logs.entries[1])["before"]["name"])
	})

	t.Run("a failed template write records nothing", func(t *testing.T) {
		rec, logs := testAudit(t)
		repo := &mockSMSTemplateRepo{createFn: func(*SMSTemplate) (*SMSTemplate, error) { return nil, errors.New("db down") }}
		svc := must(NewSMSTemplateService(repo, nil, rec))
		_, err := svc.Create(ctx, 2, "otp", nil, "x", "active")
		require.Error(t, err)
		assert.Empty(t, logs.entries)
	})
}

// Deleting the active theme leaves the built-in one in use, and says so.
func TestBrandingService_DeleteActiveHandsOver(t *testing.T) {
	rec, logs := testAudit(t)
	activated := []any{}
	repo := &mockBrandingRepo{
		findByUUIDFn: func(uuid.UUID) (*Branding, error) {
			return &Branding{BrandingID: 5, TenantID: 9, Name: "custom", IsActive: true}, nil
		},
		findSystemFn: func(int64) (*Branding, error) {
			return &Branding{BrandingID: 1, TenantID: 9, Name: "default", IsSystem: true}, nil
		},
		updateByIDFn: func(id, _ any) (*Branding, error) { activated = append(activated, id); return &Branding{}, nil },
	}
	require.NoError(t, must(NewBrandingService(repo, rec)).Delete(context.Background(), uuid.New(), 9))
	assert.Equal(t, []any{int64(1)}, activated)
	require.Len(t, logs.entries, 2)
	assert.Equal(t, "branding.activate", logs.entries[1].Action)
}
