import { describe, it, expect, vi } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { EmailTemplateHeader } from "./EmailTemplateHeader"
import type { EmailTemplate } from "@/services/api/email-templates/types"

const { statusMutate } = vi.hoisted(() => ({ statusMutate: vi.fn() }))

vi.mock("@/hooks/useEmailTemplates", () => ({
  useUpdateEmailTemplateStatus: () => ({ mutateAsync: statusMutate, isPending: false }),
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

  it("activates an inactive template after the confirmation", async () => {
    statusMutate.mockResolvedValue({})
    renderWithProviders(<EmailTemplateHeader template={{ ...template, status: "inactive" } as EmailTemplate} templateId="t1" />)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    await user.click(screen.getByRole("button", { name: /open actions/i }))
    await user.click(await screen.findByRole("menuitem", { name: /activate/i }))
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: /activate/i }))
    await waitFor(() => expect(statusMutate).toHaveBeenCalledWith({ id: "t1", data: { status: "active" } }))
  })

  it("deactivates an active template, and reports a failure", async () => {
    statusMutate.mockRejectedValue(new Error("boom"))
    renderWithProviders(<EmailTemplateHeader template={template} templateId="t1" />)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    await user.click(screen.getByRole("button", { name: /open actions/i }))
    await user.click(await screen.findByRole("menuitem", { name: /deactivate/i }))
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: /deactivate/i }))
    await waitFor(() => expect(statusMutate).toHaveBeenCalledWith({ id: "t1", data: { status: "inactive" } }))
  })

  it("offers no status menu for a system template", () => {
    renderWithProviders(<EmailTemplateHeader template={{ ...template, isSystem: true } as EmailTemplate} templateId="t1" />)
    expect(screen.queryByRole("button", { name: /open actions/i })).not.toBeInTheDocument()
  })
})
