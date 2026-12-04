package mfa

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMFAService_GetBackupCodesCount(t *testing.T) {
	bcryptHash := func(code string) string { return bcryptHash(t, code) }

	tests := []struct {
		name    string
		codes   []UserMFABackupCode
		err     error
		want    int
		wantErr string
	}{
		{
			// Fixtures now carry real bcrypt hashes: the count reports codes the
			// verifier can actually redeem, and a hash-less row is not one.
			name:  "counts unused codes",
			codes: []UserMFABackupCode{{BackupCodeID: 1, CodeHash: bcryptHash("aaa")}, {BackupCodeID: 2, CodeHash: bcryptHash("bbb")}},
			want:  2,
		},
		{
			// Regression: backup codes were briefly written under two schemes on
			// one table. A SHA-256 row can never satisfy the bcrypt verifier, so
			// reporting it as "remaining" told the user they had a recovery path
			// that could not work.
			name: "unredeemable non-bcrypt rows are not counted",
			codes: []UserMFABackupCode{
				{BackupCodeID: 1, CodeHash: bcryptHash("aaa")},
				{BackupCodeID: 2, CodeHash: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"},
			},
			want: 1,
		},
		{name: "repo error", err: errors.New("db down"), wantErr: "backup code lookup failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &mfaService{mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: tt.codes, findUnusedErr: tt.err}}

			got, err := svc.GetBackupCodesCount(t.Context(), 42)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
