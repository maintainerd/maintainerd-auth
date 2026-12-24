package mfa

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eraseLog records which factor tables the erasure reached, in order, and
// fails the one named in failAt.
type eraseLog struct {
	calls  []string
	failAt string
}

func (l *eraseLog) hit(name string, userID int64) error {
	l.calls = append(l.calls, name)
	if userID != mfaTestUserID {
		panic("erased another user's factors")
	}
	if l.failAt == name {
		return assert.AnError
	}
	return nil
}

type erasingEmailRepo struct {
	mockMFAEmailRepo
	log *eraseLog
}

func (r *erasingEmailRepo) DeleteByUserID(_ context.Context, id int64) error {
	return r.log.hit("email", id)
}

type erasingPhoneRepo struct {
	mockMFAPhoneRepo
	log *eraseLog
}

func (r *erasingPhoneRepo) DeleteByUserID(_ context.Context, id int64) error {
	return r.log.hit("phone", id)
}

type erasingTOTPRepo struct {
	mockMFATOTPSecretRepo
	log *eraseLog
}

func (r *erasingTOTPRepo) DeleteByUserID(_ context.Context, id int64) error {
	return r.log.hit("totp", id)
}

type erasingWebAuthnRepo struct {
	mockMFAWebAuthnCredentialRepo
	log *eraseLog
}

func (r *erasingWebAuthnRepo) DeleteAllByUserID(_ context.Context, id int64) error {
	return r.log.hit("webauthn", id)
}

type erasingBackupRepo struct {
	mockMFABackupCodeRepo
	log *eraseLog
}

func (r *erasingBackupRepo) DeleteAllByUserID(_ context.Context, id int64) error {
	return r.log.hit("backup", id)
}

// Erasure deletes the user's factors through the five repositories mfa owns
// (ADR-0005), and a failure stops it with a descriptive internal error so the
// caller's transaction rolls back.
func TestMFAService_EraseFactors(t *testing.T) {
	build := func(l *eraseLog) *mfaService {
		return &mfaService{
			emailOTPRepo:        &erasingEmailRepo{log: l},
			mfaPhoneRepo:        &erasingPhoneRepo{log: l},
			mfaTotpRepo:         &erasingTOTPRepo{log: l},
			mfaWebAuthnCredRepo: &erasingWebAuthnRepo{log: l},
			mfaBackupCodeRepo:   &erasingBackupRepo{log: l},
		}
	}
	all := []string{"email", "phone", "totp", "webauthn", "backup"}

	t.Run("every factor table", func(t *testing.T) {
		l := &eraseLog{}
		require.NoError(t, build(l).EraseFactors(context.Background(), mfaTestUserID))
		assert.Equal(t, all, l.calls)
	})
	for i, name := range all {
		t.Run("failure at "+name, func(t *testing.T) {
			l := &eraseLog{failAt: name}
			err := build(l).EraseFactors(context.Background(), mfaTestUserID)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to erase")
			assert.Equal(t, all[:i+1], l.calls)
		})
	}
}
