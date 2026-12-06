package branding

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DAT-009: deleting a tenant template must drop its render cache, or the
// deleted text keeps being sent until the 15-minute TTL runs out.
func TestTemplateDelete_InvalidatesRenderCache(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	require.NoError(t, mr.Set("email_tpl:7:welcome", "{}"))
	require.NoError(t, mr.Set("sms_tpl:7:otp", "{}"))

	emailSvc := must(NewEmailTemplateService(&mockEmailTemplateRepo{
		findByUUIDAndTenantIDFn: func(i uuid.UUID, _ int64, _ ...string) (*EmailTemplate, error) {
			return &EmailTemplate{EmailTemplateUUID: i, Name: "welcome"}, nil
		},
		deleteByUUIDFn: func(any) error { return nil },
	}, email.NewTemplateCache(rdb), discardAudit()))
	_, err := emailSvc.Delete(context.Background(), uuid.New(), 7)
	require.NoError(t, err)
	assert.False(t, mr.Exists("email_tpl:7:welcome"), "email template cache survived delete")

	smsSvc := must(NewSMSTemplateService(&mockSMSTemplateRepo{
		findByUUIDAndTenantIDFn: func(string, int64) (*SMSTemplate, error) {
			return &SMSTemplate{Name: "otp"}, nil
		},
		deleteByUUIDFn: func(any) error { return nil },
	}, sms.NewTemplateCache(rdb), discardAudit()))
	_, err = smsSvc.Delete(context.Background(), uuid.New(), 7)
	require.NoError(t, err)
	assert.False(t, mr.Exists("sms_tpl:7:otp"), "sms template cache survived delete")
}
