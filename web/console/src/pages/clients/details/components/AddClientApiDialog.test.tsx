import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { AddClientApiDialog } from "./AddClientApiDialog"

const { useApisMock, usePermissionsMock, addApiMutateAsync, addPermsMutateAsync, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  useApisMock: vi.fn(),
  usePermissionsMock: vi.fn(),
  addApiMutateAsync: vi.fn(),
  addPermsMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useApis", () => ({ useApis: (...args: unknown[]) => useApisMock(...args) }))
vi.mock("@/hooks/usePermissions", () => ({ usePermissions: (...args: unknown[]) => usePermissionsMock(...args) }))
vi.mock("@/hooks/useClients", () => ({
  useAddClientApis: () => ({ mutateAsync: addApiMutateAsync, isPending: false }),
  useAddClientApiPermissions: () => ({ mutateAsync: addPermsMutateAsync, isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

async function pickApi() {
  await u().click(screen.getByRole("combobox", { name: /select api/i }))
  await u().click(await screen.findByText("Orders API"))
}

describe("AddClientApiDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useApisMock.mockReturnValue({
      data: { rows: [{ api_id: "a1", name: "orders", display_name: "Orders API", identifier: "https://orders", status: "active" }], total: 1 },
      isLoading: false,
    })
    usePermissionsMock.mockReturnValue({ data: { rows: [], total: 0 }, isLoading: false })
  })

  it("names the API picker \"Select API\" (UIX-227)", () => {
    renderWithProviders(<AddClientApiDialog open onOpenChange={vi.fn()} clientId="c1" />)
    expect(screen.getByRole("combobox", { name: /select api/i })).toBeInTheDocument()
  })

  // UIX-231: cmdk filtered on the item value (the UUID), so a name matched nothing.
  it("searches the APIs on the server by what the user types, not by the UUID", async () => {
    renderWithProviders(<AddClientApiDialog open onOpenChange={vi.fn()} clientId="c1" />)
    expect(useApisMock).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 100, search: undefined }), { enabled: true })
    await u().click(screen.getByRole("combobox", { name: /select api/i }))
    await u().type(screen.getByPlaceholderText("Search APIs…"), "Orders{Enter}")
    // The server answers the term, so the Orders API row stays even though "a1" (its id) does not contain it.
    expect(await screen.findByText("Orders API")).toBeInTheDocument()
  })

  it("says when the server holds more APIs than the page shows", async () => {
    useApisMock.mockReturnValue({
      data: { rows: [{ api_id: "a1", name: "orders", display_name: "Orders API", identifier: "https://orders", status: "active" }], total: 150 },
      isLoading: false,
    })
    renderWithProviders(<AddClientApiDialog open onOpenChange={vi.fn()} clientId="c1" />)
    await u().click(screen.getByRole("combobox", { name: /select api/i }))
    expect(await screen.findByText("Showing the first 1 of 150 APIs. Refine your search to narrow the list.")).toBeInTheDocument()
  })

  // UIX-225: the permission search goes to the server too (the Auth API has 125).
  it("sends the permission search to the server and says when more match", async () => {
    usePermissionsMock.mockReturnValue({
      data: { rows: [{ permission_id: "p1", name: "orders:read", description: "Read orders" }], total: 125 },
      isLoading: false,
    })
    renderWithProviders(<AddClientApiDialog open onOpenChange={vi.fn()} clientId="c1" />)
    await pickApi()
    expect(usePermissionsMock).toHaveBeenLastCalledWith(expect.objectContaining({ api_id: "a1", limit: 100, search: undefined }))
    await u().type(screen.getByPlaceholderText("Search permissions…"), "delete{Enter}")
    expect(usePermissionsMock).toHaveBeenLastCalledWith(expect.objectContaining({ api_id: "a1", search: "delete" }))
    expect(screen.getByText("orders:read")).toBeInTheDocument()
    expect(screen.getByText("Showing the first 1 of 125 matches. Refine your search to narrow the list.")).toBeInTheDocument()
  })

  it("adds the chosen API and closes", async () => {
    addApiMutateAsync.mockResolvedValue(undefined)
    const onOpenChange = vi.fn()
    renderWithProviders(<AddClientApiDialog open onOpenChange={onOpenChange} clientId="c1" />)
    await pickApi()
    await u().click(screen.getByRole("button", { name: /add api/i }))
    expect(addApiMutateAsync).toHaveBeenCalledWith({ clientId: "c1", data: { api_ids: ["a1"] } })
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it("sends one request when Add is double-clicked in flight (UIX-226)", async () => {
    addApiMutateAsync.mockImplementation(() => new Promise(() => {}))
    renderWithProviders(<AddClientApiDialog open onOpenChange={vi.fn()} clientId="c1" />)
    await pickApi()
    await u().dblClick(screen.getByRole("button", { name: /add api/i }))
    expect(addApiMutateAsync).toHaveBeenCalledTimes(1)
  })
})
