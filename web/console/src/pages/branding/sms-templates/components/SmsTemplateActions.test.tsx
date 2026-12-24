import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { SmsTemplateActions } from "./SmsTemplateActions"
import type { SmsTemplate } from "@/services/api/sms-templates/types"

const { navigateMock, statusMutateAsync } = vi.hoisted(() => ({ navigateMock: vi.fn(), statusMutateAsync: vi.fn() }))

vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => ({
  ...(await importOriginal()),
  useNavigate: () => navigateMock,
}))
vi.mock("@/hooks/useSmsTemplates", () => ({
  useUpdateSmsTemplateStatus: () => ({ mutateAsync: statusMutateAsync, isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

const template = { smsTemplateId: "t1", name: "welcome", status: "active", isSystem: false } as SmsTemplate

const open = async () => {
  const user = userEvent.setup({ pointerEventsCheck: 0 })
  await user.click(screen.getByRole("button", { name: /open menu|actions/i }))
  return user
}

beforeEach(() => vi.clearAllMocks())

describe("SmsTemplateActions", () => {
  it("offers view, edit and deactivate with sms-template:update", async () => {
    renderWithProviders(<SmsTemplateActions template={template} />)
    const user = await open()
    expect(await screen.findByRole("menuitem", { name: /deactivate/i })).toBeInTheDocument()
    await user.click(screen.getByRole("menuitem", { name: /edit/i }))
    expect(navigateMock).toHaveBeenCalledWith("/branding/sms-templates/t1/edit", expect.anything())
  })

  it("offers View only to a read-only role (UIX-290)", async () => {
    renderWithProviders(<SmsTemplateActions template={template} />, { session: { permissions: ["sms-template:read"] } })
    await open()
    expect(await screen.findAllByRole("menuitem")).toHaveLength(1)
    expect(screen.getByRole("menuitem", { name: /view/i })).toBeInTheDocument()
  })
})
