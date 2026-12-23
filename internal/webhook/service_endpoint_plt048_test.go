package webhook

import (
	"context"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// PLT-049: a rotation returns the new secret once; an ordinary edit returns none.
func TestWebhookEndpointService_Update_RotationReturnsTheNewSecretOnce(t *testing.T) {
	newSvc := func(ep *WebhookEndpoint) WebhookEndpointService {
		return newWebhookEndpointSvc(&mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(_ uuid.UUID, _ int64) (*WebhookEndpoint, error) { return ep, nil },
			updateByUUIDFn:        func(_ any, data any) (*WebhookEndpoint, error) { return data.(*WebhookEndpoint), nil },
		})
	}

	t.Run("rotate_secret returns the new secret, which differs from the stored one", func(t *testing.T) {
		ep := newWebhookEndpoint(1)
		old := ep.SecretEncrypted
		res, err := newSvc(ep).Update(context.Background(), 1, ep.WebhookEndpointUUID, "https://example.com/hook", true, true, nil, nil, "", shared.StatusActive)
		require.NoError(t, err)
		assert.NotEmpty(t, res.SigningSecret)
		assert.NotEqual(t, old, ep.SecretEncrypted)
		assert.NotContains(t, ep.SecretEncrypted, res.SigningSecret, "the stored secret is encrypted")
	})

	t.Run("an update without rotation returns no secret", func(t *testing.T) {
		ep := newWebhookEndpoint(1)
		res, err := newSvc(ep).Update(context.Background(), 1, ep.WebhookEndpointUUID, "https://example.com/hook", false, true, nil, nil, "", shared.StatusActive)
		require.NoError(t, err)
		assert.Empty(t, res.SigningSecret)
		assert.Empty(t, toWebhookEndpointResponseDTO(*res).SigningSecret)
	})
}

// PLT-048: a zero retry count is a value, not "unset". GORM drops a zero value
// from an INSERT when the column has a default, so the write is checked where
// the zero is dropped: the SQL the repository sends.
func TestWebhookEndpointRepository_StoresZeroRetries(t *testing.T) {
	t.Run("create inserts max_retries 0", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "webhook_endpoints" \(.*"max_retries".*"timeout_seconds".*\) VALUES`).
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"webhook_endpoint_id"}).AddRow(1))
		mock.ExpectCommit()
		created, err := NewWebhookEndpointRepository(db).Create(context.Background(), &WebhookEndpoint{
			TenantID: 1, URL: "https://example.com/hook", Status: shared.StatusActive, MaxRetries: 0, TimeoutSeconds: 30,
		})
		require.NoError(t, err)
		// GORM writes a column default into the struct, and into the INSERT, in
		// place of a zero value.
		assert.Equal(t, 0, created.MaxRetries)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("update writes max_retries 0, subscribe_all false and an emptied description", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		id := uuid.New()
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "webhook_endpoints" SET "url"=\$1,"secret_encrypted"=\$2,"subscribe_all"=\$3,"max_retries"=\$4,"timeout_seconds"=\$5,"description"=\$6,"status"=\$7,"updated_at"=\$8 WHERE webhook_endpoint_uuid = \$9 AND tenant_id = \$10`).
			WithArgs("https://example.com/hook", "enc", false, 0, 30, "", shared.StatusActive, sqlmock.AnyArg(), id, int64(1)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`SELECT \* FROM "webhook_endpoints" WHERE webhook_endpoint_uuid = \$1`).
			WithArgs(id, int64(1), 1).
			WillReturnRows(addWebhookEndpointRow(webhookEndpointRows(), 1, id, 1, shared.StatusActive, time.Now()))
		mock.ExpectCommit()
		_, err := NewWebhookEndpointRepository(db).UpdateByUUID(context.Background(), id, &WebhookEndpoint{
			TenantID: 1, URL: "https://example.com/hook", SecretEncrypted: "enc", SubscribeAll: false, MaxRetries: 0,
			TimeoutSeconds: 30, Description: "", Status: shared.StatusActive,
		})
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("an update without the tenant's endpoint is refused", func(t *testing.T) {
		db, _ := newWebhookEndpointMockGormDB(t)
		repo := NewWebhookEndpointRepository(db)
		_, err := repo.UpdateByUUID(context.Background(), uuid.New(), map[string]any{"status": "inactive"})
		require.Error(t, err)
		_, err = repo.UpdateByUUID(context.Background(), uuid.New(), &WebhookEndpoint{URL: "https://example.com/hook"})
		require.Error(t, err, "no tenant, no write")
	})
}

func TestWebhookEndpointDTO_RefusesZeroTimeoutAndLongURL(t *testing.T) {
	zero := 0
	long := "https://example.com/" + strings.Repeat("a", 2049-len("https://example.com/"))

	t.Run("create refuses timeout_seconds 0 and accepts max_retries 0", func(t *testing.T) {
		d := validWebhookCreate()
		d.TimeoutSeconds = &zero
		err := d.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "at least 1 second")

		d = validWebhookCreate()
		d.MaxRetries = &zero
		assert.NoError(t, d.Validate())
	})
	t.Run("update refuses timeout_seconds 0", func(t *testing.T) {
		d := WebhookEndpointUpdateRequestDTO{URL: "https://example.com/hook", TimeoutSeconds: &zero}
		require.Error(t, d.Validate())
	})
	t.Run("a URL over 2048 characters is refused on both", func(t *testing.T) {
		c := validWebhookCreate()
		c.URL = long
		err := c.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "2048")
		require.Error(t, WebhookEndpointUpdateRequestDTO{URL: long}.Validate())
	})
	t.Run("the length counts characters, not bytes", func(t *testing.T) {
		// 1,100 two-byte characters: 2,200 bytes but well inside 2048 characters.
		u := "https://example.com/" + strings.Repeat("é", 1100)
		d := validWebhookCreate()
		d.URL = u
		if err := d.Validate(); err != nil {
			assert.NotContains(t, err.Error(), "2048")
		}
	})
}
