package mfa

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/crypto/bcrypt"
)

// GetBackupCodesCount returns the number of unused backup codes the user can
// actually redeem.
//
// It counts only bcrypt-hashed rows. Backup codes were briefly written under two
// incompatible schemes on this one table (bcrypt here, an unsalted SHA-256 in
// the account service), and a row the verifier can never match must not be
// reported as "remaining" — the SPA showed "10 codes left" for a recovery path
// that could not succeed.
func (s *mfaService) GetBackupCodesCount(ctx context.Context, userID int64) (int, error) {
	codes, err := s.mfaBackupCodeRepo.FindUnusedByUserID(ctx, userID)
	if err != nil {
		return 0, apperror.NewInternal("backup code lookup failed", err)
	}
	count := 0
	for _, c := range codes {
		if isRedeemableBackupCodeHash(c.CodeHash) {
			count++
		}
	}
	return count, nil
}

// isRedeemableBackupCodeHash reports whether a stored backup-code hash is in the
// one format the verifiers understand (bcrypt). The user package keeps its own
// copy of this check for the same table — internal/user and internal/mfa are
// siblings joined by adapters, so neither imports the other.
func isRedeemableBackupCodeHash(hash string) bool {
	_, err := bcrypt.Cost([]byte(hash))
	return err == nil
}

// RegenerateBackupCodes issues a fresh set of backup codes, replacing all existing ones.
func (s *mfaService) RegenerateBackupCodes(ctx context.Context, userID int64) ([]string, error) {
	ctx, span := tracer.Start(ctx, "mfa.regenerate_backup_codes")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	mfaPolicy := secpolicy.LoadMFAPolicy(ctx, s.secSettingRepo, mfaUserTenantID(ctx, s.db, userID))
	if !methodAllowed(mfaPolicy, "backup_code") {
		return nil, apperror.NewForbidden("Backup-code MFA is not permitted by tenant policy")
	}
	codeCount := mfaBackupCodeCount
	if mfaPolicy != nil && mfaPolicy.RecoveryCodesCount > 0 {
		codeCount = mfaPolicy.RecoveryCodesCount
	}
	plainCodes, err := s.generateAndStoreBackupCodes(ctx, userID, codeCount)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "regenerate failed")
		return nil, err
	}
	notifyMFAChange(ctx, s.db, s.userRepo, userID, email.NoticeBackupCodesRenewed)
	span.SetStatus(codes.Ok, "")
	return plainCodes, nil
}

// generateAndStoreBackupCodes generates count new backup codes,
// replaces all existing codes for the user, and returns the plaintexts.
// When count <= 0, deletes all existing codes and returns nil.
func (s *mfaService) generateAndStoreBackupCodes(ctx context.Context, userID int64, count int) ([]string, error) {
	if err := s.mfaBackupCodeRepo.DeleteAllByUserID(ctx, userID); err != nil {
		return nil, apperror.NewInternal("failed to delete existing backup codes", err)
	}
	if count <= 0 {
		return nil, nil
	}

	plainCodes := make([]string, count)
	models := make([]*UserMFABackupCode, count)
	for i := range count {
		code, err := generateBackupCodeString(mfaBackupCodeLength)
		if err != nil {
			return nil, apperror.NewInternal("backup code generation failed", err)
		}
		hash, err := hashBackupCodePassword([]byte(code), bcrypt.DefaultCost)
		if err != nil {
			return nil, apperror.NewInternal("backup code hashing failed", err)
		}
		plainCodes[i] = code
		models[i] = &UserMFABackupCode{
			UserID:   userID,
			CodeHash: string(hash),
		}
	}
	if err := s.mfaBackupCodeRepo.CreateBulk(ctx, models); err != nil {
		return nil, apperror.NewInternal("backup code storage failed", err)
	}
	return plainCodes, nil
}
