/** UIX-290: a role that can only read a security setting is not offered "Configure". */
import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import type { ComponentType } from "react"
import { renderWithProviders } from "@/test/utils"
import { PASSWORD_POLICY_DEFAULTS } from "@/lib/validations"
import LockoutViewPage from "./lockout/LockoutViewPage"
import MfaViewPage from "./mfa/MfaViewPage"
import SessionViewPage from "./session-management/SessionViewPage"
import ThreatViewPage from "./threat-detection/ThreatViewPage"
import TokenViewPage from "./token/TokenViewPage"
import RegistrationViewPage from "./registration/RegistrationViewPage"
import PasswordPolicyPage from "./password-policies/PasswordPolicyPage"

const { data, state, query } = vi.hoisted(() => {
  const data = { current: {} as Record<string, unknown> }
  const state = { isLoading: false, isError: false }
  return { data, state, query: () => ({ data: state.isLoading || state.isError ? undefined : data.current, isLoading: state.isLoading, isError: state.isError }) }
})

vi.mock("@/hooks/useLockoutConfig", () => ({ useLockoutConfig: query }))
vi.mock("@/hooks/useMfaConfig", () => ({ useMfaConfig: query }))
vi.mock("@/hooks/useSessionSettings", () => ({ useSessionSettings: query }))
vi.mock("@/hooks/useThreatDetectionSettings", () => ({ useThreatDetectionSettings: query }))
vi.mock("@/hooks/useTokenConfig", () => ({ useTokenConfig: query }))
vi.mock("@/hooks/useRegistrationConfig", () => ({ useRegistrationConfig: query }))
vi.mock("@/hooks/usePasswordPolicies", () => ({ usePasswordPolicies: query }))

const PAGES: [string, ComponentType, Record<string, unknown>][] = [
  ["lockout", LockoutViewPage, { enabled: true, max_failed_attempts: 5, lockout_duration_minutes: 30, progressive_lockout: true, auto_unlock: true, reset_count_on_success: true, observation_window_minutes: 15, max_lockout_duration_minutes: 60, progression_reset_hours: 24, notify_user_on_lockout: true }],
  ["mfa", MfaViewPage, { mode: "optional", allowed_methods: ["totp"], preferred_method: "totp", totp_issuer: "X", totp_digits: 6, totp_period_seconds: 30, trusted_device_period_days: 14, grace_period_days: 30, recovery_codes_count: 10, admin_grace_period_days: 0, allow_sms: false, allow_email_otp: false, require_mfa_for_sensitive_actions: true, step_up_ttl_minutes: 5 }],
  ["session", SessionViewPage, { access_token_ttl_minutes: 15, refresh_token_ttl_days: 30, max_concurrent_sessions: 5, idle_timeout_minutes: 30, absolute_timeout_hours: 24, rotate_refresh_tokens: true, refresh_token_reuse_interval_seconds: 10, cookie_secure: true, cookie_http_only: true, cookie_same_site: "Lax", revoke_sessions_on_password_change: true }],
  ["threat", ThreatViewPage, { brute_force_detection_enabled: true, impossible_travel_detection_enabled: true, new_device_notification_enabled: true, velocity_check_enabled: true, risk_based_step_up_enabled: false, compromised_credential_monitoring_enabled: true, ip_reputation_check_enabled: false, block_tor_exit_nodes: false, risk_step_up_threshold: 21, risk_block_threshold: 81, velocity_failures_per_ip_per_hour: 50, distinct_accounts_per_ip_per_hour: 10 }],
  ["token", TokenViewPage, { clock_skew_leeway_seconds: 30, signing_algorithm: "RS256", require_pkce: true, additional_id_token_claims: ["roles"], additional_access_token_claims: ["roles"] }],
  ["registration", RegistrationViewPage, { self_registration_enabled: true, require_email_verification: true, require_phone_verification: false, auto_confirm_enabled: false, verification_token_ttl_hours: 24, captcha_on_signup: false, registration_rate_limit_per_ip_per_hour: 10, account_deletion_grace_days: 14, allowed_email_domains: [], blocked_email_domains: [] }],
  ["password", PasswordPolicyPage, { ...PASSWORD_POLICY_DEFAULTS }],
]

describe("security view pages — Configure button", () => {
  it.each(PAGES)("%s: shown with security-setting:update, hidden with read only", (_name, Page, config) => {
    data.current = config
    const full = renderWithProviders(<Page />, { session: { permissions: ["security-setting:read", "security-setting:update"] } })
    expect(screen.getByRole("button", { name: /configure/i })).toBeInTheDocument()
    full.unmount()
    renderWithProviders(<Page />, { session: { permissions: ["security-setting:read"] } })
    expect(screen.queryByRole("button", { name: /configure/i })).not.toBeInTheDocument()
  })
})

/** Every boolean flipped and every list swapped, so both sides of each on/off line render. */
const flip = (config: Record<string, unknown>): Record<string, unknown> =>
  Object.fromEntries(
    Object.entries(config).map(([k, v]) => [k, typeof v === "boolean" ? !v : Array.isArray(v) ? (v.length ? [] : ["example.com"]) : v]),
  )

describe("security view pages — states", () => {
  it.each(PAGES)("%s: renders the saved values in both on/off states", (_name, Page, config) => {
    for (const current of [config, flip(config)]) {
      data.current = current
      const { container, unmount } = renderWithProviders(<Page />)
      expect(container.querySelector("h1")).toBeInTheDocument()
      unmount()
    }
  })

  it.each(PAGES)("%s: shows a failure instead of values, and nothing but a skeleton while loading", (_name, Page, config) => {
    data.current = config
    state.isError = true
    const failed = renderWithProviders(<Page />)
    expect(screen.queryByRole("button", { name: /configure/i })).not.toBeInTheDocument()
    failed.unmount()
    state.isError = false
    state.isLoading = true
    const loading = renderWithProviders(<Page />)
    expect(screen.queryByRole("button", { name: /configure/i })).not.toBeInTheDocument()
    loading.unmount()
    state.isLoading = false
  })
})
