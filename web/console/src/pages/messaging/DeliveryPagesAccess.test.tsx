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

vi.mock("@/hooks/useNotifier", () => ({
  useEmailConfig: () => ({ data: email.current, isLoading: false, isError: false }),
  useSMSConfig: () => ({ data: sms.current, isLoading: false, isError: false }),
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
