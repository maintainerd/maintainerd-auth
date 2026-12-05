import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { UserDeletionNotice } from "./UserDeletionNotice"
import type { User } from "@/services/api/users/types"

const { cancelMutateAsync, showSuccessMock, access } = vi.hoisted(() => ({
  cancelMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  access: { canUpdate: true },
}))

vi.mock("@/hooks/useUsers", () => ({
  useCancelUserDeletion: () => ({ mutateAsync: cancelMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useAccess", () => ({
  useCan: (...required: string[]) => required.includes("user:update") && access.canUpdate,
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: vi.fn() }),
}))

const user = (overrides: Partial<User> = {}) => ({ user_id: "u1", username: "jdoe", ...overrides }) as User

describe("UserDeletionNotice", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    access.canUpdate = true
  })

  it("renders nothing without a pending deletion", () => {
    const { container } = renderWithProviders(<UserDeletionNotice user={user()} userId="u1" />)
    expect(container).toBeEmptyDOMElement()
  })

  it("shows when the account is erased and cancels after confirmation", async () => {
    cancelMutateAsync.mockResolvedValueOnce(undefined)
    renderWithProviders(
      <UserDeletionNotice user={user({ deletion_scheduled_for: "2026-12-19T10:00:00Z" })} userId="u1" />,
    )

    expect(screen.getByText(/Deletion scheduled for Dec 19, 2026/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole("button", { name: "Cancel deletion" }))
    expect(cancelMutateAsync).not.toHaveBeenCalled()

    const buttons = await screen.findAllByRole("button", { name: "Cancel deletion" })
    await userEvent.click(buttons[buttons.length - 1])
    expect(cancelMutateAsync).toHaveBeenCalledWith("u1")
    expect(showSuccessMock).toHaveBeenCalledWith("Account deletion cancelled")
  })

  it("hides the cancel action from an admin without user:update", () => {
    access.canUpdate = false
    renderWithProviders(
      <UserDeletionNotice user={user({ deletion_scheduled_for: "2026-12-19T10:00:00Z" })} userId="u1" />,
    )
    expect(screen.getByText(/Deletion scheduled for/)).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Cancel deletion" })).not.toBeInTheDocument()
  })
})
