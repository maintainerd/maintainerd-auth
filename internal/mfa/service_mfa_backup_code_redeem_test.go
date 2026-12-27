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

// AUN-037: codes are read off paper, so none has a character that looks like
// another, and the case, spaces and dash of what is typed do not matter.
func TestBackupCodesAreMadeForPaper(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		code, err := newBackupCode()
		require.NoError(t, err)
		require.Regexp(t, `^[2-9a-hjkmnp-z]{5}-[2-9a-hjkmnp-z]{5}$`, code)
		require.False(t, seen[code])
		seen[code] = true
	}
	const older = "S2EKOXw_OlrKyg"
	for typed, want := range map[string]string{
		"k7m2p-9xqhd":      "k7m2p-9xqhd",
		" K7M2P 9XQHD ":    "k7m2p-9xqhd",
		"k7m2p9xqhd":       "k7m2p-9xqhd",
		"k 7 m 2 p-9xqhd":  "k7m2p-9xqhd",
		" " + older + "\n": older,
		"k7m2p-9xqh0":      "k7m2p-9xqh0",
		"":                 "",
	} {
		assert.Equal(t, want, typedBackupCode(typed), "%q", typed)
	}
}

func TestRedeemBackupCode_AsTyped(t *testing.T) {
	const older = "S2EKOXw_OlrKyg"
	rows := []UserMFABackupCode{{BackupCodeID: 1, CodeHash: bcryptHash(t, "k7m2p-9xqhd")}, {BackupCodeID: 2, CodeHash: bcryptHash(t, older)}}
	svc := &mfaService{mfaBackupCodeRepo: &mockMFABackupCodeRepo{findUnused: rows}}
	for typed, want := range map[string]bool{"K7M2P 9XQHD": true, older: true, "s2ekoxw_olrkyg": false, "k7m2p-9xqhe": false} {
		got, err := svc.RedeemBackupCode(t.Context(), mfaTestUserID, typed)
		require.NoError(t, err)
		assert.Equal(t, want, got, typed)
	}
}
