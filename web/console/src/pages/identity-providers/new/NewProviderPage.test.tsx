import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import NewProviderPage from "./NewProviderPage"

const mocks = vi.hoisted(() => ({
  create: vi.fn(),
  update: vi.fn(),
  link: vi.fn(),
  test: vi.fn(),
  navigate: vi.fn(),
  showError: vi.fn(),
  testState: { data: undefined as unknown, error: null as unknown, isPending: false },
}))

vi.mock("react-router-dom", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-router-dom")>()),
  useNavigate: () => mocks.navigate,
}))
vi.mock("@/hooks/useIdentityProviders", () => ({
  useCreateIdentityProvider: () => ({ mutateAsync: mocks.create, isPending: false }),
  useUpdateIdentityProvider: () => ({ mutateAsync: mocks.update, isPending: false }),
  useTestIdentityProviderConnection: () => ({ mutate: mocks.test, ...mocks.testState }),
  useSamlServiceProviderMetadata: () => ({ data: undefined, isLoading: true, isError: false }),
}))
vi.mock("@/hooks/useClients", () => ({
  useClients: () => ({
    data: { rows: [
      { client_id: "c1", display_name: "Pinelog", name: "pinelog", client_type: "spa" },
      { client_id: "c2", display_name: "Nightly job", name: "nightly", client_type: "m2m" },
      { client_id: "c3", display_name: "Payroll", name: "payroll", client_type: "traditional" },
    ] },
    isLoading: false,
  }),
  useClient: (id: string) => ({ data: id ? { identifier: "cid-1" } : undefined }),
  useClientUris: () => ({ data: { uris: [{ type: "logout_uri", uri: "https://app.acme.test/bye" }, { type: "redirect_uri", uri: "https://app.acme.test/callback" }] }, isLoading: false }),
  useAddClientIdentityProvider: () => ({ mutateAsync: mocks.link, isPending: false }),
}))
vi.mock("@/hooks/useTenant", () => ({
  useTenant: () => ({ currentTenant: { tenant_id: "t1" }, identityUrl: "https://identity.acme.test" }),
}))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({
    showError: mocks.showError,
    parseError: (error: unknown) => ({
      message: error instanceof Error ? error.message : String(error),
      isConflict: (error as { status?: number }).status === 409,
    }),
  }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })
const press = (name: string | RegExp) => u().click(screen.getByRole("button", { name }))
const heading = (name: string) => screen.findByRole("heading", { level: 2, name })
const conflict = (message: string) => Object.assign(new Error(message), { status: 409 })
const saved = (data: { name: string; provider: string }) => ({ ...data, identity_provider_id: "p1", identifier: "idp-1", callback_url: "https://api.acme.test/callback/idp-1" })

async function fillKeys() {
  await u().type(screen.getByLabelText(/client id/i), "cid")
  await u().type(screen.getByLabelText(/^oauth client secret/i), "s3cret")
  await press("Next")
}

describe("NewProviderPage", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.testState = { data: undefined, error: null, isPending: false }
    mocks.create.mockImplementation((data) => Promise.resolve(saved(data)))
    mocks.update.mockImplementation(({ data }) => Promise.resolve(saved(data)))
    renderWithProviders(<NewProviderPage />)
  })

  it("saves it switched off first, and turns it on at the end", async () => {
    await press("Next")
    await heading("Connect Google")
    expect(mocks.create).toHaveBeenCalledWith(expect.objectContaining({ name: "google", display_name: "Google", provider: "google", provider_type: "social", status: "inactive", issuer: null }))
    expect(screen.getByText("https://api.acme.test/callback/idp-1")).toBeInTheDocument()

    await fillKeys()
    await heading("Who can use it?")
    expect(mocks.update).toHaveBeenLastCalledWith({
      identityProviderId: "p1",
      data: expect.objectContaining({ status: "inactive", issuer: "https://accounts.google.com", provider_client_id: "cid", provider_client_secret: "s3cret" }),
    })
    // Nobody signs in to a job.
    expect(screen.queryByText("Nightly job")).not.toBeInTheDocument()
    await u().click(screen.getByRole("checkbox", { name: /pinelog/i }))
    await press("Next")

    await heading("Test it, then turn it on")
    expect(mocks.test).toHaveBeenCalledTimes(1)
    expect(mocks.test.mock.calls[0][0]).toEqual({ provider: "google", discovery_url: "https://accounts.google.com", client_id: "cid", client_secret: "s3cret" })
    expect(mocks.update.mock.calls.every(([{ data }]) => data.status === "inactive")).toBe(true)
    await press("Turn on")

    await heading("Google is on")
    expect(mocks.update).toHaveBeenLastCalledWith({ identityProviderId: "p1", data: expect.objectContaining({ status: "active" }) })
    expect(mocks.link).toHaveBeenCalledTimes(1)
    expect(mocks.link).toHaveBeenCalledWith({ clientId: "c1", data: expect.objectContaining({ identity_provider_id: "p1", enabled: true, is_default: false }) })
    expect(screen.getByRole("link", { name: /try it/i })).toHaveAttribute("href", expect.stringMatching(/^https:\/\/identity\.acme\.test\/oauth\/authorize\?.*client_id=cid-1&redirect_uri=https%3A%2F%2Fapp\.acme\.test%2Fcallback&/))
  })

  it("takes the next free name when there is one of this kind already", async () => {
    mocks.create.mockRejectedValueOnce(conflict("google idp already exists"))
    await press("Next")
    await heading("Connect Google")
    expect(mocks.create.mock.calls.map(([data]) => data.name)).toEqual(["google", "google-2"])
    expect(mocks.showError).not.toHaveBeenCalled()
  })

  it("asks for the keys before it goes on", async () => {
    await press("Next")
    await heading("Connect Google")
    await press("Next")
    expect(await screen.findByText(/client id is required/i)).toBeInTheDocument()
    expect(screen.getByText(/client secret is required/i)).toBeInTheDocument()
    expect(mocks.update).not.toHaveBeenCalled()
  })

  it("changes the same record when another provider is picked after all", async () => {
    await press("Next")
    await heading("Connect Google")
    await press("Back")
    await u().click(screen.getByRole("radio", { name: "GitHub" }))
    await press("Next")
    await heading("Connect GitHub")
    expect(mocks.create).toHaveBeenCalledTimes(1)
    expect(mocks.update).toHaveBeenCalledWith({ identityProviderId: "p1", data: expect.objectContaining({ provider: "github", name: "github", status: "inactive" }) })
  })

  it("shows an issuer that is in use where it can be corrected (UIX-303)", async () => {
    await press("Next")
    await heading("Connect Google")
    mocks.update.mockRejectedValueOnce(conflict("another identity provider already uses this issuer"))
    await fillKeys()
    await waitFor(() => expect(screen.getByLabelText(/issuer url/i)).toHaveAttribute("aria-invalid", "true"))
    expect(screen.getByLabelText(/issuer url/i)).toBeVisible()
  })

  it("says which application was not connected, and that the provider is on", async () => {
    mocks.link.mockRejectedValueOnce(new Error("no access"))
    await press("Next")
    await heading("Connect Google")
    await fillKeys()
    await heading("Who can use it?")
    await u().click(screen.getByRole("checkbox", { name: /payroll/i }))
    await press("Next")
    await heading("Test it, then turn it on")
    await press("Turn on")
    await heading("Google is on")
    expect(screen.getByText("Payroll was not connected: no access")).toBeInTheDocument()
  })
})
