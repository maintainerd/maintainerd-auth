package authn

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
)

func (s *loginService) checkLockout(ctx context.Context, tenantID int64, identifier string, lockoutPolicy *security.RateLimitConfig) error {
	if s.lockoutRepo == nil || lockoutPolicy == nil {
		return nil
	}
	if !lockoutPolicy.Enabled {
		return nil
	}
	locked, err := s.lockoutRepo.IsLocked(ctx, tenantID, identifier)
	if err != nil {
		return nil //nolint:nilerr // fails open on a lockout-store error; the password check still runs (flagged in TST-024)
	}
	if locked {
		return accountLockedError(lockoutPolicy)
	}
	return nil
}

// accountLockedMessage is the one lockout text a client sees, whichever store
// (the limiter's identifier lock or the per-account DB lockout) refused the
// sign-in, so the two never read as different states (AUN-025).
const accountLockedMessage = "account is temporarily locked due to too many failed login attempts"

// accountLockedError answers a locked-out sign-in: 429, code account_locked and
// Retry-After for the configured lockout. The same answer for a known and an
// unknown identifier, since both are locked by what was typed.
func accountLockedError(policy *security.RateLimitConfig) error {
	retryAfter := security.AccountLockoutTime
	if policy != nil && policy.LockoutDuration > 0 {
		retryAfter = policy.LockoutDuration
	}
	return apperror.NewAccountLocked(accountLockedMessage, retryAfter)
}

// lockoutUserKey is the lockout identifier of a resolved account. Keying on it
// makes the username and the email of one account share one failure budget.
func lockoutUserKey(userID int64) string {
	return security.AccountLockoutKey(userID)
}

// recordLockoutFailure records one failed login against identifier (and any
// extraKeys, e.g. the account key) and applies the tenant's full lockout
// policy through the DB path. When the failure tips any key into a fresh lock
// and the policy asks for it, the lockout is recorded exactly once.
func (s *loginService) recordLockoutFailure(ctx context.Context, tenantID int64, identifier string, policy *security.RateLimitConfig, extraKeys ...string) {
	if s.lockoutRepo == nil || policy == nil || !policy.Enabled {
		return
	}
	justLocked := false
	for _, key := range append([]string{identifier}, extraKeys...) {
		result, err := s.lockoutRepo.RecordFailure(ctx, tenantID, key, middleware.ClientIPFromContext(ctx), lockoutRulesFromPolicy(policy))
		if err == nil && result.JustLocked {
			justLocked = true
		}
	}
	if justLocked && policy.NotifyUserOnLockout {
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeLoginLock,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr("Account locked due to too many failed login attempts: " + identifier),
		})
	}
}

func lockoutRulesFromPolicy(policy *security.RateLimitConfig) UserLockoutRules {
	return UserLockoutRules{
		MaxAttempts:       policy.MaxFailedAttempts,
		BaseDuration:      policy.LockoutDuration,
		ObservationWindow: policy.ObservationWindow,
		Progressive:       policy.ProgressiveLockout,
		MaxDuration:       policy.MaxLockoutDuration,
		ProgressionReset:  policy.ProgressionReset,
		AutoUnlock:        policy.AutoUnlock,
	}
}

// UserLockoutRules aliases the repository's LockoutRules so callers in this file
// read naturally. It is the same type.
type UserLockoutRules = LockoutRules

// clearLockout resets an identifier's lockout state on successful login, unless
// the tenant has opted out via reset_count_on_success=false — in which case the
// accumulated failure count is left to persist across successful logins.
func (s *loginService) clearLockout(ctx context.Context, tenantID int64, identifier string, policy *security.RateLimitConfig) {
	if s.lockoutRepo == nil {
		return
	}
	if policy != nil && !policy.ResetCountOnSuccess {
		return
	}
	_ = s.lockoutRepo.ClearLockout(ctx, tenantID, identifier)
}
