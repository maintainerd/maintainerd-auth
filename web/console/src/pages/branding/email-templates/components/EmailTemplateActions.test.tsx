import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { EmailTemplateActions } from "./EmailTemplateActions"
import type { EmailTemplate } from "@/services/api/email-templates/types"

const { navigateMock, statusMutateAsync } = vi.hoisted(() => ({ navigateMock: vi.fn(), statusMutateAsync: vi.fn() }))

vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => ({
  ...(await importOriginal()),
  useNavigate: () => navigateMock,
}))
vi.mock("@/hooks/useEmailTemplates", () => ({
  useUpdateEmailTemplateStatus: () => ({ mutateAsync: statusMutateAsync, isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

const template = { emailTemplateId: "t1", name: "welcome", status: "active", isSystem: false } as EmailTemplate

const open = async () => {
  const user = userEvent.setup({ pointerEventsCheck: 0 })
  await user.click(screen.getByRole("button", { name: /open menu|actions/i }))
  return user
}

beforeEach(() => vi.clearAllMocks())

describe("EmailTemplateActions", () => {
  it("offers view, edit and deactivate with email-template:update", async () => {
    renderWithProviders(<EmailTemplateActions template={template} />)
    const user = await open()
    expect(await screen.findByRole("menuitem", { name: /deactivate/i })).toBeInTheDocument()
    await user.click(screen.getByRole("menuitem", { name: /edit/i }))
    expect(navigateMock).toHaveBeenCalledWith("/branding/email-templates/t1/edit", expect.anything())
  })

  it("offers View only to a read-only role (UIX-290)", async () => {
    renderWithProviders(<EmailTemplateActions template={template} />, { session: { permissions: ["email-template:read"] } })
    await open()
    expect(await screen.findAllByRole("menuitem")).toHaveLength(1)
    expect(screen.getByRole("menuitem", { name: /view/i })).toBeInTheDocument()
  })
})
