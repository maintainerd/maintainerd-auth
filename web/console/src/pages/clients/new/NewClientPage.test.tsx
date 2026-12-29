import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import NewClientPage from "./NewClientPage"

const mocks = vi.hoisted(() => ({
  create: vi.fn(),
  replaceUris: vi.fn(),
  setLogo: vi.fn(),
  navigate: vi.fn(),
  showError: vi.fn(),
  parseError: vi.fn(),
}))

vi.mock("react-router-dom", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react-router-dom")>()),
  useNavigate: () => mocks.navigate,
}))
vi.mock("@/hooks/useClients", () => ({
  useCreateClient: () => ({ mutateAsync: mocks.create, reset: vi.fn(), isPending: false }),
  useReplaceClientUris: () => ({ mutateAsync: mocks.replaceUris, isPending: false }),
  useSetClientLogo: () => ({ mutateAsync: mocks.setLogo, isPending: false }),
}))
vi.mock("@/hooks/useBranding", () => ({
  useBrandings: () => ({ data: [] }),
  useUploadBrandingImage: () => ({ mutateAsync: vi.fn().mockResolvedValue({ url: "/public/branding/images/p1" }), isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showError: mocks.showError, parseError: mocks.parseError }),
}))
vi.mock("@/hooks/useTenant", () => ({
  useTenant: () => ({ currentTenant: { tenant_id: "t1" }, identityUrl: "https://identity.acme.test", issuer: "https://issuer.acme.test" }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })
const press = (name: string | RegExp) => u().click(screen.getByRole("button", { name }))
const heading = (name: string) => screen.findByRole("heading", { level: 2, name })
const callback = () => screen.getByPlaceholderText("https://your-app.com/callback")

/** Goes to the last step of a single page app, which is the first choice. */
async function toCheck(redirect = "https://app.example.com/cb") {
  await press("Next")
  await u().type(await screen.findByLabelText(/^display name/i), "My Client App")
  await press("Next")
  await heading("Where do people come back to?")
  if (redirect) await u().type(callback(), redirect)
  await press("Next")
}
const create = () => press("Create application")

describe("NewClientPage", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.create.mockResolvedValue({ client: { client_id: "c9", identifier: "cid-9", display_name: "My Client App", client_type: "spa" } })
    mocks.parseError.mockImplementation((error: unknown) => ({ message: error instanceof Error ? error.message : String(error) }))
    renderWithProviders(<NewClientPage />)
  })

  it("creates a single page app with the safe settings", async () => {
    await toCheck()
    await heading("Check and create")
    await create()

    // The whole body, so the defaults of a new application stay exactly as they are.
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({
        name: "my-client-app",
        display_name: "My Client App",
        domain: "",
        client_type: "spa",
        status: "active",
        branding_id: undefined,
        allow_registration: true,
        allow_magic_link: false,
        config: {
          grant_types: ["authorization_code", "refresh_token"],
          response_types: ["code"],
          token_endpoint_auth_method: "none",
          require_consent: true,
          pkce_required: true,
          allowed_scopes: [],
          access_token_lifetime: 3600,
          refresh_token_lifetime: 604800,
        },
        backchannel_logout_uri: "",
        frontchannel_logout_uri: "",
        backchannel_logout_session_required: false,
        dpop_required: false,
        service_id: "",
      }),
    )
    expect(mocks.replaceUris).toHaveBeenCalledWith({ clientId: "c9", data: expect.objectContaining({ redirect_uri: ["https://app.example.com/cb"] }) })
    expect(mocks.setLogo).not.toHaveBeenCalled()

    expect(await heading("My Client App is ready")).toBeInTheDocument()
    expect(screen.getByText(/https:\/\/issuer\.acme\.test/)).toBeInTheDocument()
    expect(screen.getByRole("link", { name: /sign-in page/i })).toHaveAttribute("href", "https://identity.acme.test/login?client_id=cid-9")
    await press("Open My Client App")
    expect(mocks.navigate).toHaveBeenCalledWith("/clients/c9")
  })

  it("stays on a step until it is right, and moves the focus to the next one", async () => {
    await press("Next")
    await press("Next")
    expect(await screen.findByText("Display name is required")).toBeInTheDocument()

    await u().type(screen.getByLabelText(/^display name/i), "Pinelog")
    expect(screen.getByLabelText(/^name/i)).toHaveValue("pinelog")
    expect(screen.queryByText("Client name is required")).not.toBeInTheDocument()
    await press("Next")
    expect(await heading("Where do people come back to?")).toHaveFocus()

    await u().type(callback(), "http://app.example.com/cb")
    await press("Next")
    expect(await screen.findByText(/must use https/)).toBeInTheDocument()
    expect(screen.getByRole("listitem", { current: "step" })).toHaveTextContent("Sign-in")
  })

  it("keeps a name someone typed when the display name changes", async () => {
    await press("Next")
    await u().type(await screen.findByLabelText(/^display name/i), "Pinelog")
    await u().clear(screen.getByLabelText(/^name/i))
    await u().type(screen.getByLabelText(/^name/i), "pine")
    await u().type(screen.getByLabelText(/^display name/i), " Two")
    expect(screen.getByLabelText(/^name/i)).toHaveValue("pine")
  })

  it("asks a job for its scopes instead of addresses, and shows its secret once", async () => {
    mocks.create.mockResolvedValueOnce({
      client: { client_id: "c9", display_name: "Nightly", client_type: "m2m" },
      credentials: { oauth_client_id: "cid-9", client_secret: "s3cret-once" },
    })
    await u().click(screen.getByRole("radio", { name: /job or service/i }))
    await press("Next")
    await u().type(await screen.findByLabelText(/^display name/i), "Nightly")
    await press("Next")
    await heading("What may it ask for?")
    await press("Next")
    expect(await screen.findByText(/must declare its allowed scopes/)).toBeInTheDocument()
    await u().type(screen.getByLabelText(/allowed scopes/i), "notes:read")
    await press("Next")
    await create()

    expect(await screen.findByText(/s3cret-once/)).toBeInTheDocument()
    expect(mocks.create.mock.calls[0][0]).toMatchObject({ client_type: "m2m", config: { grant_types: ["client_credentials"], allowed_scopes: ["notes:read"] } })
    expect(mocks.replaceUris).not.toHaveBeenCalled()
  })

  it("keeps the one-time secret on screen when a later write fails (UIX-003)", async () => {
    mocks.create.mockResolvedValueOnce({
      client: { client_id: "c9", display_name: "My Client App", client_type: "traditional" },
      credentials: { oauth_client_id: "cid-9", client_secret: "s3cret-once" },
    })
    mocks.replaceUris.mockRejectedValueOnce(new Error("redirect URI must be https"))
    await toCheck()
    await create()

    expect(await screen.findByText(/s3cret-once/)).toBeInTheDocument()
    expect(screen.getByText(/its addresses were not saved: redirect URI must be https/)).toBeInTheDocument()
    expect(mocks.create).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole("button", { name: "Create application" })).not.toBeInTheDocument()
  })

  it("goes back to the name when it is taken (UIX-224)", async () => {
    const taken = new Error("my-client-app auth client already exists")
    mocks.create.mockRejectedValueOnce(taken)
    mocks.parseError.mockReturnValueOnce({ message: taken.message, isConflict: true })
    await toCheck()
    await create()

    expect(await screen.findByText(taken.message)).toBeInTheDocument()
    expect(screen.getByLabelText(/^name/i)).toHaveAttribute("aria-invalid", "true")
    expect(mocks.showError).toHaveBeenCalledWith(taken)
  })

  it("opens the advanced settings when one of them is wrong", async () => {
    await toCheck()
    await press(/^Step-up & Session Security/)
    await u().type(screen.getByLabelText(/^session idle timeout/i), "3600")
    await u().type(screen.getByLabelText(/^session absolute timeout/i), "600")
    await press(/^Step-up & Session Security/)
    await create()

    expect(await screen.findByText("Absolute timeout must be greater than or equal to the idle timeout")).toBeVisible()
    expect(mocks.create).not.toHaveBeenCalled()
  })

  it("says so when there is no address yet, and still creates it", async () => {
    await toCheck("")
    expect(await screen.findByText("Not set. Nobody can sign in until you add one.")).toBeInTheDocument()
    await create()
    await waitFor(() => expect(mocks.create).toHaveBeenCalled())
    expect(mocks.replaceUris).not.toHaveBeenCalled()
  })

  it("leaves at once when nothing was filled in, and asks when something was", async () => {
    await press("Cancel")
    expect(mocks.navigate).toHaveBeenCalledWith("/clients")

    mocks.navigate.mockClear()
    await press("Next")
    await u().type(await screen.findByLabelText(/^display name/i), "Pinelog")
    await press("Back to Clients")
    expect(await screen.findByText("Leave without saving?")).toBeInTheDocument()
    expect(mocks.navigate).not.toHaveBeenCalled()
  })
})
