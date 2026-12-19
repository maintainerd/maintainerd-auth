import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { AssignUsersToRoleDialog } from "./AssignUsersToRoleDialog"

const { useUsersMock, assignMutateAsync, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  useUsersMock: vi.fn(),
  assignMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useUsers", () => ({
  useUsers: (...args: unknown[]) => useUsersMock(...args),
  useAssignUserRoles: () => ({ mutateAsync: assignMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("AssignUsersToRoleDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useUsersMock.mockReturnValue({
      data: { rows: [{ user_id: "u1", username: "ada", email: "ada@example.com", fullname: "Ada" }], total: 1 },
      isLoading: false,
    })
  })

  it("assigns the role to the selected user and closes", async () => {
    assignMutateAsync.mockResolvedValue(undefined)
    const onOpenChange = vi.fn()
    renderWithProviders(<AssignUsersToRoleDialog open onOpenChange={onOpenChange} roleId="r1" existingUserIds={[]} />)
    await u().click(screen.getByRole("checkbox"))
    await u().click(screen.getByRole("button", { name: "Assign" }))
    expect(assignMutateAsync).toHaveBeenCalledWith({ userId: "u1", data: { role_ids: ["r1"] } })
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it("sends one request when Assign is double-clicked in flight (UIX-226)", async () => {
    assignMutateAsync.mockImplementation(() => new Promise(() => {}))
    renderWithProviders(<AssignUsersToRoleDialog open onOpenChange={vi.fn()} roleId="r1" existingUserIds={[]} />)
    await u().click(screen.getByRole("checkbox"))
    await u().dblClick(screen.getByRole("button", { name: "Assign" }))
    expect(assignMutateAsync).toHaveBeenCalledTimes(1)
  })
})
