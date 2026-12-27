package secpolicy

import (
	"context"
	"log/slog"
	"slices"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jsonutil"
)

// MFAMethodEmailOTP names the emailed-code factor in a tenant's allowed methods.
const MFAMethodEmailOTP = "email_otp"

// MFAPolicy is the effective MFA configuration for a tenant, resolved from
// security_settings.mfa_config with seeded defaults applied. It serves gaps
// #3 (TOTP params), #4 (recovery codes), #5 (allow_sms enrollment gate),
// #6 (sensitive-action step-up), #7 (trusted device), #8 (grace periods).
type MFAPolicy struct {
	Mode                          string
	AllowedMethods                []string
	TOTPIssuer                    string
	TrustedDevicePeriodDays       int
	GracePeriodDays               int
	PreferredMethod               string
	AllowSMS                      bool
	AllowEmailOTP                 bool
	TOTPDigits                    int
	TOTPPeriodSeconds             int
	RecoveryCodesCount            int
	RequireMFAForSensitiveActions bool
	AdminGracePeriodDays          int
	StepUpTTLMinutes              int
}

// errSettingsUnreadable is the answer of every loader that decides who may sign
// in or sign up. The shipped defaults are weaker than what a strict tenant set
// (mode "optional", sign-up open), so they never stand in for a policy that
// could not be read: the request fails and can be retried (PLT-055).
func errSettingsUnreadable(err error) error {
	return apperror.NewInternal("the tenant's security settings could not be read", err)
}

// MethodAllowed reports whether the tenant permits a second-factor method, by
// the name IssueStepUpChallenge uses for it. No policy permits everything; an
// empty AllowedMethods restricts nothing beyond the SMS and email switches.
func (p *MFAPolicy) MethodAllowed(method string) bool {
	if method == "" {
		return false
	}
	if p == nil {
		return true
	}
	if p.Mode == "disabled" ||
		(method == "sms" && !p.AllowSMS) ||
		(method == MFAMethodEmailOTP && !p.AllowEmailOTP) {
		return false
	}
	return len(p.AllowedMethods) == 0 || slices.Contains(p.AllowedMethods, method)
}

// LoadMFAPolicy returns the effective MFA policy for a tenant. A tenant with no
// row yet gets the seeded defaults; a failed read is an error. It returns nil
// when repo is nil (no security settings in this service, every method allowed).
func LoadMFAPolicy(ctx context.Context, repo SecuritySettingRepository, tenantID int64) (*MFAPolicy, error) {
	if repo == nil {
		return nil, nil
	}
	cfg, _ := DefaultSecuritySettingConfig(settingKeyMFA)
	ss, err := repo.FindByTenantID(ctx, tenantID)
	if err != nil {
		return nil, errSettingsUnreadable(err)
	}
	if ss != nil {
		raw := jsonutil.JSONToMap(ss.MFAConfig)
		if merged, nerr := NormalizeSecuritySettingConfig(settingKeyMFA, raw, nil); nerr == nil {
			cfg = merged
		} else {
			// Enforcement must honor already-stored tenant policy even when an
			// older row does not satisfy today's write-time validation.
			for k := range cfg {
				if v, ok := raw[k]; ok {
					cfg[k] = v
				}
			}
			mfaPolicyDegraded(ctx, tenantID, nerr)
		}
	}
	return &MFAPolicy{
		Mode:                          jsonutil.String(cfg["mode"]),
		AllowedMethods:                normalizeMFAMethods(jsonutil.Strings(cfg["allowed_methods"])),
		TOTPIssuer:                    jsonutil.String(cfg["totp_issuer"]),
		TrustedDevicePeriodDays:       jsonutil.Int(cfg["trusted_device_period_days"]),
		GracePeriodDays:               jsonutil.Int(cfg["grace_period_days"]),
		PreferredMethod:               jsonutil.String(cfg["preferred_method"]),
		AllowSMS:                      jsonutil.Bool(cfg["allow_sms"]),
		AllowEmailOTP:                 jsonutil.Bool(cfg["allow_email_otp"]),
		TOTPDigits:                    jsonutil.Int(cfg["totp_digits"]),
		TOTPPeriodSeconds:             jsonutil.Int(cfg["totp_period_seconds"]),
		RecoveryCodesCount:            jsonutil.Int(cfg["recovery_codes_count"]),
		RequireMFAForSensitiveActions: jsonutil.Bool(cfg["require_mfa_for_sensitive_actions"]),
		AdminGracePeriodDays:          jsonutil.Int(cfg["admin_grace_period_days"]),
		StepUpTTLMinutes:              stepUpTTLWithDefault(jsonutil.Int(cfg["step_up_ttl_minutes"])),
	}, nil
}

// mfaPolicyDegraded records that a stored policy is not valid any more, so
// enforcement may differ from what the console shows.
func mfaPolicyDegraded(ctx context.Context, tenantID int64, err error) {
	slog.WarnContext(ctx, "stored MFA config does not satisfy current validation; enforcing the stored values over the defaults",
		"tenant_id", tenantID, "error", err)
}

func stepUpTTLWithDefault(v int) int {
	if v <= 0 {
		return 5
	}
	return v
}

func (p *MFAPolicy) StepUpTTLSeconds() int64 {
	if p == nil {
		return 300
	}
	if p.StepUpTTLMinutes <= 0 {
		return 300
	}
	return int64(p.StepUpTTLMinutes) * 60
}

func normalizeMFAMethods(methods []string) []string {
	out := make([]string, 0, len(methods))
	for _, m := range methods {
		if m == "recovery_code" {
			m = "backup_code"
		}
		out = append(out, m)
	}
	return out
}
