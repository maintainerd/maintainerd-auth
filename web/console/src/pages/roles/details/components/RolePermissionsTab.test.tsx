import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, fireEvent, within } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { RolePermissionsTab } from "./RolePermissionsTab"

const { useRolePermissionsMock, removePermissionMutateAsync, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  useRolePermissionsMock: vi.fn(),
  removePermissionMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useRoles", () => ({
  useAllRolePermissions: (...args: unknown[]) => useRolePermissionsMock(...args),
  useRemoveRolePermission: () => ({ mutateAsync: removePermissionMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

vi.mock("./AddRolePermissionsDialog", () => ({
  AddRolePermissionsDialog: ({ open }: { open: boolean }) =>
    open ? <div data-testid="add-permissions-dialog" /> : null,
}))

function makePermission(overrides: Record<string, unknown> = {}) {
  return {
    permission_id: "p1",
    name: "users:read",
    description: "Read users",
    is_system: false,
    status: "active",
    api: { api_id: "a1", display_name: "Users API" },
    created_at: "2024-01-01T00:00:00Z",
    ...overrides,
  }
}

function setData(overrides: Record<string, unknown> = {}) {
  useRolePermissionsMock.mockReturnValue({
    data: [],
    isLoading: false,
    isError: false,
    ...overrides,
  })
}

describe("RolePermissionsTab", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setData()
  })

  it("renders loading", () => {
    setData({ data: undefined, isLoading: true })
    const { container } = renderWithProviders(<RolePermissionsTab roleId="r1" />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
  })

  it("renders error", () => {
    setData({ data: undefined, isError: true })
    renderWithProviders(<RolePermissionsTab roleId="r1" />)
    expect(screen.getByText("Failed to load permissions")).toBeInTheDocument()
  })

  it("renders empty", () => {
    renderWithProviders(<RolePermissionsTab roleId="r1" />)
    expect(screen.getByText("No permissions")).toBeInTheDocument()
  })

  it("renders permissions with name, description, and API info", () => {
    setData({ data: [makePermission()] })
    renderWithProviders(<RolePermissionsTab roleId="r1" />)
    fireEvent.click(screen.getByRole("button", { name: "List" }))
    expect(screen.getByText("users:read")).toBeInTheDocument()
    expect(screen.getByText("Read users")).toBeInTheDocument()
    expect(screen.getByText("API: Users API")).toBeInTheDocument()
  })

  it("shows what the role can do as a table of things and actions (UIX-380)", () => {
    setData({ data: [
      makePermission(),
      makePermission({ permission_id: "p2", name: "users:delete" }),
      makePermission({ permission_id: "p3", name: "client:secret:rotate" }),
    ] })
    renderWithProviders(<RolePermissionsTab roleId="r1" />)

    expect(screen.getByText("3 permissions in 1 API")).toBeInTheDocument()
    const users = screen.getByRole("row", { name: /users:read/ })
    expect(within(users).getAllByRole("img").map((mark) => mark.getAttribute("aria-label"))).toEqual(["users:read", "users:delete"])
    expect(screen.getByRole("row", { name: /secret/i })).toHaveTextContent("Rotate")
  })

  it("shows system badge for system permissions", () => {
    setData({ data: [makePermission({ is_system: true })] })
    renderWithProviders(<RolePermissionsTab roleId="r1" />)
    fireEvent.click(screen.getByRole("button", { name: "List" }))
    expect(screen.getByText("System")).toBeInTheDocument()
  })

  it("opens the add permissions dialog", async () => {
    renderWithProviders(<RolePermissionsTab roleId="r1" />)
    fireEvent.click(screen.getByText("Add Permission"))
    await waitFor(() => expect(screen.getByTestId("add-permissions-dialog")).toBeInTheDocument())
  })

  it("hides Add Permission and the row menu from a role:read admin (UIX-233)", () => {
    renderWithProviders(<RolePermissionsTab roleId="r1" />, { session: { permissions: ["role:read"] } })
    expect(screen.queryByText("Add Permission")).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open menu/i })).not.toBeInTheDocument()
  })
})
