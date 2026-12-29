import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { ApiPermissionsTab } from "./ApiPermissionsTab"
import type { PermissionEntity } from "@/services/api/permissions/types"

const { useApiPermissionsMock, deleteMutateAsync, showSuccessMock, showErrorMock, dialogSpy } =
  vi.hoisted(() => ({
    useApiPermissionsMock: vi.fn(),
    deleteMutateAsync: vi.fn(),
    showSuccessMock: vi.fn(),
    showErrorMock: vi.fn(),
    dialogSpy: vi.fn(),
  }))

vi.mock("@/hooks/usePermissions", () => ({
  useAllApiPermissions: (...args: unknown[]) => useApiPermissionsMock(...args),
  useDeletePermission: () => ({ mutateAsync: deleteMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

// The dialog is tested separately; record its props so open/edit flows are observable.
vi.mock("./PermissionFormDialog", () => ({
  PermissionFormDialog: (props: { open: boolean; permission?: PermissionEntity }) => {
    dialogSpy(props)
    return null
  },
}))

function makePermission(overrides: Partial<PermissionEntity> = {}): PermissionEntity {
  return {
    permission_id: "p1",
    name: "billing:read",
    description: "Read invoices",
    api: {
      api_id: "a1", name: "billing-api", display_name: "Billing API",
      description: "", identifier: "", status: "active", is_system: false,
      service: {
        service_id: "s1", name: "billing-service", display_name: "Billing Service",
        description: "", version: "1.0.0", status: "active", is_system: false,
        api_count: 0, policy_count: 0, created_at: "", updated_at: "",
      },
      created_at: "", updated_at: "",
    },
    status: "active",
    is_system: false,
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  }
}

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

/** Opens the tab in the list, which has the actions of each permission. */
async function openList(rows: PermissionEntity[], options?: Parameters<typeof renderWithProviders>[1]) {
  useApiPermissionsMock.mockReturnValue({ data: rows, isLoading: false, isError: false })
  const view = renderWithProviders(<ApiPermissionsTab apiId="a1" />, options)
  await u().click(screen.getByRole("button", { name: "List" }))
  return view
}

describe("ApiPermissionsTab", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useApiPermissionsMock.mockReturnValue({ data: undefined, isLoading: false, isError: false })
  })

  it("renders loading", () => {
    useApiPermissionsMock.mockReturnValue({ data: undefined, isLoading: true, isError: false })
    const { container } = renderWithProviders(<ApiPermissionsTab apiId="a1" />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
  })

  it("renders error", () => {
    useApiPermissionsMock.mockReturnValue({ data: undefined, isLoading: false, isError: true })
    renderWithProviders(<ApiPermissionsTab apiId="a1" />)
    expect(screen.getByText("Failed to load permissions")).toBeInTheDocument()
  })

  it("renders empty", () => {
    useApiPermissionsMock.mockReturnValue({ data: [], isLoading: false, isError: false })
    renderWithProviders(<ApiPermissionsTab apiId="a1" />)
    expect(screen.getByText("No permissions")).toBeInTheDocument()
  })

  it("groups the permissions by what they are about, and filters them (UIX-381)", async () => {
    useApiPermissionsMock.mockReturnValue({ data: [makePermission(), makePermission({ permission_id: "p2", name: "audit:read", description: "" })], isLoading: false, isError: false })
    renderWithProviders(<ApiPermissionsTab apiId="a1" />)
    expect(screen.getByText("Billing")).toBeInTheDocument()
    expect(screen.getByText("Audit")).toBeInTheDocument()

    await u().type(screen.getByRole("searchbox"), "invoices")
    expect(screen.getByText("billing:read")).toBeInTheDocument()
    expect(screen.queryByText("audit:read")).not.toBeInTheDocument()
    await u().type(screen.getByRole("searchbox"), "zzz")
    expect(screen.queryByText("billing:read")).not.toBeInTheDocument()
  })

  it("renders a permission with badges in the list", async () => {
    await openList([makePermission()])
    expect(screen.getByText("billing:read")).toBeInTheDocument()
    expect(screen.getByText("Read invoices")).toBeInTheDocument()
    expect(screen.getByText("Active")).toBeInTheDocument()
    expect(screen.getByText("1 result")).toBeInTheDocument()
  })

  it("hides all row actions for system permissions", async () => {
    await openList([makePermission({ is_system: true })])
    expect(screen.getByText("System")).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open menu/i })).not.toBeInTheDocument()
  })

  it("opens the create dialog via Add Permission", async () => {
    useApiPermissionsMock.mockReturnValue({ data: [], isLoading: false, isError: false })
    renderWithProviders(<ApiPermissionsTab apiId="a1" />)
    await u().click(screen.getByRole("button", { name: /add permission/i }))
    await waitFor(() =>
      expect(dialogSpy).toHaveBeenCalledWith(
        expect.objectContaining({ open: true, permission: undefined }),
      ),
    )
  })

  it("opens the edit dialog with the selected permission", async () => {
    await openList([makePermission()])
    await u().click(screen.getByRole("button", { name: /open menu/i }))
    await u().click(await screen.findByText("Edit Permission"))
    await waitFor(() =>
      expect(dialogSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          open: true,
          permission: expect.objectContaining({ permission_id: "p1" }),
        }),
      ),
    )
  })

  it("deletes a permission with type-to-confirm", async () => {
    deleteMutateAsync.mockResolvedValueOnce(undefined)
    await openList([makePermission()])
    await u().click(screen.getByRole("button", { name: /open menu/i }))
    await u().click(await screen.findByText("Delete Permission"))

    const dialog = await screen.findByRole("dialog")
    await u().type(within(dialog).getByRole("textbox"), "billing:read")
    await u().click(within(dialog).getByRole("button", { name: "Delete" }))

    await waitFor(() => expect(deleteMutateAsync).toHaveBeenCalledWith("p1"))
    expect(showSuccessMock).toHaveBeenCalledWith("Permission deleted successfully")
  })

  it("shows an error when deleting rejects", async () => {
    const err = new Error("fail")
    deleteMutateAsync.mockRejectedValueOnce(err)
    await openList([makePermission()])
    await u().click(screen.getByRole("button", { name: /open menu/i }))
    await u().click(await screen.findByText("Delete Permission"))

    const dialog = await screen.findByRole("dialog")
    await u().type(within(dialog).getByRole("textbox"), "billing:read")
    await u().click(within(dialog).getByRole("button", { name: "Delete" }))

    await waitFor(() => expect(showErrorMock).toHaveBeenCalledWith(err))
  })

  it("offers each permission write only to a caller who holds it (UIX-321)", async () => {
    const { unmount } = await openList([makePermission()], { session: { permissions: ["api:read", "permission:read"] } })
    expect(screen.queryByRole("button", { name: "Add Permission" })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open menu/i })).not.toBeInTheDocument()
    unmount()

    await openList([makePermission()], { session: { permissions: ["permission:update"] } })
    await u().click(screen.getByRole("button", { name: /open menu/i }))
    expect((await screen.findAllByRole("menuitem")).map((item) => item.textContent)).toEqual(["Edit Permission"])
  })
})
