import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import InviteDetailsPage from "./InviteDetailsPage"

const { resendMutateAsync, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  resendMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useInvites", () => ({
  useInvite: () => ({
    data: {
      invite_id: "i1",
      invited_email: "ada@example.com",
      status: "pending",
      expires_at: null,
      used_at: null,
      created_at: "2026-12-01T00:00:00Z",
    },
    isLoading: false,
    isError: false,
    error: null,
  }),
  useResendInvite: () => ({ mutateAsync: resendMutateAsync, isPending: false }),
  useRevokeInvite: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

const renderPage = () => renderWithProviders(<InviteDetailsPage />, { route: "/invites/i1", path: "/invites/:inviteId" })

describe("InviteDetailsPage", () => {
  beforeEach(() => vi.clearAllMocks())

  it("resends once and reports success", async () => {
    resendMutateAsync.mockResolvedValue(undefined)
    renderPage()
    await u().click(screen.getByRole("button", { name: /resend/i }))
    expect(resendMutateAsync).toHaveBeenCalledWith("i1")
    expect(showSuccessMock).toHaveBeenCalledTimes(1)
  })

  it("reports a failed resend", async () => {
    const failure = new Error("mail down")
    resendMutateAsync.mockRejectedValue(failure)
    renderPage()
    await u().click(screen.getByRole("button", { name: /resend/i }))
    expect(showErrorMock).toHaveBeenCalledWith(failure)
  })

  it("sends one request when Resend is double-clicked while in flight (UIX-296)", async () => {
    resendMutateAsync.mockImplementation(() => new Promise(() => {}))
    renderPage()
    await u().dblClick(screen.getByRole("button", { name: /resend/i }))
    expect(resendMutateAsync).toHaveBeenCalledTimes(1)
  })
})
