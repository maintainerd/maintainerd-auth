package oauth

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// Every oauth repository reaches the database through Conn(ctx), so inside
// database.RunInTx it joins the one transaction (ADR-0005): one BEGIN, one
// COMMIT, and no transaction of its own around each write.
func TestRepositoriesJoinRunInTxTransaction(t *testing.T) {
	db, mock := newOAuthRepoMockDB(t)
	keys := NewSigningKeyRepository(db)
	revocations := NewOAuthTokenRevocationRepository(db)
	exchanges := NewOAuthTokenExchangeRepository(db)
	nonces := NewOAuthDPoPNonceRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "signing_keys"`).WillReturnRows(sqlmock.NewRows([]string{"signing_key_id"}))
	mock.ExpectQuery(`SELECT .* FROM "signing_keys"`).WillReturnRows(sqlmock.NewRows([]string{"signing_key_id"}))
	mock.ExpectQuery(`INSERT INTO "signing_keys"`).WillReturnRows(sqlmock.NewRows([]string{"signing_key_id"}).AddRow(1))
	expectOAuthUpdate(mock, "signing_keys").WillReturnResult(sqlmock.NewResult(0, 1))
	expectOAuthUpdate(mock, "signing_keys").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`INSERT INTO "oauth_token_revocations" .* ON CONFLICT \("jti"\) DO NOTHING`).WillReturnRows(sqlmock.NewRows([]string{"oauth_token_revocation_id"}).AddRow(1))
	expectOAuthCount(mock, "oauth_token_revocations").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	expectOAuthCount(mock, "oauth_token_revocations").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`INSERT INTO "oauth_token_exchanges"`).WillReturnRows(sqlmock.NewRows([]string{"oauth_token_exchange_id"}).AddRow(1))
	mock.ExpectQuery(`INSERT INTO "oauth_dpop_nonces"`).WillReturnRows(sqlmock.NewRows([]string{"oauth_dpop_nonce_id"}).AddRow(1))
	expectOAuthUpdate(mock, "oauth_dpop_nonces").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		if _, err := keys.FindActiveByTenantID(ctx, 1); err != nil {
			return err
		}
		if key, err := keys.FindByKID(ctx, "kid-1"); err != nil || key != nil {
			t.Errorf("FindByKID on no rows = %v, %v; want nil, nil", key, err)
		}
		require.NoError(t, keys.Create(ctx, &SigningKey{KID: "kid-1"}))
		require.NoError(t, keys.RetireByKID(ctx, "kid-1"))
		require.NoError(t, keys.MarkCompromised(ctx, "kid-1"))
		require.NoError(t, revocations.Revoke(ctx, &OAuthTokenRevocation{JTI: "jti-1", ExpiresAt: time.Now().Add(time.Hour)}))
		revoked, err := revocations.IsRevoked(ctx, 1, "jti-1")
		require.NoError(t, err)
		require.True(t, revoked)
		revoked, err = revocations.IsRevokedByJTI(ctx, "jti-2")
		require.NoError(t, err)
		require.False(t, revoked)
		require.NoError(t, exchanges.Record(ctx, &OAuthTokenExchange{}))
		require.NoError(t, nonces.SaveNonce(ctx, 1, 2, "nonce-1", time.Now().Add(time.Minute)))
		ok, err := nonces.ConsumeNonce(ctx, "nonce-1")
		require.NoError(t, err)
		require.True(t, ok)
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
