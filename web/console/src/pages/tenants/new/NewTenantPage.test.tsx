import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import NewTenantPage from "./NewTenantPage"

const mocks = vi.hoisted(() => ({
  create: vi.fn(),
  setOwner: vi.fn(),
  navigate: vi.fn(),
  showError: vi.fn(),
  controlled: { value: false },
}))

vi.mock("react-router-dom", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-router-dom")>()),
  useNavigate: () => mocks.navigate,
}))
vi.mock("@/hooks/useTenants", () => ({ useCreateTenant: () => ({ mutateAsync: mocks.create, isPending: false }) }))
vi.mock("@/hooks/useTenantMembers", () => ({ useSetFirstOwner: () => ({ mutateAsync: mocks.setOwner, isPending: false }) }))
vi.mock("@/hooks/useUsers", () => ({
  useMembershipCandidates: () => ({ data: { rows: [{ user_id: "u1", username: "nina", fullname: "Nina Berg", email: "nina@acme.test" }] }, isLoading: false }),
}))
vi.mock("@/hooks/useSetup", () => ({ useControlledMode: () => mocks.controlled.value }))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showError: mocks.showError, parseError: (error: Error) => ({ message: error.message, isValidationError: false }) }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })
const press = (name: string) => u().click(screen.getByRole("button", { name }))
const heading = (name: string) => screen.findByRole("heading", { level: 2, name })

async function toOwner(displayName = "Globex Europe") {
  await u().type(screen.getByLabelText(/display name/i), displayName)
  await u().type(screen.getByLabelText(/description/i), "European offices")
  await press("Next")
  await heading("Who will run it?")
}

describe("NewTenantPage", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.controlled.value = false
    mocks.create.mockImplementation((data) => Promise.resolve({ ...data, tenant_id: "t9", console_url: "https://globex.console.test", identity_url: "https://globex.identity.test" }))
  })

  it("creates a pending tenant and invites its first owner (UIX-263)", async () => {
    renderWithProviders(<NewTenantPage />)
    await toOwner()
    await press("Create and invite")
    expect(await screen.findByText("Enter a valid email address")).toBeInTheDocument()
    expect(mocks.create).not.toHaveBeenCalled()

    await u().type(screen.getByLabelText(/email of the first owner/i), "hana@globex.test")
    await press("Create and invite")
    await heading("Globex Europe is created")
    expect(mocks.create).toHaveBeenCalledWith({ name: "globex-europe", display_name: "Globex Europe", description: "European offices", status: "pending" })
    expect(mocks.setOwner).toHaveBeenCalledWith({ tenantId: "t9", email: "hana@globex.test" })
    expect(screen.getByText(/waiting for hana@globex\.test/)).toBeInTheDocument()
    await press("Open the tenant")
    expect(mocks.navigate).toHaveBeenCalledWith("/tenants/t9")
  })

  it("takes someone who has an account", async () => {
    renderWithProviders(<NewTenantPage />)
    await toOwner()
    await u().click(screen.getByRole("radio", { name: /someone who has an account/i }))
    await u().click(await screen.findByRole("checkbox", { name: /nina berg/i }))
    await press("Create tenant")
    await heading("Globex Europe is created")
    expect(mocks.setOwner).toHaveBeenCalledWith({ tenantId: "t9", userId: "u1" })
  })

  it("can leave the owner for later", async () => {
    renderWithProviders(<NewTenantPage />)
    await toOwner()
    await u().click(screen.getByRole("radio", { name: /decide later/i }))
    await press("Create tenant")
    expect(await screen.findByText(/it is pending/i)).toBeInTheDocument()
    expect(mocks.setOwner).not.toHaveBeenCalled()
  })

  it("never creates it twice when the owner could not be set", async () => {
    mocks.setOwner.mockRejectedValueOnce(new Error("mail is not set up"))
    renderWithProviders(<NewTenantPage />)
    await toOwner()
    await u().type(screen.getByLabelText(/email of the first owner/i), "hana@globex.test")
    await press("Create and invite")
    expect(await screen.findByText(/its first owner was not set: mail is not set up/)).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Create and invite" })).not.toBeInTheDocument()
  })

  it("goes back to the name when the server refuses it", async () => {
    mocks.create.mockRejectedValueOnce(new Error("a tenant named globex-europe already exists"))
    renderWithProviders(<NewTenantPage />)
    await toOwner()
    await u().click(screen.getByRole("radio", { name: /decide later/i }))
    await press("Create tenant")
    expect(await screen.findByText(/already taken/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/tenant name/i)).toHaveAttribute("aria-invalid", "true")
  })

  it("blocks a reserved name before it reaches the server", async () => {
    renderWithProviders(<NewTenantPage />)
    await u().type(screen.getByLabelText(/display name/i), "Console")
    await u().type(screen.getByLabelText(/description/i), "European offices")
    await press("Next")
    expect(await screen.findByText(/reserved by the platform/i)).toBeInTheDocument()
  })

  it("says who owns tenants on a controlled instance (TEN-017)", () => {
    mocks.controlled.value = true
    renderWithProviders(<NewTenantPage />)
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled()
    expect(screen.getByLabelText(/tenant name/i)).toBeDisabled()
    expect(screen.getByText(/managed by a control plane/i)).toBeInTheDocument()
  })
})
