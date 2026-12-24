import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { EmailTemplateHeader } from "./EmailTemplateHeader"
import type { EmailTemplate } from "@/services/api/email-templates/types"

vi.mock("@/hooks/useEmailTemplates", () => ({
  useUpdateEmailTemplateStatus: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

const template = {
  emailTemplateId: "t1", name: "welcome", subject: "Hi", description: "", message: "Hi", status: "active", isSystem: false,
  createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z",
} as unknown as EmailTemplate

describe("EmailTemplateHeader", () => {
  it("shows Edit and the status menu with email-template:update", () => {
    renderWithProviders(<EmailTemplateHeader template={template} templateId="t1" />)
    expect(screen.getByRole("button", { name: /edit/i })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: /open actions/i })).toBeInTheDocument()
  })

  it("shows neither to a read-only role (UIX-290)", () => {
    renderWithProviders(<EmailTemplateHeader template={template} templateId="t1" />, { session: { permissions: ["email-template:read"] } })
    expect(screen.queryByRole("button", { name: /edit/i })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open actions/i })).not.toBeInTheDocument()
  })
})
