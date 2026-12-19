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
