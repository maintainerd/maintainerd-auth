package runner

import (
	"context"
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

// reencryptBatch is how many rows one query reads, so a large table is never
// held in memory.
const reencryptBatch = 500

// sealedColumn is a column that holds values of crypto.EncryptAtRest. owner is
// the column whose id is in the storage context.
type sealedColumn struct{ table, id, column, owner, purpose string }

// sealedColumns is every such column. The migration check
// TestReencryptSecrets_KnowsEveryEncryptedColumn fails when one is missing.
var sealedColumns = []sealedColumn{
	{"clients", "client_id", "secret_encrypted", "tenant_id", crypto.PurposeClientSecret},
	{"clients", "client_id", "previous_secret_encrypted", "tenant_id", crypto.PurposeClientSecret},
	{"identity_providers", "identity_provider_id", "provider_client_secret_encrypted", "tenant_id", crypto.PurposeIdPClientSecret},
	{"webhook_endpoints", "webhook_endpoint_id", "secret_encrypted", "tenant_id", crypto.PurposeWebhookSecret},
	{"email_config", "email_config_id", "password_encrypted", "tenant_id", crypto.PurposeEmailPassword},
	{"sms_config", "sms_config_id", "auth_token_encrypted", "tenant_id", crypto.PurposeSMSAuthToken},
	{"user_mfa_totp_secrets", "totp_secret_id", "secret", "user_id", crypto.PurposeTOTPSecret},
}

// ReencryptSecrets seals every stored secret that is not under the current
// APP_ENCRYPTION_KEY again under it, so a retired key can leave
// APP_ENCRYPTION_KEYS_PREVIOUS (PLT-074). It is safe while the server runs and
// safe to repeat: a value that changed in the meantime is left alone, since its
// writer used the current key. A value that no configured key opens is logged,
// kept as it is and counted as failed.
func ReencryptSecrets(ctx context.Context, db *gorm.DB) (sealed, failed int, err error) {
	for _, c := range sealedColumns {
		done, bad, err := reencryptColumn(ctx, db, c)
		sealed, failed = sealed+done, failed+bad
		if err != nil {
			return sealed, failed, fmt.Errorf("%s.%s: %w", c.table, c.column, err)
		}
		slog.InfoContext(ctx, "reencrypt: column done", "table", c.table, "column", c.column, "sealed", done, "failed", bad)
	}
	return sealed, failed, nil
}

func reencryptColumn(ctx context.Context, db *gorm.DB, c sealedColumn) (sealed, failed int, err error) {
	prefix, err := crypto.AtRestPrefix()
	if err != nil {
		return 0, 0, err
	}
	for last := int64(0); ; {
		var rows []struct {
			ID, Owner int64
			Value     string
		}
		if err := db.WithContext(ctx).Table(c.table).
			Select(c.id+" AS id, "+c.owner+" AS owner, "+c.column+" AS value").
			Where(c.id+" > ? AND "+c.column+" <> '' AND NOT starts_with("+c.column+", ?)", last, prefix).
			Order(c.id).Limit(reencryptBatch).Scan(&rows).Error; err != nil {
			return sealed, failed, err
		}
		if len(rows) == 0 {
			return sealed, failed, nil
		}
		for _, row := range rows {
			last = row.ID
			aad := crypto.AtRestContext(c.purpose, row.Owner)
			plain, err := crypto.DecryptAtRest(row.Value, aad)
			if err != nil {
				failed++
				slog.ErrorContext(ctx, "reencrypt: value cannot be read with any configured key", "table", c.table, "column", c.column, "id", row.ID, "error", err)
				continue
			}
			value, err := crypto.EncryptAtRest(plain, aad)
			if err != nil {
				return sealed, failed, err
			}
			result := db.WithContext(ctx).Table(c.table).Where(c.id+" = ? AND "+c.column+" = ?", row.ID, row.Value).UpdateColumn(c.column, value)
			if result.Error != nil {
				return sealed, failed, result.Error
			}
			sealed += int(result.RowsAffected)
		}
	}
}
