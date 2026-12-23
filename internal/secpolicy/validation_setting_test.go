package secpolicy

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeSecuritySettingUpdateConfig(t *testing.T) {
	t.Run("rejects unknown keys", func(t *testing.T) {
		_, err := DecodeSecuritySettingUpdateConfig("password", strings.NewReader(`{"min_lenght":12}`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown field")
	})

	t.Run("rejects empty body object", func(t *testing.T) {
		_, err := DecodeSecuritySettingUpdateConfig("password", strings.NewReader(`{}`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "empty")
	})

	t.Run("accepts typed partial body", func(t *testing.T) {
		cfg, err := DecodeSecuritySettingUpdateConfig("session", strings.NewReader(`{"idle_timeout_minutes":20}`))
		require.NoError(t, err)
		assert.EqualValues(t, float64(20), cfg["idle_timeout_minutes"])
	})
}

func TestNormalizeSecuritySettingConfig(t *testing.T) {
	t.Run("merges defaults, existing config, and patch", func(t *testing.T) {
		cfg, err := NormalizeSecuritySettingConfig(
			"password",
			map[string]any{"min_length": 14, "legacy_junk": true},
			map[string]any{"max_age_days": 90},
		)
		require.NoError(t, err)
		assert.EqualValues(t, float64(14), cfg["min_length"])
		assert.EqualValues(t, float64(90), cfg["max_age_days"])
		assert.EqualValues(t, float64(128), cfg["max_length"])
		assert.NotContains(t, cfg, "legacy_junk")
	})

	t.Run("rejects cross-field validation after defaults are merged", func(t *testing.T) {
		_, err := NormalizeSecuritySettingConfig("mfa", nil, map[string]any{"allowed_methods": []string{"totp"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "preferred_method")
	})

	// PS256 must remain accepted — it is the one non-default algorithm the RSA
	// key store can actually sign, so narrowing ES256 out must not catch it.
	t.Run("token accepts PS256 which the RSA key store can sign", func(t *testing.T) {
		cfg, err := NormalizeSecuritySettingConfig("token", nil, map[string]any{"signing_algorithm": "PS256"})
		require.NoError(t, err)
		assert.Equal(t, "PS256", cfg["signing_algorithm"])
	})

	// The two survivors — roles and tenant_id — are server-resolved authz/org
	// context and must stay accepted, and the shipped default (which ships both)
	// must keep validating so tenants are never forced off defaults.
	t.Run("token accepts the server-resolved roles and tenant_id claims", func(t *testing.T) {
		_, err := NormalizeSecuritySettingConfig("token", nil, map[string]any{
			"additional_access_token_claims": []string{"roles", "tenant_id"},
			"additional_id_token_claims":     []string{"roles", "tenant_id"},
		})
		require.NoError(t, err)
	})

	t.Run("shipped default token config still validates", func(t *testing.T) {
		def := MustDefaultSecuritySettingConfig("token")
		_, err := NormalizeSecuritySettingConfig("token", def, nil)
		require.NoError(t, err)
	})

	// The default threat config leaves the unimplemented toggles off, so it must
	// keep validating after they are rejected-when-true.
	t.Run("shipped default threat config still validates", func(t *testing.T) {
		def := MustDefaultSecuritySettingConfig("threat")
		_, err := NormalizeSecuritySettingConfig("threat", def, nil)
		require.NoError(t, err)
	})
}

func TestSecuritySettingValidationRules(t *testing.T) {
	cases := []struct {
		name       string
		configType string
		patch      map[string]any
		want       string
	}{
		{name: "password min greater than max", configType: "password", patch: map[string]any{"min_length": 129}, want: "min_length"},
		{name: "password history has safe upper bound", configType: "password", patch: map[string]any{"password_history_count": 25}, want: "password_history_count"},
		{name: "password age has safe upper bound", configType: "password", patch: map[string]any{"max_age_days": 3651}, want: "max_age_days"},
		{name: "temporary password validity has safe upper bound", configType: "password", patch: map[string]any{"temporary_password_validity_hours": 721}, want: "temporary_password_validity_hours"},
		{name: "mfa sms requires gate", configType: "mfa", patch: map[string]any{"allow_sms": false, "allowed_methods": []string{"sms"}}, want: "allow_sms"},
		// These three are enforced-MFA bypass windows. An unbounded value silently
		// neuters mode=enforced, so each has a safe ceiling like its already-bounded
		// siblings (step_up_ttl, totp_period).
		{name: "mfa grace period has safe upper bound", configType: "mfa", patch: map[string]any{"grace_period_days": 91}, want: "grace_period_days"},
		{name: "mfa admin grace period has safe upper bound", configType: "mfa", patch: map[string]any{"admin_grace_period_days": 91}, want: "admin_grace_period_days"},
		{name: "mfa trusted device period has safe upper bound", configType: "mfa", patch: map[string]any{"trusted_device_period_days": 366}, want: "trusted_device_period_days"},
		{name: "session SameSite None requires secure cookie", configType: "session", patch: map[string]any{"cookie_same_site": "None", "cookie_secure": false}, want: "cookie_secure"},
		{name: "token rejects unsupported algorithm", configType: "token", patch: map[string]any{"signing_algorithm": "HS256"}, want: "signing_algorithm"},
		// Auth-context claims must never be operator-configurable — setting acr/amr
		// without the real auth event forges step-up. These are on jwt.reservedClaims;
		// the token allowlist must not re-admit them.
		{name: "token rejects auth-context claim acr", configType: "token", patch: map[string]any{"additional_access_token_claims": []string{"acr"}}, want: "acr"},
		{name: "token rejects nonce as a static claim", configType: "token", patch: map[string]any{"additional_id_token_claims": []string{"nonce"}}, want: "nonce"},
		// PII does not belong in access tokens (RFC 9068 §6 least-disclosure); ID-token
		// identity claims come from scopes, not this list.
		{name: "token rejects PII claim email", configType: "token", patch: map[string]any{"additional_access_token_claims": []string{"email"}}, want: "email"},
		// ES256 must be rejected: validation used to accept it, but the RSA-only
		// key store cannot sign ES256, so saving it bricked all token issuance
		// for the tenant.
		{name: "token rejects ES256 the key store cannot sign", configType: "token", patch: map[string]any{"signing_algorithm": "ES256"}, want: "signing_algorithm"},
		{name: "lockout max duration must cap duration", configType: "lockout", patch: map[string]any{"lockout_duration_minutes": 30, "max_lockout_duration_minutes": 10}, want: "max_lockout_duration_minutes"},
		{name: "registration disallows auto-confirm with verification", configType: "registration", patch: map[string]any{"auto_confirm_enabled": true}, want: "auto_confirm_enabled"},
		{name: "registration deletion grace over 30 days", configType: "registration", patch: map[string]any{"account_deletion_grace_days": 31}, want: "account_deletion_grace_days"},
		{name: "registration deletion grace negative", configType: "registration", patch: map[string]any{"account_deletion_grace_days": -1}, want: "account_deletion_grace_days"},
		{name: "threat step up cannot exceed block", configType: "threat", patch: map[string]any{"risk_step_up_threshold": 90}, want: "risk_step_up_threshold"},
		// Thresholds above the 0-100 score range are inert (can never fire); reject them.
		{name: "threat block threshold over 100 is inert", configType: "threat", patch: map[string]any{"risk_block_threshold": 150}, want: "risk_block_threshold"},
		// Unimplemented toggles must not be silently accepted (no provider = no enforcement).
		{name: "threat ip reputation not supported", configType: "threat", patch: map[string]any{"ip_reputation_check_enabled": true}, want: "not supported"},
		{name: "threat tor blocking not supported", configType: "threat", patch: map[string]any{"block_tor_exit_nodes": true}, want: "not supported"},
		{name: "threat distinct-account limit must be at least 1", configType: "threat", patch: map[string]any{"distinct_accounts_per_ip_per_hour": 0}, want: "distinct_accounts_per_ip_per_hour"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NormalizeSecuritySettingConfig(tc.configType, nil, tc.patch)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestResolveEffectiveSessionPolicy(t *testing.T) {
	t.Run("client can tighten but not loosen tenant timeouts", func(t *testing.T) {
		loose := 7200
		tight := 600
		policy, err := ResolveEffectiveSessionPolicy(
			map[string]any{"idle_timeout_minutes": 30, "absolute_timeout_hours": 24, "access_token_ttl_minutes": 15, "refresh_token_ttl_days": 30},
			map[string]any{"mode": "optional"},
			SecuritySettingClientOverrides{
				SessionIdleTimeout:     &loose,
				SessionAbsoluteTimeout: &tight,
				AccessTokenTTL:         &tight,
			},
		)
		require.NoError(t, err)
		assert.Equal(t, 1800, policy.IdleTimeoutSeconds)
		assert.Equal(t, 600, policy.AbsoluteTimeoutSeconds)
		assert.Equal(t, 600, policy.AccessTokenTTLSeconds)
		assert.Equal(t, "1", policy.RequiredACR)
	})

	t.Run("client and tenant can strengthen required acr", func(t *testing.T) {
		acr := "2"
		policy, err := ResolveEffectiveSessionPolicy(nil, map[string]any{"mode": "optional"}, SecuritySettingClientOverrides{RequiredACR: &acr})
		require.NoError(t, err)
		assert.Equal(t, "2", policy.RequiredACR)
	})
}

func TestResolveEffectiveTokenPolicy(t *testing.T) {
	t.Run("true pkce wins over client false", func(t *testing.T) {
		clientFalse := false
		policy, err := ResolveEffectiveTokenPolicy(map[string]any{"require_pkce": true}, SecuritySettingClientOverrides{RequirePKCE: &clientFalse})
		require.NoError(t, err)
		assert.True(t, policy.RequirePKCE)
	})

	t.Run("client true strengthens tenant false", func(t *testing.T) {
		clientTrue := true
		policy, err := ResolveEffectiveTokenPolicy(map[string]any{"require_pkce": false}, SecuritySettingClientOverrides{RequirePKCE: &clientTrue})
		require.NoError(t, err)
		assert.True(t, policy.RequirePKCE)
	})
}

// PLT-052: every number that had only a minimum has a maximum. 2147483648 is the
// value the QA lanes sent; the limit itself is stored and one over it is refused.
func TestSecuritySettingNumbersHaveMaximums(t *testing.T) {
	cases := []struct {
		configType, field string
		max               int
	}{
		{"lockout", "lockout_duration_minutes", maxDurationMinutes},
		{"lockout", "observation_window_minutes", maxDurationMinutes},
		{"lockout", "max_lockout_duration_minutes", maxDurationMinutes},
		{"lockout", "progression_reset_hours", maxDurationHours},
		{"session", "idle_timeout_minutes", maxDurationMinutes},
		{"session", "absolute_timeout_hours", maxDurationHours},
		{"session", "max_concurrent_sessions", maxCountLimit},
		{"session", "refresh_token_reuse_interval_seconds", maxReuseIntervalSecs},
		{"registration", "verification_token_ttl_hours", maxDurationHours},
		{"registration", "registration_rate_limit_per_ip_per_hour", maxCountLimit},
		{"threat", "velocity_failures_per_ip_per_hour", maxCountLimit},
		{"threat", "distinct_accounts_per_ip_per_hour", maxCountLimit},
	}
	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			_, err := NormalizeSecuritySettingConfig(tc.configType, nil, map[string]any{tc.field: 2147483648})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.field)

			_, err = NormalizeSecuritySettingConfig(tc.configType, nil, map[string]any{tc.field: tc.max + 1})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "at most")

			// The limit itself is stored. A lockout's maximum duration may not be
			// below its duration, so the pair is sent together.
			patch := map[string]any{tc.field: tc.max}
			if tc.field == "max_lockout_duration_minutes" {
				patch["lockout_duration_minutes"] = 30
			}
			if tc.field == "lockout_duration_minutes" {
				patch["max_lockout_duration_minutes"] = tc.max
			}
			got, err := NormalizeSecuritySettingConfig(tc.configType, nil, patch)
			require.NoError(t, err)
			assert.EqualValues(t, tc.max, got[tc.field])
		})
	}

	t.Run("the minimums still hold", func(t *testing.T) {
		_, err := NormalizeSecuritySettingConfig("lockout", nil, map[string]any{"progression_reset_hours": 0})
		require.ErrorContains(t, err, "at least 1")
		_, err = NormalizeSecuritySettingConfig("session", nil, map[string]any{"max_concurrent_sessions": -1})
		require.ErrorContains(t, err, "non-negative")
	})
}

// PLT-051: an empty claim list is a value (clear every additional claim); an
// absent one leaves the stored list alone.
func TestTokenSettingEmptyClaimLists(t *testing.T) {
	t.Run("an empty list is decoded as sent", func(t *testing.T) {
		patch, err := DecodeSecuritySettingUpdateConfig("token", strings.NewReader(`{"additional_id_token_claims":[],"additional_access_token_claims":[]}`))
		require.NoError(t, err)
		assert.Equal(t, []any{}, toAnySlice(patch["additional_id_token_claims"]))
		assert.Equal(t, []any{}, toAnySlice(patch["additional_access_token_claims"]))
	})

	t.Run("an empty list replaces the stored claims", func(t *testing.T) {
		stored := map[string]any{"additional_id_token_claims": []any{"roles"}, "additional_access_token_claims": []any{"tenant_id"}}
		patch := map[string]any{"additional_id_token_claims": []any{}, "additional_access_token_claims": []any{}}
		merged, err := NormalizeSecuritySettingConfig("token", stored, patch)
		require.NoError(t, err)
		policy, err := ResolveEffectiveTokenPolicy(merged, SecuritySettingClientOverrides{})
		require.NoError(t, err)
		assert.Empty(t, policy.AdditionalIDTokenClaims)
		assert.Empty(t, policy.AdditionalAccessTokenClaims)
	})

	t.Run("an absent list keeps the stored claims", func(t *testing.T) {
		stored := map[string]any{"additional_id_token_claims": []any{"roles"}, "additional_access_token_claims": []any{"tenant_id"}}
		merged, err := NormalizeSecuritySettingConfig("token", stored, map[string]any{"clock_skew_leeway_seconds": 12})
		require.NoError(t, err)
		policy, err := ResolveEffectiveTokenPolicy(merged, SecuritySettingClientOverrides{})
		require.NoError(t, err)
		assert.Equal(t, []string{"roles"}, policy.AdditionalIDTokenClaims)
		assert.Equal(t, []string{"tenant_id"}, policy.AdditionalAccessTokenClaims)
	})

	t.Run("null counts as not sent", func(t *testing.T) {
		_, err := DecodeSecuritySettingUpdateConfig("token", strings.NewReader(`{"additional_id_token_claims":null}`))
		require.ErrorContains(t, err, "empty")
	})

	t.Run("an unsupported claim in a list is still refused", func(t *testing.T) {
		_, err := DecodeSecuritySettingUpdateConfig("token", strings.NewReader(`{"additional_id_token_claims":["acr"]}`))
		require.ErrorContains(t, err, "acr")
	})
}

func toAnySlice(v any) []any {
	switch s := v.(type) {
	case []any:
		return s
	case []string:
		out := make([]any, len(s))
		for i := range s {
			out[i] = s[i]
		}
		return out
	}
	return nil
}
