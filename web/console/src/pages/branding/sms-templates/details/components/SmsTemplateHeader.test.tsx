import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { SmsTemplateHeader } from "./SmsTemplateHeader"
import type { SmsTemplate } from "@/services/api/sms-templates/types"

vi.mock("@/hooks/useSmsTemplates", () => ({
  useUpdateSmsTemplateStatus: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

const template = {
  smsTemplateId: "t1", name: "welcome", subject: "Hi", description: "", message: "Hi", status: "active", isSystem: false,
  createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z",
} as unknown as SmsTemplate

describe("SmsTemplateHeader", () => {
  it("shows Edit and the status menu with sms-template:update", () => {
    renderWithProviders(<SmsTemplateHeader template={template} templateId="t1" />)
    expect(screen.getByRole("button", { name: /edit/i })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: /open actions/i })).toBeInTheDocument()
  })

  it("shows neither to a read-only role (UIX-290)", () => {
    renderWithProviders(<SmsTemplateHeader template={template} templateId="t1" />, { session: { permissions: ["sms-template:read"] } })
    expect(screen.queryByRole("button", { name: /edit/i })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open actions/i })).not.toBeInTheDocument()
  })
})
