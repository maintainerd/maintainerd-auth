/**
 * UIX-294 / UIX-288: the number fields of the security configure forms keep
 * what was typed (a cleared box is refused as required, never turned into 0 or
 * 1 and saved), errors follow the value once a submit was refused, and a
 * server 400 is put on the field it names.
 */
import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import type { ComponentType } from "react"
import { renderWithProviders } from "@/test/utils"
import LockoutConfigPage from "./lockout/LockoutConfigPage"
import MfaConfigPage from "./mfa/MfaConfigPage"
import SessionManagementPage from "./session-management/SessionManagementPage"
import ThreatDetectionPage from "./threat-detection/ThreatDetectionPage"
import TokenConfigPage from "./token/TokenConfigPage"
import RegistrationConfigPage from "./registration/RegistrationConfigPage"

const { updateMutateAsync, parseErrorMock, showErrorMock, data, state, query, mutation } = vi.hoisted(() => {
  const data = { current: {} as Record<string, unknown> }
  const state = { isLoading: false, isError: false }
  const updateMutateAsync = vi.fn()
  return {
    updateMutateAsync,
    parseErrorMock: vi.fn(),
    showErrorMock: vi.fn(),
    data,
    state,
    query: () => ({ data: state.isLoading || state.isError ? undefined : data.current, isLoading: state.isLoading, isError: state.isError }),
    mutation: () => ({ mutateAsync: updateMutateAsync, isPending: false }),
  }
})

vi.mock("@/hooks/useLockoutConfig", () => ({ useLockoutConfig: query, useUpdateLockoutConfig: mutation }))
vi.mock("@/hooks/useMfaConfig", () => ({ useMfaConfig: query, useUpdateMfaConfig: mutation }))
vi.mock("@/hooks/useSessionSettings", () => ({ useSessionSettings: query, useUpdateSessionSettings: mutation }))
vi.mock("@/hooks/useThreatDetectionSettings", () => ({ useThreatDetectionSettings: query, useUpdateThreatDetectionSettings: mutation }))
vi.mock("@/hooks/useTokenConfig", () => ({ useTokenConfig: query, useUpdateTokenConfig: mutation }))
vi.mock("@/hooks/useRegistrationConfig", () => ({ useRegistrationConfig: query, useUpdateRegistrationConfig: mutation }))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: vi.fn(), showError: showErrorMock, parseError: parseErrorMock }),
}))

const LOCKOUT = {
  enabled: true, max_failed_attempts: 5, lockout_duration_minutes: 30, progressive_lockout: true, auto_unlock: true,
  reset_count_on_success: true, observation_window_minutes: 15, max_lockout_duration_minutes: 60,
  progression_reset_hours: 24, notify_user_on_lockout: true,
}
const MFA = {
  mode: "optional", allowed_methods: ["totp", "webauthn", "recovery_code"], preferred_method: "webauthn", totp_issuer: "Maintainerd-Auth",
  totp_digits: 6, totp_period_seconds: 30, trusted_device_period_days: 14, grace_period_days: 30, recovery_codes_count: 10,
  admin_grace_period_days: 0, allow_sms: false, allow_email_otp: false, require_mfa_for_sensitive_actions: true, step_up_ttl_minutes: 5,
}
const SESSION = {
  access_token_ttl_minutes: 15, refresh_token_ttl_days: 30, max_concurrent_sessions: 5, idle_timeout_minutes: 30,
  absolute_timeout_hours: 24, rotate_refresh_tokens: true, refresh_token_reuse_interval_seconds: 10, cookie_secure: true,
  cookie_http_only: true, cookie_same_site: "Lax", revoke_sessions_on_password_change: true,
}
const THREAT = {
  brute_force_detection_enabled: true, impossible_travel_detection_enabled: true, new_device_notification_enabled: true,
  velocity_check_enabled: true, risk_based_step_up_enabled: false, compromised_credential_monitoring_enabled: true,
  ip_reputation_check_enabled: false, block_tor_exit_nodes: false, risk_step_up_threshold: 21, risk_block_threshold: 81,
  velocity_failures_per_ip_per_hour: 50, distinct_accounts_per_ip_per_hour: 10,
}
const TOKEN = {
  clock_skew_leeway_seconds: 30, signing_algorithm: "RS256", require_pkce: true,
  additional_id_token_claims: ["roles"], additional_access_token_claims: ["roles"],
}
const REGISTRATION = {
  self_registration_enabled: true, require_email_verification: true, require_phone_verification: false, auto_confirm_enabled: false,
  verification_token_ttl_hours: 24, captcha_on_signup: false, registration_rate_limit_per_ip_per_hour: 10,
  account_deletion_grace_days: 14, allowed_email_domains: [], blocked_email_domains: [],
}

const PAGES: [string, ComponentType, Record<string, unknown>][] = [
  ["lockout", LockoutConfigPage, LOCKOUT],
  ["mfa", MfaConfigPage, MFA],
  ["session", SessionManagementPage, SESSION],
  ["threat", ThreatDetectionPage, THREAT],
  ["token", TokenConfigPage, TOKEN],
  ["registration", RegistrationConfigPage, REGISTRATION],
]

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

async function renderPage(Page: ComponentType, config: Record<string, unknown>) {
  data.current = config
  renderWithProviders(<Page />)
  // The saved values reach the form through an effect / `values`.
  await waitFor(() => expect(screen.getAllByRole("spinbutton")[0]).not.toHaveValue(null))
}

const save = () => screen.getByRole("button", { name: "Save Changes" })

describe("security configure forms — number fields (UIX-294)", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    parseErrorMock.mockReturnValue({ message: "", fieldErrors: undefined, isValidationError: false })
  })

  it.each(PAGES)("%s: a cleared number field is refused as required and nothing is sent", async (_name, Page, config) => {
    await renderPage(Page, config)
    const field = screen.getAllByRole("spinbutton")[0]
    await u().clear(field)
    expect(field).toHaveValue(null) // the box stays empty, no 0 or 1 is put back
    await u().click(save())
    expect(await screen.findByText("Enter a number")).toBeInTheDocument()
    expect(screen.getByText("1 field needs attention")).toBeInTheDocument()
    expect(field).toHaveAttribute("aria-invalid", "true")
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it.each(PAGES)("%s: once a submit was refused, fixing the value clears the error", async (_name, Page, config) => {
    await renderPage(Page, config)
    const field = screen.getAllByRole("spinbutton")[0]
    await u().clear(field)
    await u().click(save())
    expect(await screen.findByText("Enter a number")).toBeInTheDocument()
    await u().type(field, "20")
    await waitFor(() => expect(screen.queryByText("Enter a number")).not.toBeInTheDocument())
  })
})

describe("security configure forms — rules the server enforces (UIX-288)", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    parseErrorMock.mockReturnValue({ message: "", fieldErrors: undefined, isValidationError: false })
  })

  it("mfa: refuses Trusted Device above 365 days on the field before any request", async () => {
    await renderPage(MfaConfigPage, MFA)
    const field = screen.getByRole("spinbutton", { name: /trusted device/i })
    await u().clear(field)
    await u().type(field, "366")
    await u().click(save())
    expect(await screen.findByText("Cannot exceed 365")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("mfa: refuses 1 to 7 recovery codes", async () => {
    await renderPage(MfaConfigPage, MFA)
    const field = screen.getAllByRole("spinbutton")[3]
    await u().clear(field)
    await u().type(field, "5")
    await u().click(save())
    expect(await screen.findByText("Enter 0, or a number from 8 to 16")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("lockout: refuses a Max Lockout Duration shorter than the Lockout Duration", async () => {
    await renderPage(LockoutConfigPage, LOCKOUT)
    const field = screen.getByRole("spinbutton", { name: /max lockout duration/i })
    await u().clear(field)
    await u().type(field, "10")
    await u().click(save())
    expect(await screen.findByText("Must be at least the lockout duration (30)")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("threat: refuses a Step-Up Threshold above the Block Threshold", async () => {
    await renderPage(ThreatDetectionPage, THREAT)
    const field = screen.getByRole("spinbutton", { name: /step-up threshold/i })
    await u().clear(field)
    await u().type(field, "90")
    await u().click(save())
    expect(await screen.findByText("Must not be above the block threshold (81)")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("session: refuses SameSite None without Secure cookies", async () => {
    await renderPage(SessionManagementPage, { ...SESSION, cookie_same_site: "None", cookie_secure: false })
    await u().click(save())
    expect(await screen.findByText("SameSite None requires secure cookies")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("registration: refuses Auto-Confirm together with Require Email Verification", async () => {
    await renderPage(RegistrationConfigPage, { ...REGISTRATION, auto_confirm_enabled: true })
    await u().click(save())
    expect(await screen.findByText("Auto-confirm cannot be on while email verification is required")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("lockout: a server 400 is shown on the field it names", async () => {
    parseErrorMock.mockReturnValue({
      message: "max_lockout_duration_minutes must be greater than or equal to lockout_duration_minutes",
      fieldErrors: undefined,
      isValidationError: false,
    })
    updateMutateAsync.mockRejectedValueOnce(new Error("bad"))
    await renderPage(LockoutConfigPage, LOCKOUT)
    await u().click(save())
    expect(await screen.findByText(/max_lockout_duration_minutes must be greater/)).toBeInTheDocument()
    expect(showErrorMock).toHaveBeenCalled()
    expect(screen.getByRole("spinbutton", { name: /max lockout duration/i })).toHaveAttribute("aria-invalid", "true")
  })

  it("mfa: a server 400 on the admin grace period lands on that field", async () => {
    parseErrorMock.mockReturnValue({ message: "admin_grace_period_days must be between 0 and 90", fieldErrors: undefined, isValidationError: false })
    updateMutateAsync.mockRejectedValueOnce(new Error("bad"))
    await renderPage(MfaConfigPage, MFA)
    await u().click(save())
    await waitFor(() => expect(screen.getByRole("spinbutton", { name: /admin grace/i })).toHaveAttribute("aria-invalid", "true"))
  })
})

/** Every boolean flipped, so both sides of each switch line render and save. */
const flip = (config: Record<string, unknown>): Record<string, unknown> =>
  Object.fromEntries(Object.entries(config).map(([k, v]) => [k, typeof v === "boolean" ? !v : v]))

describe("security configure forms — states", () => {
  beforeEach(() => {
    state.isLoading = false
    state.isError = false
  })

  it.each(PAGES)("%s: saves the values as stored, and with every switch flipped", async (_name, Page, config) => {
    for (const current of [config, flip(config)]) {
      updateMutateAsync.mockReset()
      updateMutateAsync.mockResolvedValue({})
      const user = u()
      data.current = current
      const view = renderWithProviders(<Page />)
      await waitFor(() => expect(screen.getAllByRole("spinbutton")[0]).not.toHaveValue(null))
      await user.click(screen.getByRole("button", { name: /save/i }))
      await waitFor(() => expect(updateMutateAsync).toHaveBeenCalledTimes(1))
      view.unmount()
    }
  })

  it.each(PAGES)("%s: shows no form while loading or after a failed load", (_name, Page, config) => {
    data.current = config
    state.isError = true
    const failed = renderWithProviders(<Page />)
    expect(screen.queryByRole("button", { name: /save/i })).not.toBeInTheDocument()
    failed.unmount()
    state.isError = false
    state.isLoading = true
    renderWithProviders(<Page />)
    expect(screen.queryByRole("button", { name: /save/i })).not.toBeInTheDocument()
  })
})
