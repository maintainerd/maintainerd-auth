package branding

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSMSTemplateRepository_FindByNameAndTenantID(t *testing.T) {
	t.Run("active template of the tenant", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT \* FROM "sms_templates" WHERE \(name = \$1 AND status = \$2\) AND tenant_id = \$3 AND "sms_templates"\."deleted_at" IS NULL`).
			WithArgs("sms:login:otp", "active", int64(4), 1).
			WillReturnRows(sqlmock.NewRows([]string{"sms_template_id", "tenant_id", "message"}).AddRow(1, int64(4), "m"))
		got, err := NewSMSTemplateRepository(gdb).FindByNameAndTenantID(context.Background(), "sms:login:otp", 4)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "m", got.Message)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("not found", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "sms_templates"`).WillReturnRows(sqlmock.NewRows([]string{"sms_template_id"}))
		got, err := NewSMSTemplateRepository(gdb).FindByNameAndTenantID(context.Background(), "x", 4)
		require.NoError(t, err)
		assert.Nil(t, got)
	})
	t.Run("error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`FROM "sms_templates"`).WillReturnError(assert.AnError)
		_, err := NewSMSTemplateRepository(gdb).FindByNameAndTenantID(context.Background(), "x", 4)
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestEmailTemplateService_ActiveTemplate(t *testing.T) {
	plain := "p"
	repo := &mockEmailTemplateRepo{findByNameFn: func(name string) (*EmailTemplate, error) {
		switch name {
		case "have":
			return &EmailTemplate{TenantID: 4, Subject: "S", BodyHTML: "<b>", BodyPlain: &plain}, nil
		case "err":
			return nil, assert.AnError
		}
		return nil, nil
	}}
	svc := must(NewEmailTemplateService(repo, nil, discardAudit()))
	ctx := context.Background()

	got, err := svc.ActiveTemplate(ctx, 4, "have")
	require.NoError(t, err)
	assert.Equal(t, "S", got.Subject)
	assert.Equal(t, "<b>", got.BodyHTML)
	assert.Equal(t, &plain, got.BodyPlain)

	got, err = svc.ActiveTemplate(ctx, 4, "none")
	require.NoError(t, err)
	assert.Nil(t, got)
	_, err = svc.ActiveTemplate(ctx, 4, "err")
	require.ErrorIs(t, err, assert.AnError)
}

func TestSMSTemplateService_ActiveTemplate(t *testing.T) {
	repo := &mockSMSTemplateRepo{findByNameAndTenantIDFn: func(name string, tenantID int64) (*SMSTemplate, error) {
		switch name {
		case "have":
			return &SMSTemplate{TenantID: tenantID, Message: "hello"}, nil
		case "err":
			return nil, assert.AnError
		}
		return nil, nil
	}}
	svc := must(NewSMSTemplateService(repo, nil, discardAudit()))
	ctx := context.Background()

	msg, found, err := svc.ActiveTemplate(ctx, 4, "have")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "hello", msg)

	_, found, err = svc.ActiveTemplate(ctx, 4, "none")
	require.NoError(t, err)
	assert.False(t, found)
	_, _, err = svc.ActiveTemplate(ctx, 4, "err")
	require.ErrorIs(t, err, assert.AnError)
}
