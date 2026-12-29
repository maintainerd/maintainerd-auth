import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { AddClientApiPermissionsDialog } from "./AddClientApiPermissionsDialog"

const { usePermissionsMock, addMutateAsync, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  usePermissionsMock: vi.fn(),
  addMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/usePermissions", () => ({ usePermissions: (...args: unknown[]) => usePermissionsMock(...args) }))
vi.mock("@/hooks/useClients", () => ({
  useAddClientApiPermissions: () => ({ mutateAsync: addMutateAsync, isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

const read = { permission_id: "p1", name: "orders:read", description: "Read orders" }
const write = { permission_id: "p2", name: "orders:write", description: "Write orders" }

const props = {
  open: true,
  onOpenChange: vi.fn(),
  clientId: "c1",
  apiId: "a1",
  apiName: "Orders API",
  existingPermissionIds: [] as string[],
}

describe("AddClientApiPermissionsDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    usePermissionsMock.mockReturnValue({ data: { rows: [read, write], total: 2 }, isLoading: false })
  })

  // UIX-225: the term goes to the server, so permission 101 and later are reachable.
  it("sends the search term to the server instead of filtering the first page", async () => {
    renderWithProviders(<AddClientApiPermissionsDialog {...props} />)
    expect(usePermissionsMock).toHaveBeenLastCalledWith(
      expect.objectContaining({ api_id: "a1", limit: 100, search: undefined }),
    )
    await u().type(screen.getByPlaceholderText("Search permissions…"), "delete{Enter}")
    expect(usePermissionsMock).toHaveBeenLastCalledWith(expect.objectContaining({ api_id: "a1", search: "delete" }))
    // Rows the server returned are not filtered again in the browser.
    expect(screen.getByText("orders:read")).toBeInTheDocument()
  })

  it("says when the server holds more matches than the page shows", () => {
    usePermissionsMock.mockReturnValue({ data: { rows: [read], total: 125 }, isLoading: false })
    renderWithProviders(<AddClientApiPermissionsDialog {...props} />)
    expect(screen.getByText("Showing the first 1 of 125 matches. Refine your search to narrow the list.")).toBeInTheDocument()
  })

  it("hides permissions the client API already holds and says so when none are left", () => {
    renderWithProviders(<AddClientApiPermissionsDialog {...props} existingPermissionIds={["p1", "p2"]} />)
    expect(screen.queryByText("orders:read")).not.toBeInTheDocument()
    expect(screen.getByText("All permissions for this API have already been added to the client")).toBeInTheDocument()
  })

  it("says so when the API has no permissions at all", () => {
    usePermissionsMock.mockReturnValue({ data: { rows: [], total: 0 }, isLoading: false })
    renderWithProviders(<AddClientApiPermissionsDialog {...props} />)
    expect(screen.getByText(/This API has no permissions yet/)).toBeInTheDocument()
  })

  it("says no permission matches when a search finds nothing", async () => {
    usePermissionsMock.mockReturnValue({ data: { rows: [], total: 0 }, isLoading: false })
    renderWithProviders(<AddClientApiPermissionsDialog {...props} />)
    await u().type(screen.getByPlaceholderText("Search permissions…"), "zzz{Enter}")
    expect(screen.getByText("No permissions found matching your search")).toBeInTheDocument()
  })

  it("adds the selected permissions and closes", async () => {
    addMutateAsync.mockResolvedValue(undefined)
    const onOpenChange = vi.fn()
    renderWithProviders(<AddClientApiPermissionsDialog {...props} onOpenChange={onOpenChange} />)
    await u().click(screen.getByRole("checkbox", { name: /orders:read/ }))
    await u().click(screen.getByRole("button", { name: /add permissions/i }))
    expect(addMutateAsync).toHaveBeenCalledWith({ clientId: "c1", apiId: "a1", data: { permission_ids: ["p1"] } })
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})
