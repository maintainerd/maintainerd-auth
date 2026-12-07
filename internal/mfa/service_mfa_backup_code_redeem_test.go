package mfa

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

// recordingBackupCodeRepo records which code MarkUsed spends.
type recordingBackupCodeRepo struct {
	mockMFABackupCodeRepo
	marked []int64
}

func (r *recordingBackupCodeRepo) MarkUsed(_ context.Context, id int64) error {
	r.marked = append(r.marked, id)
	return r.markUsedErr
}

// Account recovery spends a backup code through mfa, which owns them
// (ADR-0005): only an unused bcrypt row that matches is marked used.
func TestMFAService_RedeemBackupCode(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("12345678"), bcrypt.MinCost)
	require.NoError(t, err)
	rows := []UserMFABackupCode{
		{BackupCodeID: 1, CodeHash: "not-a-bcrypt-hash"},
		{BackupCodeID: 2, CodeHash: string(hash)},
	}

	cases := []struct {
		name       string
		repo       mockMFABackupCodeRepo
		code       string
		want       bool
		wantErr    string
		wantMarked []int64
	}{
		{name: "match", repo: mockMFABackupCodeRepo{findUnused: rows}, code: "12345678", want: true, wantMarked: []int64{2}},
		{name: "no match", repo: mockMFABackupCodeRepo{findUnused: rows}, code: "87654321"},
		{name: "lookup error", repo: mockMFABackupCodeRepo{findUnusedErr: assert.AnError}, code: "12345678", wantErr: "failed to verify backup code"},
		{name: "spent concurrently", repo: mockMFABackupCodeRepo{findUnused: rows, markUsedErr: assert.AnError}, code: "12345678", wantErr: "failed to mark backup code as used", wantMarked: []int64{2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &recordingBackupCodeRepo{mockMFABackupCodeRepo: tc.repo}
			ok, err := (&mfaService{mfaBackupCodeRepo: repo}).RedeemBackupCode(context.Background(), mfaTestUserID, tc.code)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, ok)
			assert.Equal(t, tc.wantMarked, repo.marked)
		})
	}
}
