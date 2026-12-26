package secpolicy

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

// PasswordHistoryRecorder is the minimal password-history writer needed by
// domains that hash a new user password.
type PasswordHistoryRecorder interface {
	AddEntry(ctx context.Context, userID int64, passwordHash string) error
	PruneExcess(ctx context.Context, userID int64, keep int) error
}

// LoadPasswordPolicy returns the effective password policy for a tenant. A
// failed read is an error: a new password must not be judged by weaker rules
// than the tenant set. A stored policy that is not valid falls back, and says so.
func LoadPasswordPolicy(ctx context.Context, repo SecuritySettingRepository, tenantID int64) (security.PasswordPolicy, error) {
	if repo == nil {
		// Not an anomaly: several call sites are constructed without a settings
		// repository and are documented to use defaults.
		return defaultPasswordPolicy(), nil
	}
	ss, err := repo.FindByTenantID(ctx, tenantID)
	if err != nil {
		return security.PasswordPolicy{}, errSettingsUnreadable(err)
	}
	if ss == nil {
		// A tenant with no row yet is expected during provisioning.
		return defaultPasswordPolicy(), nil
	}
	cfg, err := NormalizeSecuritySettingConfig(settingKeyPassword, jsonutil.JSONToMap(ss.PasswordConfig), nil)
	if err != nil {
		return passwordPolicyFallback(ctx, tenantID, "stored password config is not valid", err), nil
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return passwordPolicyFallback(ctx, tenantID, "normalized password config could not be encoded", err), nil
	}
	return security.MergePasswordPolicy(b), nil
}

// passwordPolicyFallback logs the degradation and returns the shipped defaults.
func passwordPolicyFallback(ctx context.Context, tenantID int64, reason string, err error) security.PasswordPolicy {
	slog.WarnContext(ctx, "password policy falling back to defaults; the tenant's configured policy is NOT being enforced",
		"tenant_id", tenantID,
		"reason", reason,
		"error", err,
	)
	return defaultPasswordPolicy()
}

// RecordPasswordHistory stores the latest password hash and prunes older entries
// according to the configured history count.
//
// The error is returned rather than discarded. A dropped history write is
// invisible and permanent: the entry that was supposed to stop the user cycling
// straight back to this password simply is not there, and nothing will ever
// notice. Callers decide whether that is fatal for their flow — see
// RecordPasswordHistoryBestEffort for the ones that have already committed.
func RecordPasswordHistory(ctx context.Context, repo PasswordHistoryRecorder, userID int64, historyCount int, newHash string) error {
	if repo == nil || historyCount <= 0 {
		return nil
	}
	if err := repo.AddEntry(ctx, userID, newHash); err != nil {
		return fmt.Errorf("failed to record password history: %w", err)
	}
	if err := repo.PruneExcess(ctx, userID, historyCount); err != nil {
		return fmt.Errorf("failed to prune password history: %w", err)
	}
	return nil
}

// DefaultPasswordPolicy is the shipped tenant baseline (12 chars, no composition
// rules, breach check on, no forced rotation) — the NIST 800-63B-aligned posture.
// Exported so bootstrap paths that run before a tenant's settings exist can still
// be held to the same standard.
func DefaultPasswordPolicy() security.PasswordPolicy {
	return defaultPasswordPolicy()
}

func defaultPasswordPolicy() security.PasswordPolicy {
	cfg := MustDefaultSecuritySettingConfig(settingKeyPassword)
	b, err := json.Marshal(cfg)
	if err != nil {
		return security.MergePasswordPolicy(nil)
	}
	return security.MergePasswordPolicy(b)
}
