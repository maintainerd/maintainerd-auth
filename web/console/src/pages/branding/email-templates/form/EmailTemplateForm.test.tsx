import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { useParams } from "react-router-dom"
import { renderWithProviders } from "@/test/utils"
import EmailTemplateForm from "./EmailTemplateForm"

const { useEmailTemplateMock, updateMutateAsync, navigateMock, showSuccessMock, showErrorMock, parseErrorMock } = vi.hoisted(() => ({
  useEmailTemplateMock: vi.fn(),
  updateMutateAsync: vi.fn(),
  navigateMock: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
  parseErrorMock: vi.fn(),
}))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return {
    ...actual,
    useParams: vi.fn(() => ({ templateId: "t1" })),
    useNavigate: () => navigateMock,
    useLocation: vi.fn(() => ({ state: null })),
  }
})

vi.mock("@/hooks/useEmailTemplates", () => ({
  useEmailTemplate: (...args: unknown[]) => useEmailTemplateMock(...args),
  useUpdateEmailTemplate: () => ({ mutateAsync: updateMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock, parseError: parseErrorMock }),
}))

const template = {
  name: "welcome",
  subject: "Welcome aboard",
  bodyHtml: "<p>Hello</p>",
  bodyPlain: "Hello",
  status: "active",
}

describe("EmailTemplateForm subject", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(useParams).mockReturnValue({ templateId: "t1" })
    useEmailTemplateMock.mockReturnValue({ data: template, isLoading: false })
    updateMutateAsync.mockResolvedValue(undefined)
  })

  it("refuses a whitespace-only subject as required and sends nothing", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<EmailTemplateForm />)
    const subject = await screen.findByDisplayValue("Welcome aboard")
    await user.clear(subject)
    await user.type(subject, "     ")
    await user.click(screen.getByRole("button", { name: /update/i }))
    expect(await screen.findByText("Subject is required")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("saves the subject without the spaces around it", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<EmailTemplateForm />)
    const subject = await screen.findByDisplayValue("Welcome aboard")
    await user.clear(subject)
    await user.type(subject, "   Hello there   ")
    await user.click(screen.getByRole("button", { name: /update/i }))
    await waitFor(() => expect(updateMutateAsync).toHaveBeenCalled())
    expect(updateMutateAsync.mock.calls[0][0].data.subject).toBe("Hello there")
  })
})
