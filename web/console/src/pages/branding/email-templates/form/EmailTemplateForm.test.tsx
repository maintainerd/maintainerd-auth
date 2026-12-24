import { describe, it, expect, vi, beforeEach } from "vitest"
import { act, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { useSyncExternalStore } from "react"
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

  it("leaves with Cancel without a prompt when the fields match the saved record again, and prompts for a real edit (UIX-289)", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<EmailTemplateForm />)
    const subject = await screen.findByDisplayValue("Welcome aboard")
    await user.type(subject, "!")
    await user.click(screen.getByRole("button", { name: /cancel/i }))
    expect(navigateMock).not.toHaveBeenCalled()
    await user.keyboard("{Escape}")
    await user.type(subject, "{Backspace}")
    await user.click(screen.getByRole("button", { name: /cancel/i }))
    expect(navigateMock).toHaveBeenCalledWith("/branding?tab=email-templates")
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

  it("refuses a 256-character subject on the field and accepts 255 (UIX-284)", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<EmailTemplateForm />)
    const subject = await screen.findByDisplayValue("Welcome aboard")
    await user.clear(subject)
    await user.click(subject)
    await user.paste("a".repeat(256))
    await user.click(screen.getByRole("button", { name: /update/i }))
    expect(await screen.findByText("Subject must be at most 255 characters")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()

    await user.clear(subject)
    await user.paste("a".repeat(255))
    await user.click(screen.getByRole("button", { name: /update/i }))
    await waitFor(() => expect(updateMutateAsync).toHaveBeenCalled())
  })

  it("counts a subject in characters, not UTF-16 units: 255 emoji are accepted, 256 refused (UIX-284)", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<EmailTemplateForm />)
    const subject = await screen.findByDisplayValue("Welcome aboard")
    await user.clear(subject)
    await user.click(subject)
    await user.paste("😀".repeat(256))
    await user.click(screen.getByRole("button", { name: /update/i }))
    expect(await screen.findByText("Subject must be at most 255 characters")).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
    await user.clear(subject)
    await user.paste("😀".repeat(255))
    await user.click(screen.getByRole("button", { name: /update/i }))
    await waitFor(() => expect(updateMutateAsync).toHaveBeenCalled())
  })

  it("refuses a whitespace-only plain-text body as required (UIX-284)", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<EmailTemplateForm />)
    const body = await screen.findByDisplayValue("Hello")
    await user.clear(body)
    await user.type(body, "     ")
    await user.click(screen.getByRole("button", { name: /update/i }))
    expect(await screen.findByText(/plain.*required/i)).toBeInTheDocument()
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("leaves the success toast to the update hook (UIX-285)", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<EmailTemplateForm />)
    await screen.findByDisplayValue("Welcome aboard")
    const subject = screen.getByDisplayValue("Welcome aboard")
    await user.type(subject, "!")
    await user.click(screen.getByRole("button", { name: /update/i }))
    await waitFor(() => expect(navigateMock).toHaveBeenCalled())
    expect(showSuccessMock).not.toHaveBeenCalled()
  })

  it("resets from fresh data so a reopened form is clean, but never over edits (UIX-289)", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    // A tiny store stands in for the query cache so the record can change under the mounted form.
    let current: typeof template = { ...template, subject: "Stale subject" }
    const listeners = new Set<() => void>()
    const publish = (next: typeof template) => {
      current = next
      act(() => listeners.forEach((l) => l()))
    }
    useEmailTemplateMock.mockImplementation(() => ({
      data: useSyncExternalStore((l) => { listeners.add(l); return () => listeners.delete(l) }, () => current),
      isLoading: false,
    }))
    renderWithProviders(<EmailTemplateForm />)
    await screen.findByDisplayValue("Stale subject")

    publish({ ...template, subject: "Saved subject" })
    expect(await screen.findByDisplayValue("Saved subject")).toBeInTheDocument()

    await user.type(screen.getByDisplayValue("Saved subject"), " edited")
    publish({ ...template, subject: "Another" })
    expect(screen.getByDisplayValue("Saved subject edited")).toBeInTheDocument()
  })
})
