package runner

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
)

// resealed matches a value that opens to plain with the current key alone.
type resealed struct{ plain, aad string }

func (r resealed) Match(v driver.Value) bool {
	value, _ := v.(string)
	prefix, _ := crypto.AtRestPrefix()
	got, err := crypto.DecryptAtRest(value, r.aad)
	return err == nil && got == r.plain && len(value) > len(prefix) && value[:len(prefix)] == prefix
}

// PLT-074: a value under a retired key is sealed again under the current one,
// one that no key opens is kept and counted, and a value that somebody saved in
// the meantime is not overwritten.
func TestReencryptColumn(t *testing.T) {
	origKey, origPrev := config.AppEncryptionKey(), config.AppEncryptionPreviousKeys()
	t.Cleanup(func() { config.ReplaceAppEncryptionKey(origKey); config.ReplaceAppEncryptionPreviousKeys(origPrev) })
	oldKey, newKey, lostKey := []byte("00000000000000000000000000000001"), []byte("00000000000000000000000000000002"), []byte("00000000000000000000000000000003")
	column := sealedColumn{"webhook_endpoints", "webhook_endpoint_id", "secret_encrypted", "tenant_id", crypto.PurposeWebhookSecret}
	aad := crypto.AtRestContext(crypto.PurposeWebhookSecret, 7)
	seal := func(key []byte, plain string) string {
		config.ReplaceAppEncryptionKey(key)
		value, err := crypto.EncryptAtRest(plain, aad)
		require.NoError(t, err)
		return value
	}
	old, changed, lost := seal(oldKey, "first"), seal(oldKey, "second"), seal(lostKey, "third")
	config.ReplaceAppEncryptionKey(newKey)
	config.ReplaceAppEncryptionPreviousKeys([][]byte{oldKey})
	prefix, err := crypto.AtRestPrefix()
	require.NoError(t, err)

	db, mock := newRunnerMockDB(t)
	columns := []string{"id", "owner", "value"}
	mock.ExpectQuery(`SELECT webhook_endpoint_id AS id, tenant_id AS owner, secret_encrypted AS value FROM "webhook_endpoints"`).
		WithArgs(int64(0), prefix, reencryptBatch).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(1, 7, old).AddRow(2, 7, changed).AddRow(3, 7, lost))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "webhook_endpoints" SET "secret_encrypted"`).WithArgs(resealed{"first", aad}, int64(1), old).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "webhook_endpoints" SET "secret_encrypted"`).WithArgs(resealed{"second", aad}, int64(2), changed).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectQuery(`SELECT webhook_endpoint_id`).WithArgs(int64(3), prefix, reencryptBatch).WillReturnRows(sqlmock.NewRows(columns))

	sealed, failed, err := reencryptColumn(context.Background(), db, column)
	require.NoError(t, err)
	assert.Equal(t, 1, sealed)
	assert.Equal(t, 1, failed)
	require.NoError(t, mock.ExpectationsWereMet())

	mock.ExpectQuery(`SELECT client_id`).WillReturnError(errors.New("connection lost"))
	_, _, err = ReencryptSecrets(context.Background(), db)
	assert.ErrorContains(t, err, "clients.secret_encrypted: connection lost")

	config.ReplaceAppEncryptionKey(nil)
	_, _, err = reencryptColumn(context.Background(), db, column)
	assert.ErrorContains(t, err, "32 bytes")
}
