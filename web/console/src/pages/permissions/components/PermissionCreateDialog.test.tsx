import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { PermissionCreateDialog } from "./PermissionCreateDialog"

const { createMutateAsync, useApisMock, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  useApisMock: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/usePermissions", () => ({
  useCreatePermission: () => ({ mutateAsync: createMutateAsync, isPending: false }),
}))
vi.mock("@/hooks/useApis", () => ({ useApis: (...args: unknown[]) => useApisMock(...args) }))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({
    showSuccess: showSuccessMock,
    showError: showErrorMock,
    parseError: (error: unknown) => ({
      message: error instanceof Error ? error.message : String(error),
      isValidationError: false,
      isConflict: (error as { status?: number }).status === 409,
    }),
  }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

async function fillValid() {
  await u().click(screen.getByRole("combobox", { name: /^api/i }))
  await u().click(await screen.findByText("Orders API"))
  await u().type(screen.getByLabelText(/^permission name/i), "orders:read")
  await u().type(screen.getByLabelText(/^description/i), "Read orders")
}

describe("PermissionCreateDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useApisMock.mockReturnValue({
      data: { rows: [{ api_id: "a1", name: "orders", display_name: "Orders API" }], total: 1 },
      isLoading: false,
    })
  })

  it("creates the permission under the chosen API and closes", async () => {
    createMutateAsync.mockResolvedValueOnce(undefined)
    const onOpenChange = vi.fn()
    renderWithProviders(<PermissionCreateDialog open onOpenChange={onOpenChange} />)
    await fillValid()
    await u().click(screen.getByRole("button", { name: /create permission/i }))
    await waitFor(() =>
      expect(createMutateAsync).toHaveBeenCalledWith({ name: "orders:read", description: "Read orders", status: "active", api_id: "a1" }),
    )
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it("shows a 409 duplicate name on the Permission Name field (UIX-224)", async () => {
    createMutateAsync.mockRejectedValueOnce(Object.assign(new Error("orders:read permission already exists"), { status: 409 }))
    renderWithProviders(<PermissionCreateDialog open onOpenChange={vi.fn()} />)
    await fillValid()
    await u().click(screen.getByRole("button", { name: /create permission/i }))
    expect(await screen.findByText("orders:read permission already exists")).toBeInTheDocument()
    expect(screen.getByLabelText(/^permission name/i)).toHaveAttribute("aria-invalid", "true")
    expect(showErrorMock).toHaveBeenCalled()
  })
})
