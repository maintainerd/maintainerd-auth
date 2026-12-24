/** UIX-290: a role that can only read the messaging configs is not offered "Configure". */
import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import EmailDeliveryPage from "./email/EmailDeliveryPage"
import SMSDeliveryPage from "./sms/SMSDeliveryPage"

const { email, sms } = vi.hoisted(() => ({
  email: { current: null as Record<string, unknown> | null },
  sms: { current: null as Record<string, unknown> | null },
}))

const { flags } = vi.hoisted(() => ({ flags: { isLoading: false, isError: false } }))

vi.mock("@/hooks/useNotifier", () => ({
  useEmailConfig: () => ({ data: email.current, isLoading: flags.isLoading, isError: flags.isError }),
  useSMSConfig: () => ({ data: sms.current, isLoading: flags.isLoading, isError: flags.isError }),
}))

const CONFIGURED_EMAIL = { provider: "smtp", host: "h", port: 587, encryption: "tls", from_address: "a@example.com", status: "active" }
const CONFIGURED_SMS = { provider: "twilio", account_sid: "AC1", from_number: "+15550100", status: "active" }

const configure = () => screen.queryByRole("button", { name: /configure/i })

describe.each([
  ["email", EmailDeliveryPage, "email-config", email, CONFIGURED_EMAIL],
  ["sms", SMSDeliveryPage, "sms-config", sms, CONFIGURED_SMS],
] as const)("%s delivery page — Configure button", (_name, Page, resource, holder, configured) => {
  for (const [state, config] of [["configured", configured], ["not configured", null]] as const) {
    it(`${state}: shown with ${resource}:update, hidden with read only`, () => {
      holder.current = config as Record<string, unknown> | null
      const full = renderWithProviders(<Page standalone={false} />, { session: { permissions: [`${resource}:read`, `${resource}:update`] } })
      expect(configure()).toBeInTheDocument()
      full.unmount()
      renderWithProviders(<Page standalone={false} />, { session: { permissions: [`${resource}:read`] } })
      expect(configure()).not.toBeInTheDocument()
    })
  }
})

describe.each([
  ["email", EmailDeliveryPage, email, { ...CONFIGURED_EMAIL, username: "u", from_name: "Acme", reply_to: "r@example.com", test_mode: true, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-02T00:00:00Z" }, { ...CONFIGURED_EMAIL, provider: "ses", status: "inactive", host: "", port: 0, encryption: "" }],
  ["sms", SMSDeliveryPage, sms, { ...CONFIGURED_SMS, sender_id: "ACME", test_mode: true, daily_send_limit: 10, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-02T00:00:00Z" }, { ...CONFIGURED_SMS, provider: "vonage", status: "inactive", from_number: "" }],
] as const)("%s delivery page — states", (_name, Page, holder, full, sparse) => {
  it.each([["every optional field", full], ["no optional field, inactive", sparse]] as const)("renders a configured page with %s", (_label, config) => {
    holder.current = config as unknown as Record<string, unknown>
    const view = renderWithProviders(<Page standalone />)
    expect(configure()).toBeInTheDocument()
    view.unmount()
    renderWithProviders(<Page standalone={false} />)
    expect(configure()).toBeInTheDocument()
  })

  it("offers Configure while loading is over and the load failed, and nothing while loading", () => {
    holder.current = null
    flags.isError = true
    const failed = renderWithProviders(<Page standalone={false} />)
    expect(configure()).toBeInTheDocument()
    failed.unmount()
    flags.isError = false
    flags.isLoading = true
    renderWithProviders(<Page standalone={false} />)
    expect(configure()).not.toBeInTheDocument()
    flags.isLoading = false
  })
})
