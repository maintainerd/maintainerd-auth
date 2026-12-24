/*
Package security provides comprehensive security utilities for authentication and authorization.

This module implements security controls required for SOC2 and ISO27001 compliance, including:

SECURITY FEATURES:
- Rate limiting and account lockout protection
- Password strength validation and complexity requirements
- Input validation and sanitization
- Cryptographic utilities for secure token generation
- Security event logging and audit trails
- Session management and concurrent session limits
- Timing-safe operations to prevent timing attacks

COMPLIANCE STANDARDS:
- SOC2 Type II (CC6.1, CC6.3, CC7.2)
- ISO27001 (A.9.4.2, A.9.4.3, A.12.4.1, A.13.1.1, A.14.2.1)

USAGE:
This utility module is designed to be used across all services in the authentication
system to ensure consistent security policies and compliance requirements.

Example:

	// Rate limiting
	if err := util.CheckRateLimit(username); err != nil {
		return err
	}

	// Security logging
	util.LogSecurityEvent(util.SecurityEvent{
		EventType: "login_success",
		UserID:    userID,
		Timestamp: time.Now(),
	})
*/
package security

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/crypto/bcrypt"
)

// ============================================================================
// SECURITY CONSTANTS
// ============================================================================
// These constants define security policies and limits across the application

// Rate Limiting Constants (SOC2 CC6.1 - Logical Access Controls)
// These are the fallback defaults used when no tenant-specific lockout config is
// available. Per-tenant values are read from security_settings.lockout_config.
const (
	MaxLoginAttempts   = 5                // Maximum failed attempts before lockout
	LoginAttemptWindow = 15 * time.Minute // Time window for counting attempts
	AccountLockoutTime = 30 * time.Minute // Account lockout duration
)

// Session Security Constants (SOC2 CC6.3 - Logical Access Controls)
const (
	MaxConcurrentSessions = 5 // Maximum concurrent sessions per user
)

// RateLimitConfig carries tenant-specific lockout thresholds read from
// security_settings.lockout_config. A nil config means "use the hardcoded
// constants above".
type RateLimitConfig struct {
	Enabled             bool
	MaxFailedAttempts   int
	LockoutDuration     time.Duration
	ObservationWindow   time.Duration
	AutoUnlock          bool
	ResetCountOnSuccess bool
	NotifyUserOnLockout bool
	MaxLockoutDuration  time.Duration
	ProgressiveLockout  bool
	ProgressionReset    time.Duration
}

// ============================================================================
// DATA STRUCTURES
// ============================================================================
// Types used for security operations and audit logging

// SecurityEvent is one operational security log line (LogSecurityEvent); it
// is not an audit record.
type SecurityEvent struct {
	EventType string    `json:"event_type"`
	UserID    string    `json:"user_id,omitempty"`
	ClientID  string    `json:"client_id,omitempty"`
	ClientIP  string    `json:"client_ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	RequestID string    `json:"request_id,omitempty"`
	Endpoint  string    `json:"endpoint,omitempty"`
	Method    string    `json:"method,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	Details   string    `json:"details,omitempty"`
	Severity  string    `json:"severity,omitempty"`
}

// LoginAttempt tracks failed login attempts for rate limiting
// Used by rate limiting functions to maintain attempt history
type LoginAttempt struct {
	Identifier  string     // Username, email, or IP
	Attempts    int        // Number of failed attempts
	LastAttempt time.Time  // Time of last attempt
	LockedUntil *time.Time // Account locked until this time
}

// ============================================================================
// SECURITY LOGGING
// ============================================================================
// Functions for audit logging and security event monitoring

// LogSecurityEvent writes a security event to the operational log (slog) for
// monitoring and alerting. It is not an audit record and is never persisted:
// the durable records are authevent (authentication telemetry) and the
// management audit log (R17, ARC-002). A security fact that must be kept
// belongs in one of those; the calls left may only shrink (tests/arch
// TestLogSecurityEventCallsOnlyShrink).
func LogSecurityEvent(event SecurityEvent) {
	if event.Severity == "" {
		event.Severity = determineSeverity(event.EventType)
	}

	slog.Info("security_event",
		"event_type", logging.Sanitize(event.EventType),
		"severity", logging.Sanitize(event.Severity),
		"client_ip", logging.Sanitize(event.ClientIP),
		"user_id", logging.Sanitize(event.UserID),
		"request_id", logging.Sanitize(event.RequestID),
		"endpoint", logging.Sanitize(event.Endpoint),
		"method", logging.Sanitize(event.Method),
		"details", logging.Sanitize(event.Details),
		"timestamp", event.Timestamp.Format(time.RFC3339),
	)
}

// determineSeverity assigns severity levels to security events
func determineSeverity(eventType string) string {
	highSeverityEvents := []string{
		"account_locked",
		"login_rate_limited",
		"suspicious_login",
		"ip_blocked",
		"token_validation_failure",
	}

	mediumSeverityEvents := []string{
		"login_failure",
		"registration_failure",
		"validation_failure",
	}

	if slices.Contains(highSeverityEvents, eventType) {
		return "HIGH"
	}
	if slices.Contains(mediumSeverityEvents, eventType) {
		return "MEDIUM"
	}
	return "LOW"
}

// ============================================================================
// INPUT VALIDATION & SANITIZATION
// ============================================================================
// Functions for validating and sanitizing user input

// Package-level compiled regexes — compiled once, reused on every call.
var (
	reUpper   = regexp.MustCompile(`[A-Z]`)
	reLower   = regexp.MustCompile(`[a-z]`)
	reDigit   = regexp.MustCompile(`[0-9]`)
	reSpecial = regexp.MustCompile(`[!@#$%^&*()_+\-=\[\]{};':"\\|,.<>\/?]`)
)

// SanitizeInput sanitizes user input to prevent injection attacks
// Complies with SOC2 CC6.1 and ISO27001 A.14.2.1
func SanitizeInput(input string) string {
	// Remove null bytes
	input = strings.ReplaceAll(input, "\x00", "")

	// Trim whitespace
	input = strings.TrimSpace(input)

	// Remove control characters except tab, newline, carriage return
	var result strings.Builder
	for _, r := range input {
		if r >= 32 || r == 9 || r == 10 || r == 13 {
			result.WriteRune(r)
		}
	}

	return result.String()
}

// dangerousSchemes contains URI schemes that must never appear in redirect URIs
// because they execute code in the browser (XSS via open redirect).
var dangerousSchemes = []string{"javascript:", "data:", "vbscript:", "file:"}

// ValidateRedirectURI rejects URIs that use dangerous schemes (javascript:, data:,
// vbscript:, file:) which could turn an open-redirect into code execution.
func ValidateRedirectURI(uri string) error {
	lower := strings.ToLower(strings.TrimSpace(uri))
	for _, scheme := range dangerousSchemes {
		if strings.HasPrefix(lower, scheme) {
			return fmt.Errorf("redirect_uri uses a forbidden scheme: %s", scheme)
		}
	}
	return nil
}

// ============================================================================
// CRYPTOGRAPHIC UTILITIES
// ============================================================================
// Functions for secure random generation and cryptographic operations

// GenerateCSRFToken generates a cryptographically secure CSRF token.
// Returns an error if the system's random source fails.
// Complies with SOC2 CC6.1 and ISO27001 A.13.2.1
func GenerateCSRFToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("crypto/rand failure: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

// ValidateUserAgent checks for suspicious or malicious user agents
// Complies with SOC2 CC7.2 and ISO27001 A.12.4.1
func ValidateUserAgent(userAgent string) bool {
	if userAgent == "" {
		return false
	}

	// Check for suspicious patterns
	suspiciousPatterns := []string{
		"sqlmap", "nikto", "nmap", "masscan", "zap",
		"burp", "w3af", "acunetix", "nessus", "openvas",
		"<script", "javascript:", "vbscript:", "onload=",
	}

	lowerUA := strings.ToLower(userAgent)
	for _, pattern := range suspiciousPatterns {
		if strings.Contains(lowerUA, pattern) {
			return false
		}
	}

	return true
}

// RateLimitKey generates a consistent key for rate limiting
// Complies with SOC2 CC6.1 and ISO27001 A.9.4.2
func RateLimitKey(identifier, action string) string {
	return fmt.Sprintf("rate_limit:%s:%s", action, identifier)
}

// dummyBcryptHash is computed lazily for timing-safe operations.
// Complies with SOC2 CC6.1 and ISO27001 A.9.4.2
var (
	dummyBcryptHash []byte
	dummyBcryptOnce sync.Once
)

// GetDummyBcryptHash returns the dummy bcrypt hash for timing-safe operations.
func GetDummyBcryptHash() []byte {
	dummyBcryptOnce.Do(func() {
		// bcrypt.GenerateFromPassword cannot fail with a valid cost; BcryptCost matches real password hashes so timing is equal.
		dummyBcryptHash, _ = bcrypt.GenerateFromPassword([]byte("dummy_password_for_timing_safety"), BcryptCost)
	})
	return dummyBcryptHash
}

// dummyPasswordHashes caches one dummy hash per storage algorithm.
var dummyPasswordHashes sync.Map // algorithm -> []byte

// DummyPasswordHash returns a fixed hash in the format HashPasswordWithPolicy
// writes for algorithm, for the unknown-user path of a login. Comparing against
// it costs what a real user's comparison costs under the tenant's policy, so a
// missing account takes as long as a wrong password (PLT-004).
//
// ctx only carries the trace of the request that computes the hash first: the
// hash is cached for every request, so ctx's cancellation is not used.
func DummyPasswordHash(ctx context.Context, algorithm string) []byte {
	algorithm = strings.ToLower(strings.TrimSpace(algorithm))
	if v, ok := dummyPasswordHashes.Load(algorithm); ok {
		return v.([]byte)
	}
	h, err := HashPasswordWithPolicy(context.WithoutCancel(ctx), []byte("dummy_password_for_timing_safety"), PasswordPolicy{HashAlgorithm: algorithm})
	if err != nil {
		// Unknown algorithm: HashPasswordWithPolicy refuses it for real users too.
		return GetDummyBcryptHash()
	}
	v, _ := dummyPasswordHashes.LoadOrStore(algorithm, h)
	return v.([]byte)
}

// ============================================================================
// RATE LIMITING (Redis-backed — works across multiple instances)
// ============================================================================
// SOC2 CC6.1, ISO27001 A.9.4.2

// rateLimiterClient holds the Redis client used for rate limiting.
// Initialised once at startup via InitRateLimiter.
var rateLimiterClient *redis.Client

// OnAccountLockout is an optional hook fired when a user's account is locked
// due to too many failed login attempts and NotifyUserOnLockout is true.
// The identifier is the tenant-scoped key ("tenantID:username").
// Wired during application startup in internal/app.
var OnAccountLockout func(ctx context.Context, identifier string)

// InitRateLimiter wires the Redis client for rate limiting.
// Must be called before CheckRateLimit / RecordFailedAttempt / ResetFailedAttempts.
func InitRateLimiter(rdb *redis.Client) {
	rateLimiterClient = rdb
}

// AccountLockoutKey is the lockout identifier of a resolved account. The sign-in
// charges failures to it, so an unlock must clear it too (AUN-026): it is shared
// by the username and the email of one account.
func AccountLockoutKey(userID int64) string {
	return fmt.Sprintf("uid:%d", userID)
}

// ErrAccountLocked marks (errors.Is) a failure that is a lockout rather than a
// throttle or an outage, so the sign-in answers it as a lockout (AUN-025).
var ErrAccountLocked = errors.New("account locked")

// lockedError is a lockout message that matches ErrAccountLocked.
type lockedError struct{ msg string }

func (e *lockedError) Error() string        { return e.msg }
func (e *lockedError) Is(target error) bool { return target == ErrAccountLocked }

func accountLockedf(format string, args ...any) error {
	return &lockedError{msg: fmt.Sprintf(format, args...)}
}

// ErrRateLimiterUnavailable is returned on a credential path when the lockout
// store is configured but cannot be reached, so the caller must refuse the
// attempt rather than proceed unmetered.
var ErrRateLimiterUnavailable = errors.New("login is temporarily unavailable, please try again shortly")

// unconfiguredLimiterWarnOnce keeps the "no limiter wired" warning to one line
// per process rather than one per login attempt.
var unconfiguredLimiterWarnOnce sync.Once

// limiterOutagePolicy is deliberate and split in two, because "no Redis client"
// and "Redis client that will not answer" are different situations:
//
//	NOT CONFIGURED (rateLimiterClient == nil) — unit tests and local dev that
//	skip InitRateLimiter. Rejecting every login here would make the package
//	unusable outside a full deployment, so this stays fail-OPEN, but it is
//	logged loudly once: a production process in this state has NO brute-force
//	control at all, and that must not be invisible.
//
//	CONFIGURED BUT FAILING (a Redis command errors) — a real outage in a real
//	deployment. This fails CLOSED. Returning "allow" there removes the last
//	pre-auth control on online password guessing, and it does so at exactly the
//	moment an attacker who can cause the outage would want it removed. A short
//	authentication outage is recoverable; unmetered credential stuffing is not.
//
// redis.Nil (key absent) is NOT an outage — it is the normal "no failures
// recorded yet" answer and must keep returning allow.
func limiterNotConfigured(op string) {
	unconfiguredLimiterWarnOnce.Do(func() {
		slog.Warn("rate limiter is not configured; account lockout and brute-force protection are DISABLED for this process. Call security.InitRateLimiter at startup.",
			"first_skipped_operation", op)
	})
}

// limiterOutage reports a store failure on a credential path and returns the
// fail-closed error.
func limiterOutage(op string, err error) error {
	slog.Error("rate limiter store unavailable; failing the authentication attempt closed rather than allowing it unmetered",
		"operation", op,
		"error", err,
	)
	return ErrRateLimiterUnavailable
}

// isLimiterOutage reports whether a Redis error means the store failed, as
// opposed to the key simply not existing.
func isLimiterOutage(err error) bool {
	return err != nil && !errors.Is(err, redis.Nil)
}

func rateLimitCountKey(identifier string) string {
	return "rl:count:" + identifier
}

func rateLimitLockKey(identifier string) string {
	return "rl:lock:" + identifier
}

// CheckRateLimit returns an error if the identifier is currently locked out.
// Complies with SOC2 CC6.1 and ISO27001 A.9.4.2
func CheckRateLimit(identifier string) error {
	_, span := otel.Tracer("security").Start(context.Background(), "security.check_rate_limit")
	defer span.End()

	if rateLimiterClient == nil {
		limiterNotConfigured("CheckRateLimit")
		return nil // see limiterNotConfigured for why this stays fail-open
	}

	ctx := context.Background()

	// Check lock key first
	lockVal, err := rateLimiterClient.Get(ctx, rateLimitLockKey(identifier)).Result()
	if isLimiterOutage(err) {
		span.SetStatus(codes.Error, "rate limiter unavailable")
		return limiterOutage("CheckRateLimit/lock", err)
	}
	if err == nil && lockVal != "" {
		// Parse remaining TTL for a useful error message
		ttl, _ := rateLimiterClient.TTL(ctx, rateLimitLockKey(identifier)).Result()
		span.SetStatus(codes.Error, "account locked")
		return accountLockedf("account is locked for %v due to too many failed login attempts", ttl.Round(time.Minute))
	}

	// Count check. redis.Nil here means no attempts yet; any other error means
	// the counter is unreadable, which is not the same as "zero failures".
	countStr, err := rateLimiterClient.Get(ctx, rateLimitCountKey(identifier)).Result()
	if isLimiterOutage(err) {
		span.SetStatus(codes.Error, "rate limiter unavailable")
		return limiterOutage("CheckRateLimit/count", err)
	}
	if err != nil {
		return nil // key absent ⇒ no attempts yet
	}
	count, _ := strconv.Atoi(countStr)
	if count >= MaxLoginAttempts {
		// Promote to lockout
		_ = rateLimiterClient.Set(ctx, rateLimitLockKey(identifier), "1", AccountLockoutTime).Err()
		_ = rateLimiterClient.Del(ctx, rateLimitCountKey(identifier)).Err()

		LogSecurityEvent(SecurityEvent{
			EventType: "account_locked",
			UserID:    identifier,
			Timestamp: time.Now(),
			Details:   fmt.Sprintf("Account locked after %d failed login attempts", count),
		})

		span.SetStatus(codes.Error, "account locked")
		return accountLockedf("account locked for %v due to too many failed login attempts", AccountLockoutTime)
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// RecordFailedAttempt increments the failure counter in Redis with a sliding window TTL.
func RecordFailedAttempt(identifier string) {
	_, span := otel.Tracer("security").Start(context.Background(), "security.record_failed_attempt")
	defer span.End()

	if rateLimiterClient == nil {
		limiterNotConfigured("RecordFailedAttempt")
		return
	}
	ctx := context.Background()
	key := rateLimitCountKey(identifier)
	pipe := rateLimiterClient.Pipeline()
	pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, LoginAttemptWindow)
	// A dropped increment is silent and permanent: the attempt that should have
	// pushed this identifier over the lockout threshold simply was not counted,
	// so lockout never fires for it. Surface it — this function cannot fail the
	// request (the caller has already rejected the credential), but an operator
	// needs to see that the counter is not being written.
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Error("failed login attempt was not recorded; account lockout will under-count this identifier",
			"error", err)
	}
}

// CheckRateLimitWithConfig checks whether identifier is locked out using
// tenant-specific thresholds. Falls back to hardcoded constants when cfg is nil.
func CheckRateLimitWithConfig(identifier string, cfg *RateLimitConfig) error {
	maxAttempts := MaxLoginAttempts
	lockoutDuration := AccountLockoutTime
	observationWindow := LoginAttemptWindow
	if cfg != nil {
		if !cfg.Enabled {
			return nil
		}
		if cfg.MaxFailedAttempts > 0 {
			maxAttempts = cfg.MaxFailedAttempts
		}
		if cfg.LockoutDuration > 0 {
			lockoutDuration = cfg.LockoutDuration
		}
		if cfg.ObservationWindow > 0 {
			observationWindow = cfg.ObservationWindow
		}
	}
	return checkRateLimitWithThresholds(identifier, maxAttempts, lockoutDuration, observationWindow, cfg)
}

func checkRateLimitWithThresholds(identifier string, maxAttempts int, lockoutDuration, observationWindow time.Duration, cfg *RateLimitConfig) error {
	_, span := otel.Tracer("security").Start(context.Background(), "security.check_rate_limit")
	defer span.End()

	if rateLimiterClient == nil {
		limiterNotConfigured("CheckRateLimitWithConfig")
		return nil // see limiterNotConfigured for why this stays fail-open
	}
	ctx := context.Background()

	lockVal, err := rateLimiterClient.Get(ctx, rateLimitLockKey(identifier)).Result()
	if isLimiterOutage(err) {
		span.SetStatus(codes.Error, "rate limiter unavailable")
		return limiterOutage("CheckRateLimitWithConfig/lock", err)
	}
	if err == nil && lockVal != "" {
		ttl, _ := rateLimiterClient.TTL(ctx, rateLimitLockKey(identifier)).Result()
		span.SetStatus(codes.Error, "account locked")
		if ttl <= 0 {
			return accountLockedf("account is locked due to too many failed login attempts")
		}
		return accountLockedf("account is locked for %v due to too many failed login attempts", ttl.Round(time.Minute))
	}

	// redis.Nil means no failures recorded yet; anything else means the counter
	// is unreadable, which must not be read as "zero".
	countStr, err := rateLimiterClient.Get(ctx, rateLimitCountKey(identifier)).Result()
	if isLimiterOutage(err) {
		span.SetStatus(codes.Error, "rate limiter unavailable")
		return limiterOutage("CheckRateLimitWithConfig/count", err)
	}
	if err != nil {
		return nil
	}
	count, _ := strconv.Atoi(countStr)
	if count >= maxAttempts {
		effectiveDuration := effectiveLockoutDuration(ctx, identifier, lockoutDuration, cfg)
		_ = rateLimiterClient.Set(ctx, rateLimitLockKey(identifier), "1", effectiveDuration).Err()
		_ = rateLimiterClient.Del(ctx, rateLimitCountKey(identifier)).Err()
		details := fmt.Sprintf("Account locked after %d failed login attempts", count)
		if cfg != nil && cfg.NotifyUserOnLockout {
			if OnAccountLockout != nil {
				OnAccountLockout(context.Background(), identifier)
			}
		}
		LogSecurityEvent(SecurityEvent{
			EventType: "account_locked",
			UserID:    identifier,
			Timestamp: time.Now(),
			Details:   details,
		})
		span.SetStatus(codes.Error, "account locked")
		if effectiveDuration <= 0 {
			return accountLockedf("account locked due to too many failed login attempts")
		}
		return accountLockedf("account locked for %v due to too many failed login attempts", effectiveDuration)
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func effectiveLockoutDuration(ctx context.Context, identifier string, base time.Duration, cfg *RateLimitConfig) time.Duration {
	if cfg == nil {
		return base
	}
	if !cfg.AutoUnlock {
		return 0
	}
	if !cfg.ProgressiveLockout {
		return base
	}
	tierKey := rateLimitTierKey(identifier)
	tier, err := rateLimiterClient.Incr(ctx, tierKey).Result()
	if err != nil || tier < 1 {
		tier = 1
	}
	resetAfter := cfg.ProgressionReset
	if resetAfter <= 0 {
		resetAfter = cfg.ObservationWindow
	}
	if resetAfter > 0 {
		_ = rateLimiterClient.Expire(ctx, tierKey, resetAfter).Err()
	}
	duration := time.Duration(tier) * base
	if cfg.MaxLockoutDuration > 0 && duration > cfg.MaxLockoutDuration {
		return cfg.MaxLockoutDuration
	}
	return duration
}

// ResetFailedAttemptsWithConfig clears rate-limit state when reset-on-success is enabled.
func ResetFailedAttemptsWithConfig(identifier string, cfg *RateLimitConfig) {
	if cfg != nil && !cfg.ResetCountOnSuccess {
		return
	}
	ResetFailedAttempts(identifier)
}

// ResetFailedAttempts clears all rate-limit state after a successful login.
func ResetFailedAttempts(identifier string) {
	ResetFailedAttemptsContext(context.Background(), identifier)
}

// ResetFailedAttemptsContext is ResetFailedAttempts on the caller's context, so
// an admin unlock joins its request's trace and cancellation (AUN-026).
func ResetFailedAttemptsContext(ctx context.Context, identifier string) {
	ctx, span := otel.Tracer("security").Start(ctx, "security.reset_failed_attempts")
	defer span.End()

	if rateLimiterClient == nil {
		return
	}
	_ = rateLimiterClient.Del(ctx, rateLimitCountKey(identifier), rateLimitLockKey(identifier)).Err()
	span.SetStatus(codes.Ok, "")
}

func rateLimitTierKey(identifier string) string {
	return "rl:tier:" + identifier
}

var (
	smsBudgetMu       sync.Mutex
	smsBudgetCounters = map[string]int{}
	smsBudgetDay      string // UTC day the in-memory counters belong to
)

func smsDailyBudgetKey(scope string, now time.Time) string {
	return fmt.Sprintf("sms:budget:daily:%s:%s", now.UTC().Format("2006-01-02"), scope)
}

func smsDailyBudgetTTL(now time.Time) time.Duration {
	nextDay := now.UTC().Truncate(24 * time.Hour).Add(25 * time.Hour)
	return time.Until(nextDay)
}

// CheckAndRecordSMSDailyBudget enforces a hard daily SMS send ceiling. The
// Redis path works across pods; the in-memory fallback keeps local/test mode
// from silently disabling the cost guard.
func CheckAndRecordSMSDailyBudget(ctx context.Context, scope string, limit int) error {
	if limit <= 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now()
	key := smsDailyBudgetKey(scope, now)
	if rateLimiterClient != nil {
		count, err := rateLimiterClient.Incr(ctx, key).Result()
		if err == nil {
			if count == 1 {
				_ = rateLimiterClient.Expire(ctx, key, smsDailyBudgetTTL(now)).Err()
			}
			if count > int64(limit) {
				return fmt.Errorf("daily SMS send budget exceeded for %s", scope)
			}
			return nil
		}
	}

	smsBudgetMu.Lock()
	defer smsBudgetMu.Unlock()
	// Only today's counters matter; dropping older days keeps the fallback map
	// bounded by the number of scopes instead of growing a key per day (PLT-003).
	if day := now.UTC().Format("2006-01-02"); day != smsBudgetDay {
		smsBudgetCounters = map[string]int{}
		smsBudgetDay = day
	}
	smsBudgetCounters[key]++
	if smsBudgetCounters[key] > limit {
		return fmt.Errorf("daily SMS send budget exceeded for %s", scope)
	}
	return nil
}

// ResetSMSDailyBudgetCounters clears process-local SMS budget counters. It is
// intended for tests and does not affect Redis-backed counters.
func ResetSMSDailyBudgetCounters() {
	smsBudgetMu.Lock()
	defer smsBudgetMu.Unlock()
	smsBudgetCounters = map[string]int{}
}

// ============================================================================
// SESSION MANAGEMENT
// ============================================================================
// Functions for managing user sessions and concurrent session limits
