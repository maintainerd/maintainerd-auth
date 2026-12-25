import { describe, it, expect } from "vitest"
import { lockoutConfigSchema } from "./lockoutConfigSchema"
import { mfaConfigSchema } from "./mfaConfigSchema"
import { registrationConfigSchema } from "./registrationConfigSchema"
import { sessionSettingsSchema } from "./sessionSettingsSchema"
import { threatDetectionSettingsSchema } from "./threatDetectionSettingsSchema"

// The server's limits: internal/secpolicy/validation_setting.go.
const LOCKOUT = { enabled: true, max_failed_attempts: 5, lockout_duration_minutes: 30, progressive_lockout: true, auto_unlock: true, reset_count_on_success: true, observation_window_minutes: 15, max_lockout_duration_minutes: 60, progression_reset_hours: 24, notify_user_on_lockout: true }
const MFA = { mode: "optional", allowed_methods: ["totp"], preferred_method: "totp", totp_issuer: "X", totp_digits: 6, totp_period_seconds: 30, trusted_device_period_days: 14, grace_period_days: 30, recovery_codes_count: 10, admin_grace_period_days: 0, allow_sms: false, allow_email_otp: false, require_mfa_for_sensitive_actions: true, step_up_ttl_minutes: 5 }
const REGISTRATION = { self_registration_enabled: true, require_email_verification: true, require_phone_verification: false, auto_confirm_enabled: false, verification_token_ttl_hours: 24, captcha_on_signup: false, registration_rate_limit_per_ip_per_hour: 10, account_deletion_grace_days: 14, allowed_email_domains: [], blocked_email_domains: [] }
const SESSION = { access_token_ttl_minutes: 15, refresh_token_ttl_days: 30, max_concurrent_sessions: 5, idle_timeout_minutes: 30, absolute_timeout_hours: 24, rotate_refresh_tokens: true, refresh_token_reuse_interval_seconds: 10, cookie_secure: true, cookie_http_only: true, cookie_same_site: "Lax", revoke_sessions_on_password_change: true }
const THREAT = { brute_force_detection_enabled: true, impossible_travel_detection_enabled: true, new_device_notification_enabled: true, velocity_check_enabled: true, risk_based_step_up_enabled: false, compromised_credential_monitoring_enabled: true, ip_reputation_check_enabled: false, block_tor_exit_nodes: false, risk_step_up_threshold: 21, risk_block_threshold: 81, velocity_failures_per_ip_per_hour: 50, distinct_accounts_per_ip_per_hour: 10 }

type Case = [string, Record<string, unknown>, boolean]

function run(schema: { isValidSync: (v: unknown) => boolean }, base: Record<string, unknown>, cases: Case[]) {
  it.each(cases)("%s", (_name, patch, ok) => {
    expect(schema.isValidSync({ ...base, ...patch })).toBe(ok)
  })
}

describe("mfaConfigSchema", () => {
  run(mfaConfigSchema, MFA, [
    ["accepts the baseline", {}, true],
    ["trusted device 365 / 366", { trusted_device_period_days: 366 }, false],
    ["trusted device 365 ok", { trusted_device_period_days: 365 }, true],
    ["enrollment grace 90 ok / 91", { grace_period_days: 91 }, false],
    ["admin grace 90 ok / 91", { admin_grace_period_days: 91 }, false],
    ["admin grace 90", { admin_grace_period_days: 90 }, true],
    ["recovery codes 0 ok", { recovery_codes_count: 0 }, true],
    ["recovery codes 1..7 refused", { recovery_codes_count: 7 }, false],
    ["recovery codes 8 ok", { recovery_codes_count: 8 }, true],
    ["recovery codes 17 refused", { recovery_codes_count: 17 }, false],
    ["step-up TTL 61 refused", { step_up_ttl_minutes: 61 }, false],
    ["period cleared", { totp_period_seconds: undefined }, false],
  ])
})

describe("lockoutConfigSchema", () => {
  run(lockoutConfigSchema, LOCKOUT, [
    ["accepts the baseline", {}, true],
    ["max lockout equal to duration ok", { max_lockout_duration_minutes: 30 }, true],
    ["max lockout below duration", { max_lockout_duration_minutes: 29 }, false],
    ["duration above a year", { lockout_duration_minutes: 525601, max_lockout_duration_minutes: 525601 }, false],
    ["window above a year", { observation_window_minutes: 525601 }, false],
    ["progression reset above a year", { progression_reset_hours: 8761 }, false],
    ["cleared field", { progression_reset_hours: undefined }, false],
  ])
})

describe("sessionSettingsSchema", () => {
  run(sessionSettingsSchema, SESSION, [
    ["accepts the baseline", {}, true],
    ["max sessions 10000 / 10001", { max_concurrent_sessions: 10001 }, false],
    ["idle timeout above a year", { idle_timeout_minutes: 525601 }, false],
    ["absolute timeout above a year", { absolute_timeout_hours: 8761 }, false],
    ["reuse interval above a day", { refresh_token_reuse_interval_seconds: 86401 }, false],
    ["SameSite None with insecure cookies", { cookie_same_site: "None", cookie_secure: false }, false],
    ["SameSite None with secure cookies", { cookie_same_site: "None", cookie_secure: true }, true],
    ["Lax with insecure cookies", { cookie_secure: false }, true],
  ])
})

describe("registrationConfigSchema", () => {
  run(registrationConfigSchema, REGISTRATION, [
    ["accepts the baseline", {}, true],
    ["auto-confirm with required verification", { auto_confirm_enabled: true }, false],
    ["auto-confirm without verification", { auto_confirm_enabled: true, require_email_verification: false }, true],
    ["token TTL above a year", { verification_token_ttl_hours: 8761 }, false],
    ["rate limit above 10000", { registration_rate_limit_per_ip_per_hour: 10001 }, false],
  ])
})

describe("threatDetectionSettingsSchema", () => {
  run(threatDetectionSettingsSchema, THREAT, [
    ["accepts the baseline", {}, true],
    ["step-up equal to block ok", { risk_step_up_threshold: 81 }, true],
    ["step-up above block", { risk_step_up_threshold: 82 }, false],
    ["velocity above 10000", { velocity_failures_per_ip_per_hour: 10001 }, false],
    ["distinct accounts above 10000", { distinct_accounts_per_ip_per_hour: 10001 }, false],
    ["cleared field", { distinct_accounts_per_ip_per_hour: undefined }, false],
  ])
})
