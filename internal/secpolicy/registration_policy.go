package secpolicy

import (
	"context"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// RegistrationPolicy is the effective registration configuration for a tenant,
// resolved from registration_config with secure defaults applied.
type RegistrationPolicy struct {
	SelfRegistrationEnabled           bool
	RequireEmailVerification          bool
	RequirePhoneVerification          bool
	AllowedEmailDomains               []string
	BlockedEmailDomains               []string
	AutoConfirmEnabled                bool
	VerificationTokenTTLHours         int
	CaptchaOnSignup                   bool
	RegistrationRateLimitPerIPPerHour int
	// AccountDeletionGraceDays is how long a self-service deletion waits before
	// erasure (0 = immediately).
	AccountDeletionGraceDays int
}

// MaxAccountDeletionGraceDays caps the grace period: GDPR Art. 17 asks for
// erasure "without undue delay", and 30 days is the outer bound.
const MaxAccountDeletionGraceDays = 30

// LoadRegistrationPolicy returns the effective registration policy for a tenant.
// A tenant with no row yet gets the seeded defaults; a failed read is an error,
// because the defaults leave sign-up open.
func LoadRegistrationPolicy(ctx context.Context, repo SecuritySettingRepository, tenantID int64) (*RegistrationPolicy, error) {
	cfg, _ := DefaultSecuritySettingConfig(settingKeyRegistration)
	if repo != nil {
		ss, err := repo.FindByTenantID(ctx, tenantID)
		if err != nil {
			return nil, errSettingsUnreadable(err)
		}
		if ss != nil {
			if merged, err := NormalizeSecuritySettingConfig(settingKeyRegistration, jsonutil.JSONToMap(ss.RegistrationConfig), nil); err == nil {
				cfg = merged
			}
		}
	}
	return mapToRegistrationPolicy(cfg), nil
}

func mapToRegistrationPolicy(cfg map[string]any) *RegistrationPolicy {
	p := &RegistrationPolicy{
		SelfRegistrationEnabled:           true,
		RequireEmailVerification:          true,
		VerificationTokenTTLHours:         24,
		CaptchaOnSignup:                   true,
		RegistrationRateLimitPerIPPerHour: 10,
		AccountDeletionGraceDays:          14,
	}
	if v, ok := cfg["self_registration_enabled"]; ok {
		p.SelfRegistrationEnabled = jsonutil.Bool(v)
	}
	if v, ok := cfg["require_email_verification"]; ok {
		p.RequireEmailVerification = jsonutil.Bool(v)
	}
	if v, ok := cfg["require_phone_verification"]; ok {
		p.RequirePhoneVerification = jsonutil.Bool(v)
	}
	if v, ok := cfg["allowed_email_domains"]; ok {
		p.AllowedEmailDomains = jsonutil.Strings(v)
	}
	if v, ok := cfg["blocked_email_domains"]; ok {
		p.BlockedEmailDomains = jsonutil.Strings(v)
	}
	if v, ok := cfg["auto_confirm_enabled"]; ok {
		p.AutoConfirmEnabled = jsonutil.Bool(v)
	}
	if v, ok := cfg["verification_token_ttl_hours"]; ok {
		p.VerificationTokenTTLHours = jsonutil.Int(v)
	}
	if p.VerificationTokenTTLHours <= 0 {
		p.VerificationTokenTTLHours = 24
	}
	if v, ok := cfg["captcha_on_signup"]; ok {
		p.CaptchaOnSignup = jsonutil.Bool(v)
	}
	if v, ok := cfg["registration_rate_limit_per_ip_per_hour"]; ok {
		p.RegistrationRateLimitPerIPPerHour = jsonutil.Int(v)
	}
	if p.RegistrationRateLimitPerIPPerHour <= 0 {
		p.RegistrationRateLimitPerIPPerHour = 10
	}
	if v, ok := cfg["account_deletion_grace_days"]; ok {
		p.AccountDeletionGraceDays = jsonutil.Int(v)
	}
	if p.AccountDeletionGraceDays < 0 || p.AccountDeletionGraceDays > MaxAccountDeletionGraceDays {
		p.AccountDeletionGraceDays = 14
	}
	return p
}

// activatesWithoutEmailConfirmation reports whether a freshly-registered account
// may become active WITHOUT first confirming its email. auto_confirm lets a
// tenant admit users immediately; otherwise the account waits only when the
// tenant requires email verification.
//
// This governs ACCOUNT STATUS only. It is deliberately NOT the email_verified
// claim: activating an account without a verification step (auto_confirm, or a
// tenant that does not require verification) does not PROVE the address, so
// IsEmailVerified must stay false until the address is actually confirmed (OIDC
// Core §5.1 — email_verified=true MUST mean verified). See where callers set
// IsEmailVerified at registration.
func (p *RegistrationPolicy) activatesWithoutEmailConfirmation() bool {
	if p == nil {
		return true
	}
	return p.AutoConfirmEnabled || !p.RequireEmailVerification
}

func (p *RegistrationPolicy) InitialUserStatus(email string) string {
	if p == nil || p.activatesWithoutEmailConfirmation() || strings.TrimSpace(email) == "" {
		return shared.StatusActive
	}
	return shared.StatusPending
}

// EmailDomainAllowed validates an email address against the allow/block lists.
// Blocklist takes precedence; when the allowlist is non-empty, the domain must
// match an entry. Entries may be exact ("acme.com") or wildcard ("*.acme.com").
// An empty email passes (domain rules only apply when an email is supplied).
func (p *RegistrationPolicy) EmailDomainAllowed(email string) bool {
	if p == nil {
		return true
	}
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return true
	}
	domain := strings.ToLower(strings.TrimSpace(email[at+1:]))
	if domain == "" {
		return true
	}
	for _, blocked := range p.BlockedEmailDomains {
		if domainBlocked(blocked, domain) {
			return false
		}
	}
	if len(p.AllowedEmailDomains) == 0 {
		return true
	}
	for _, allowed := range p.AllowedEmailDomains {
		if domainMatches(allowed, domain) {
			return true
		}
	}
	return false
}

// EmailDomainBlocked reports whether an email's domain is on the blocklist —
// the hard "this org will never hold an identity at these domains" policy.
//
// Unlike the allowlist (which is a self-signup gate), the blocklist must be
// enforced on EVERY account-provisioning path: self-signup, invite, and
// social/federated JIT provisioning. Exposing it separately lets those paths
// apply the hard block without inheriting the allowlist's self-signup meaning.
// An empty email, no "@", or an empty blocklist all pass (not blocked).
func (p *RegistrationPolicy) EmailDomainBlocked(email string) bool {
	if p == nil || len(p.BlockedEmailDomains) == 0 {
		return false
	}
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return false
	}
	domain := strings.ToLower(strings.TrimSpace(email[at+1:]))
	if domain == "" {
		return false
	}
	for _, blocked := range p.BlockedEmailDomains {
		if domainBlocked(blocked, domain) {
			return true
		}
	}
	return false
}

func domainMatches(pattern, domain string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return false
	}
	if strings.HasPrefix(pattern, "*.") {
		suffix := strings.TrimPrefix(pattern, "*.")
		return domain == suffix || strings.HasSuffix(domain, "."+suffix)
	}
	return domain == pattern
}

// domainBlocked matches a blocklist entry against a domain. Unlike domainMatches
// (used for the allowlist, where exact-match is the safer default), a bare
// blocklist entry ALSO matches its subdomains: blocking "competitor.com" must
// also block "mail.competitor.com", or the block is trivially evaded by using a
// subdomain. Explicit wildcards ("*.competitor.com") still work via domainMatches
// semantics for the apex+subdomain case.
func domainBlocked(pattern, domain string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return false
	}
	if strings.HasPrefix(pattern, "*.") {
		return domainMatches(pattern, domain)
	}
	return domain == pattern || strings.HasSuffix(domain, "."+pattern)
}
