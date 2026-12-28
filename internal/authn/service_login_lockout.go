package authn

import (
	"context"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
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
	status, err := s.lockoutRepo.LockStatus(ctx, tenantID, identifier)
	if err != nil {
		return nil //nolint:nilerr // fails open on a lockout-store error; the password check still runs (flagged in TST-024)
	}
	if status.Locked {
		return s.accountLocked(status)
	}
	return nil
}

// accountLockedMessage is the one lockout text a client sees, whichever store
// (the limiter's identifier lock or the per-account DB lockout) refused the
// sign-in, so the two never read as different states (AUN-025).
const accountLockedMessage = "account is temporarily locked due to too many failed login attempts"

// accountLocked answers a locked-out sign-in: 429, code account_locked and
// Retry-After for what is left of the lock, none for one without an end. The same
// answer for a known and an unknown identifier, since both are locked by what was
// typed.
func (s *loginService) accountLocked(status LockStatus) error {
	var left time.Duration
	if status.Until != nil {
		left = max(status.Until.Sub(clock.Now(s.clock)), time.Second)
	}
	return apperror.NewAccountLocked(accountLockedMessage, left)
}

// limiterLocked is the same answer when the limiter's own identifier lock refused
// the sign-in. The stored lock knows its end; without one the configured duration
// is the best guess.
func (s *loginService) limiterLocked(ctx context.Context, tenantID int64, identifier string, policy *security.RateLimitConfig) error {
	if s.lockoutRepo != nil {
		if status, err := s.lockoutRepo.LockStatus(ctx, tenantID, identifier); err == nil && status.Locked {
			return s.accountLocked(status)
		}
	}
	left := security.AccountLockoutTime
	if policy != nil && policy.LockoutDuration > 0 {
		left = policy.LockoutDuration
	}
	return apperror.NewAccountLocked(accountLockedMessage, left)
}

// lockoutUserKey is the lockout identifier of a resolved account. Keying on it
// makes the username and the email of one account share one failure budget.
func lockoutUserKey(userID int64) string {
	return security.AccountLockoutKey(userID)
}

// recordLockoutFailure records one failed login against identifier (and any
// extraKeys, e.g. the account key) and applies the tenant's full lockout
// policy through the DB path. When the failure tips any key into a fresh lock,
// the lockout is recorded exactly once, and the account's holder, when there is
// one, is told by email if the policy asks for it (AUN-036).
func (s *loginService) recordLockoutFailure(ctx context.Context, tenantID int64, identifier string, user *User, policy *security.RateLimitConfig, extraKeys ...string) {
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
	if !justLocked {
		return
	}
	if user != nil && user.IsEmailVerified && policy.NotifyUserOnLockout && s.notify != nil {
		// Beside the answer: waiting for the mail server would tell a known
		// account from an unknown one by the time it takes.
		go s.notify(context.WithoutCancel(ctx), tenantID, user.Email, email.NoticeAccountLocked)
	}
	var actor *int64
	if user != nil {
		actor = &user.UserID // the log masks the identifier, so this is what names the account
	}
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: actor,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthn,
		EventType:   authevent.AuthEventTypeLoginLock,
		Severity:    authevent.AuthEventSeverityWarn,
		Result:      authevent.AuthEventResultFailure,
		Description: ptr.Ptr("Account locked due to too many failed login attempts: " + identifier),
	})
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
