import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { seriousA11yViolations } from "@maintainerd/auth-platform/test/axe"
import { UserRoles } from "./UserRoles"
import type { UserRole, UserRolesResponse } from "@/services/api/users/types"

const { navigateMock, useUserRolesMock, removeRoleMutateAsync, showSuccessMock, showErrorMock } =
  vi.hoisted(() => ({
    navigateMock: vi.fn(),
    useUserRolesMock: vi.fn(),
    removeRoleMutateAsync: vi.fn(),
    showSuccessMock: vi.fn(),
    showErrorMock: vi.fn(),
  }))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return { ...actual, useNavigate: () => navigateMock }
})

vi.mock("@/hooks/useUsers", () => ({
  useUserRoles: (...args: unknown[]) => useUserRolesMock(...args),
  useRemoveUserRole: () => ({ mutateAsync: removeRoleMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

// AssignUserRolesDialog is tested separately; stub it so UserRoles is isolated.
vi.mock("./AssignUserRolesDialog", () => ({
  AssignUserRolesDialog: () => null,
}))

function makeRole(overrides: Partial<UserRole> = {}): UserRole {
  return {
    role_id: "r1",
    name: "Admin",
    description: "Admin role",
    is_default: false,
    is_system: false,
    status: "active",
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  }
}

function response(rows: UserRole[], total = rows.length): UserRolesResponse {
  return { rows, total, page: 1, limit: 10, total_pages: 1 }
}

const user = () => userEvent.setup({ pointerEventsCheck: 0 })

function getMenuButton() {
  return screen.getByRole("button", { name: /open menu/i })
}

describe("UserRoles", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useUserRolesMock.mockReturnValue({ data: undefined, isLoading: false, isError: false })
  })

  it("renders loading", () => {
    useUserRolesMock.mockReturnValue({ data: undefined, isLoading: true, isError: false })
    const { container } = renderWithProviders(<UserRoles userId="u1" />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
  })

  it("renders error", () => {
    useUserRolesMock.mockReturnValue({ data: undefined, isLoading: false, isError: true })
    renderWithProviders(<UserRoles userId="u1" />)
    expect(screen.getByText("Failed to load roles")).toBeInTheDocument()
  })

  it("renders empty", () => {
    useUserRolesMock.mockReturnValue({ data: response([]), isLoading: false, isError: false })
    renderWithProviders(<UserRoles userId="u1" />)
    expect(screen.getByText("No roles assigned")).toBeInTheDocument()
  })

  it("renders a role with status, system and default badges and pagination", () => {
    useUserRolesMock.mockReturnValue({
      data: response([makeRole({ is_system: true, is_default: true })], 5),
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<UserRoles userId="u1" />)
    expect(screen.getByText("Admin")).toBeInTheDocument()
    expect(screen.getByText("System")).toBeInTheDocument()
    expect(screen.getByText("Default")).toBeInTheDocument()
    expect(screen.getByText(/^\d+ results?$/)).toBeInTheDocument()
  })

  it("renders a role without status/system/default badges", () => {
    useUserRolesMock.mockReturnValue({
      data: response([makeRole({ status: "", is_system: false, is_default: false })]),
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<UserRoles userId="u1" />)
    expect(screen.getByText("Admin")).toBeInTheDocument()
    expect(screen.queryByText("System")).not.toBeInTheDocument()
    expect(screen.queryByText("Default")).not.toBeInTheDocument()
  })

  it("opens the assign-roles dialog via the Assign Role button", async () => {
    const u = user()
    useUserRolesMock.mockReturnValue({
      data: response([makeRole()]),
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<UserRoles userId="u1" />)
    // The dialog is stubbed, so just exercise the open handler without error.
    await u.click(screen.getByRole("button", { name: /assign role/i }))
    expect(navigateMock).not.toHaveBeenCalled()
  })

  // UIX-220: the row is a link plus a sibling menu, never a button holding a button.
  it("links the role name to the role and nests no interactive control", async () => {
    useUserRolesMock.mockReturnValue({ data: response([makeRole()]), isLoading: false, isError: false })
    const { container } = renderWithProviders(<UserRoles userId="u1" />)
    expect(screen.getByRole("link", { name: "Admin" })).toHaveAttribute("href", "/roles/r1")
    const row = container.querySelector("[data-md-listing-item]") as HTMLElement
    expect(row).not.toHaveAttribute("role")
    expect(row).not.toHaveAttribute("tabindex")
    expect(await seriousA11yViolations(container)).toEqual([])
  })

  it("reaches the row menu by Tab after the link and opens it with Enter", async () => {
    const u = user()
    useUserRolesMock.mockReturnValue({ data: response([makeRole()]), isLoading: false, isError: false })
    renderWithProviders(<UserRoles userId="u1" />)
    await u.tab() // Assign Role
    await u.tab()
    expect(screen.getByRole("link", { name: "Admin" })).toHaveFocus()
    await u.tab()
    expect(getMenuButton()).toHaveFocus()
    await u.keyboard("{Enter}")
    expect(await screen.findByText("Remove from User")).toBeInTheDocument()
  })

  it("views a role via the menu", async () => {
    const u = user()
    useUserRolesMock.mockReturnValue({
      data: response([makeRole()]),
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<UserRoles userId="u1" />)
    await u.click(getMenuButton())
    await u.click(await screen.findByText("View Details"))
    expect(navigateMock).toHaveBeenCalledWith("/roles/r1")
  })

  it("removes a role from the user and shows success", async () => {
    const u = user()
    removeRoleMutateAsync.mockResolvedValueOnce(undefined)
    useUserRolesMock.mockReturnValue({
      data: response([makeRole()]),
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<UserRoles userId="u1" />)
    await u.click(getMenuButton())
    await u.click(await screen.findByText("Remove from User"))

    const dialog = await screen.findByRole("dialog")
    await u.click(within(dialog).getByRole("button", { name: "Remove" }))

    await waitFor(() =>
      expect(removeRoleMutateAsync).toHaveBeenCalledWith({ userId: "u1", roleId: "r1" }),
    )
    expect(showSuccessMock).toHaveBeenCalledWith('Role "Admin" removed successfully')
  })

  it("shows an error when removing a role rejects", async () => {
    const u = user()
    const err = new Error("nope")
    removeRoleMutateAsync.mockRejectedValueOnce(err)
    useUserRolesMock.mockReturnValue({
      data: response([makeRole()]),
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<UserRoles userId="u1" />)
    await u.click(getMenuButton())
    await u.click(await screen.findByText("Remove from User"))

    const dialog = await screen.findByRole("dialog")
    await u.click(within(dialog).getByRole("button", { name: "Remove" }))

    await waitFor(() => expect(showErrorMock).toHaveBeenCalledWith(err))
  })
})
