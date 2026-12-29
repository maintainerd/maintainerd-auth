import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import TenantEditForm from "./TenantEditForm"

const mocks = vi.hoisted(() => ({
  tenant: { tenant_id: "t2", name: "acme-corp", display_name: "Acme Corporation", description: "The Acme tenant", status: "active", is_system: false, console_url: "https://acme-corp.console.test" },
  update: vi.fn(),
  navigate: vi.fn(),
  showSuccess: vi.fn(),
  controlled: { value: false },
}))

vi.mock("react-router-dom", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-router-dom")>()),
  useParams: () => ({ id: "t2" }),
  useNavigate: () => mocks.navigate,
}))
vi.mock("@/hooks/useTenants", () => ({
  useTenantById: () => ({ data: mocks.tenant, isLoading: false }),
  useUpdateTenant: () => ({ mutateAsync: mocks.update, isPending: false }),
}))
vi.mock("@/hooks/useSetup", () => ({ useControlledMode: () => mocks.controlled.value }))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: mocks.showSuccess, showError: vi.fn(), parseError: (error: Error) => ({ message: error.message, isValidationError: false }) }),
}))

const save = () => userEvent.setup({ pointerEventsCheck: 0 }).click(screen.getByRole("button", { name: /update tenant/i }))

describe("TenantEditForm", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.controlled.value = false
    renderWithProviders(<TenantEditForm />)
  })

  it("says where the tenant moved to after a rename (TEN-005)", async () => {
    mocks.update.mockResolvedValueOnce({ ...mocks.tenant, name: "acme-two", console_url: "https://acme-two.console.test" })
    await userEvent.type(screen.getByLabelText(/tenant name/i), "-two")
    await save()
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith("/tenants"))
    expect(mocks.showSuccess.mock.calls[0][0]).toContain("https://acme-two.console.test")
  })

  it.each([
    ["Name is reserved and cannot be used", /reserved by the platform/i],
    ["a tenant named acme-corp already exists", /already taken/i],
    ["Name must be a DNS-safe slug: lowercase letters, numbers, and hyphens, starting and ending with an alphanumeric", /DNS-safe slug/i],
    ["Description must be between 8 and 200 characters", /Description must be between 8 and 200/i],
  ])("shows the server's %j on its field", async (message, shown) => {
    mocks.update.mockRejectedValueOnce(new Error(message))
    await save()
    expect(await screen.findByText(shown)).toBeInTheDocument()
    expect(mocks.navigate).not.toHaveBeenCalled()
  })
})
