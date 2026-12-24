import { describe, it, expect, vi, beforeEach } from "vitest"
import { act, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { useSyncExternalStore } from "react"
import { renderWithProviders } from "@/test/utils"
import SmsTemplateForm from "./SmsTemplateForm"

const { useSmsTemplateMock, updateMutateAsync, navigateMock, showSuccessMock, showErrorMock, parseErrorMock } = vi.hoisted(() => ({
  useSmsTemplateMock: vi.fn(),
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
vi.mock("@/hooks/useSmsTemplates", () => ({
  useSmsTemplate: (...args: unknown[]) => useSmsTemplateMock(...args),
  useUpdateSmsTemplate: () => ({ mutateAsync: updateMutateAsync, isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock, parseError: parseErrorMock }),
}))

const template = { name: "otp", description: "Login code", message: "Your code is {{code}}", status: "active" }
const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("SmsTemplateForm", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useSmsTemplateMock.mockReturnValue({ data: template, isLoading: false })
    updateMutateAsync.mockResolvedValue(undefined)
  })

  it("refuses a whitespace-only message as required and sends nothing (UIX-284)", async () => {
    const user = u()
    renderWithProviders(<SmsTemplateForm />)
    const message = await screen.findByDisplayValue("Your code is {{code}}")
    await user.clear(message)
    await user.type(message, "     ")
    await user.click(screen.getByRole("button", { name: /update/i }))
    expect(await screen.findByText(/message.*required/i)).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("saves, navigates, and leaves the success toast to the update hook (UIX-285)", async () => {
    const user = u()
    renderWithProviders(<SmsTemplateForm />)
    await user.type(await screen.findByDisplayValue("Login code"), "!")
    await user.click(screen.getByRole("button", { name: /update/i }))
    await waitFor(() => expect(navigateMock).toHaveBeenCalled())
    expect(updateMutateAsync).toHaveBeenCalled()
    expect(showSuccessMock).not.toHaveBeenCalled()
  })

  it("resets from fresh data so a reopened form is clean, but never over edits (UIX-289)", async () => {
    const user = u()
    let current: typeof template = { ...template, description: "Stale text" }
    const listeners = new Set<() => void>()
    const publish = (next: typeof template) => {
      current = next
      act(() => listeners.forEach((l) => l()))
    }
    useSmsTemplateMock.mockImplementation(() => ({
      data: useSyncExternalStore((l) => { listeners.add(l); return () => listeners.delete(l) }, () => current),
      isLoading: false,
    }))
    renderWithProviders(<SmsTemplateForm />)
    await screen.findByDisplayValue("Stale text")

    publish({ ...template, description: "Saved text" })
    expect(await screen.findByDisplayValue("Saved text")).toBeInTheDocument()

    await user.type(screen.getByDisplayValue("Saved text"), " edited")
    publish({ ...template, description: "Another" })
    expect(screen.getByDisplayValue("Saved text edited")).toBeInTheDocument()
  })
})
