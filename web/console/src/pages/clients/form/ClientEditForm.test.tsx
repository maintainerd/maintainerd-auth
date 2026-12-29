import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { useLocation } from "react-router-dom"
import { renderWithProviders } from "@/test/utils"
import ClientEditForm from "./ClientEditForm"

const {
  useClientMock,
  useClientConfigMock,
  updateMutateAsync,
  replaceUrisMutateAsync,
  setLogoMutateAsync,
  navigateMock,
  showSuccessMock,
  showErrorMock,
  parseErrorMock,
} = vi.hoisted(() => ({
  useClientMock: vi.fn(),
  useClientConfigMock: vi.fn(),
  updateMutateAsync: vi.fn(),
  replaceUrisMutateAsync: vi.fn(),
  setLogoMutateAsync: vi.fn(),
  navigateMock: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
  parseErrorMock: vi.fn(),
}))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return {
    ...actual,
    useParams: () => ({ clientId: "c1" }),
    useNavigate: () => navigateMock,
    useLocation: vi.fn(() => ({ state: null })),
  }
})

vi.mock("@/hooks/useClients", () => ({
  useClient: (...args: unknown[]) => useClientMock(...args),
  useUpdateClient: () => ({ mutateAsync: updateMutateAsync, isPending: false }),
  useClientConfig: (...args: unknown[]) => useClientConfigMock(...args),
  useReplaceClientUris: () => ({ mutateAsync: replaceUrisMutateAsync, isPending: false }),
  useSetClientLogo: () => ({ mutateAsync: setLogoMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useBranding", () => ({
  useBrandings: () => ({ data: [] }),
  useUploadBrandingImage: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({
    showSuccess: showSuccessMock,
    showError: showErrorMock,
    parseError: parseErrorMock,
  }),
}))

vi.mock("@/hooks/useTenant", () => ({ useTenant: () => ({ currentTenant: { tenant_id: "t1" } }) }))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

function makeClient(overrides: Record<string, unknown> = {}) {
  return {
    client_id: "c1",
    name: "console",
    display_name: "Console App",
    client_type: "traditional",
    domain: "app.example.com",
    status: "active",
    is_default: false,
    is_system: false,
    branding_id: null,
    allow_registration: true,
    allow_magic_link: false,
    uris: [],
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  }
}

const open = (client: Record<string, unknown> = {}, config: Record<string, unknown> = {}) => {
  useClientMock.mockReturnValue({ data: makeClient(client), isLoading: false })
  useClientConfigMock.mockReturnValue({ data: config })
  return renderWithProviders(<ClientEditForm />)
}
const save = () => u().click(screen.getByRole("button", { name: /update client/i }))

describe("ClientEditForm", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useClientMock.mockReturnValue({ data: undefined, isLoading: false })
    useClientConfigMock.mockReturnValue({ data: {} })
    parseErrorMock.mockImplementation((error: unknown) => ({
      message: error instanceof Error ? error.message : String(error),
    }))
    vi.mocked(useLocation).mockReturnValue({ state: null } as ReturnType<typeof useLocation>)
  })

  // The save replaces the whole config: a form without it would wipe it (UIX-372).
  it.each([
    [{ status: 503 }, "Couldn't load this page"],
    [{ status: 403 }, "You don't have access"],
  ])("does not open for editing when the settings did not load (%o)", (error, title) => {
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    useClientConfigMock.mockReturnValue({ data: undefined, isLoading: false, error })
    renderWithProviders(<ClientEditForm />)
    expect(screen.getByRole("heading", { name: title })).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /update client/i })).not.toBeInTheDocument()
  })

  it("waits for the settings before it opens for editing", () => {
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    useClientConfigMock.mockReturnValue({ data: undefined, isLoading: true })
    const { container } = renderWithProviders(<ClientEditForm />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument()
  })

  it("shows the loading skeleton while fetching the client to edit", () => {
    useClientMock.mockReturnValue({ data: undefined, isLoading: true })
    const { container } = renderWithProviders(<ClientEditForm />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
  })

  it("shows the not-found state when the client doesn't exist", () => {
    useClientMock.mockReturnValue({ data: undefined, isLoading: false })
    renderWithProviders(<ClientEditForm />)
    expect(screen.getByText("Client not found")).toBeInTheDocument()
  })

  it("pre-fills the form and submits an update", async () => {
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    useClientConfigMock.mockReturnValue({
      data: {
        grant_types: ["authorization_code"],
        access_token_lifetime: 3600,
        allowed_scopes: ["openid", "profile"],
        required_acr: "2",
        session_idle_timeout: 900,
        jwks_uri: "https://app.example.com/jwks.json",
        // Not edited by the form, so carried through untouched.
        mtls_bound_cert_thumbprint: "abc123",
        custom: { region: "eu" },
      },
    })
    updateMutateAsync.mockResolvedValueOnce(undefined)
    renderWithProviders(<ClientEditForm />)

    expect(screen.getByLabelText(/^name/i)).toHaveValue("console")
    expect(screen.getByLabelText(/^display name/i)).toHaveValue("Console App")

    await u().click(screen.getByRole("button", { name: /update client/i }))

    // The whole body, so hydration and the saved config stay exactly as they were.
    await waitFor(() =>
      expect(updateMutateAsync).toHaveBeenCalledWith({
        clientId: "c1",
        data: {
          name: "console",
          display_name: "Console App",
          client_type: "traditional",
          domain: "app.example.com",
          status: "active",
          branding_id: undefined,
          allow_registration: true,
          allow_magic_link: false,
          config: {
            mtls_bound_cert_thumbprint: "abc123",
            grant_types: ["authorization_code"],
            response_types: ["code"],
            token_endpoint_auth_method: "client_secret_basic",
            require_consent: true,
            pkce_required: true,
            allowed_scopes: ["openid", "profile"],
            access_token_lifetime: 3600,
            refresh_token_lifetime: 604800,
            required_acr: "2",
            session_idle_timeout: 900,
            jwks_uri: "https://app.example.com/jwks.json",
            custom: { region: "eu" },
          },
          backchannel_logout_uri: "",
          frontchannel_logout_uri: "",
          backchannel_logout_session_required: false,
          dpop_required: false,
          service_id: "",
          expected_updated_at: "2024-01-01T00:00:00Z",
        },
      }),
    )
    expect(showSuccessMock).toHaveBeenCalledWith("Client updated successfully")
    expect(navigateMock).toHaveBeenCalledWith("/clients")
  })

  it("hydrates stored metadata into the shared editor", async () => {
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    useClientConfigMock.mockReturnValue({
      data: { custom: { cognito_region: "us-east-1" } },
    })
    renderWithProviders(<ClientEditForm />)

    expect(await screen.findByDisplayValue("cognito_region")).toBeInTheDocument()
    expect(screen.getByDisplayValue("us-east-1")).toBeInTheDocument()
  })

  it("disables submit and shows the system badge and warning for system clients", () => {
    useClientMock.mockReturnValue({ data: makeClient({ is_system: true }), isLoading: false })
    renderWithProviders(<ClientEditForm />)
    expect(screen.getByText("System")).toBeInTheDocument()
    expect(screen.getByText(/this is a system client/i)).toBeInTheDocument()
    expect(screen.getByRole("button", { name: /update client/i })).toBeDisabled()
  })

  it("honours location.state for the back destination", async () => {
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    vi.mocked(useLocation).mockReturnValue({
      state: { from: "/clients/c1", backLabel: "Back to Client Details" },
    } as unknown as ReturnType<typeof useLocation>)
    renderWithProviders(<ClientEditForm />)

    await u().click(screen.getByRole("button", { name: /back to client details/i }))
    expect(navigateMock).toHaveBeenCalledWith("/clients/c1")
  })

  it("shows every section on one page", () => {
    open()
    for (const title of ["Basic Information", "OAuth Flow Configuration", "Token Configuration", "Step-up & Session Security", "Metadata"]) {
      expect(screen.getAllByText(title).length).toBeGreaterThan(0)
    }
  })

  it("puts a 409 duplicate name on the Name field (UIX-224)", async () => {
    const err = new Error("my-client auth client already exists")
    updateMutateAsync.mockRejectedValueOnce(err)
    parseErrorMock.mockReturnValueOnce({ message: err.message, isValidationError: false, isConflict: true })
    open()
    await save()

    expect(await screen.findByText("my-client auth client already exists")).toBeInTheDocument()
    expect(screen.getByLabelText(/^name/i)).toHaveAttribute("aria-invalid", "true")
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it("keyword-maps unstructured server errors onto a field", async () => {
    const err = new Error("display name is already taken")
    updateMutateAsync.mockRejectedValueOnce(err)
    open()
    await save()

    expect(await screen.findByText("display name is already taken")).toBeInTheDocument()
    expect(showErrorMock).toHaveBeenCalledWith(err)
  })

  it("keeps capital letters, lower-cased, in the Name field (UIX-223)", async () => {
    open({ name: "" })
    await u().type(screen.getByLabelText(/^name/i), "Qa-App_One")
    expect(screen.getByLabelText(/^name/i)).toHaveValue("qa-app_one")
  })

  // ── Settings rules (clientSchema) ────────────────────────────────────────
  it("reports a settings rule as a toast and blocks the save", async () => {
    open()
    await u().type(screen.getByPlaceholderText("https://your-app.com/callback"), "http://app.example.com/cb")
    await save()

    await waitFor(() =>
      expect(showErrorMock).toHaveBeenCalledWith("Redirect URI must use https (http is only allowed for 127.0.0.1 and [::1])"),
    )
    expect(updateMutateAsync).not.toHaveBeenCalled()
  })

  it("shows a session timeout rule on its field and saves once it is fixed", async () => {
    open({}, { session_idle_timeout: 3600, session_absolute_timeout: 600 })
    await save()

    const message = "Absolute timeout must be greater than or equal to the idle timeout"
    expect(await screen.findByText(message)).toBeInTheDocument()
    expect(showErrorMock).toHaveBeenCalledWith(message)
    expect(updateMutateAsync).not.toHaveBeenCalled()

    await u().type(screen.getByLabelText(/^session absolute timeout/i), "0")
    await waitFor(() => expect(screen.queryByText(message)).not.toBeInTheDocument())
    await save()
    await waitFor(() => expect(updateMutateAsync).toHaveBeenCalledTimes(1))
    expect(updateMutateAsync.mock.calls[0][0].data.config).toMatchObject({ session_idle_timeout: 3600, session_absolute_timeout: 6000 })
  })

  it("applies the new client type's OAuth defaults when the type changes", async () => {
    open()
    await u().click(screen.getByRole("radio", { name: /machine/i }))
    await u().type(screen.getByLabelText(/allowed scopes/i), "api:read")
    await save()

    await waitFor(() => expect(updateMutateAsync).toHaveBeenCalledTimes(1))
    expect(updateMutateAsync.mock.calls[0][0].data).toMatchObject({
      client_type: "m2m",
      config: { grant_types: ["client_credentials"], response_types: [], token_endpoint_auth_method: "client_secret_basic", pkce_required: false, allowed_scopes: ["api:read"] },
    })
  })

  // ── The writes beside the client itself ──────────────────────────────────
  it("saves every URI in one replace write (UIX-003)", async () => {
    open()
    await u().type(screen.getByPlaceholderText("https://your-app.com/callback"), "https://app.example.com/cb")
    await save()

    await waitFor(() => expect(replaceUrisMutateAsync).toHaveBeenCalledTimes(1))
    expect(replaceUrisMutateAsync).toHaveBeenCalledWith({ clientId: "c1", data: expect.objectContaining({ redirect_uri: ["https://app.example.com/cb"] }) })
  })

  it("saves the logo only when it changed (UIX-386)", async () => {
    open({ logo_uri: "/public/branding/images/p1" })
    await save()
    await waitFor(() => expect(navigateMock).toHaveBeenCalled())
    expect(setLogoMutateAsync).not.toHaveBeenCalled()

    await u().click(screen.getByRole("button", { name: "Change" }))
    await u().click(screen.getByRole("button", { name: "Remove" }))
    await save()
    await waitFor(() => expect(setLogoMutateAsync).toHaveBeenCalledWith({ clientId: "c1", logoUri: "" }))
  })

  // ── Unsaved-changes guard ────────────────────────────────────────────────
  it("cancel with a pristine form navigates immediately", async () => {
    open()
    await u().click(screen.getByRole("button", { name: "Cancel" }))
    expect(navigateMock).toHaveBeenCalledWith("/clients")
  })

  it.each([
    ["a field", () => u().type(screen.getByLabelText(/^display name/i), "x")],
    ["a switch", () => u().click(screen.getByRole("switch", { name: /require consent/i }))],
    ["the metadata", () => u().click(screen.getByRole("button", { name: /add field/i }))],
  ])("asks before it drops a change of %s", async (_, change) => {
    open()
    await change()
    await u().click(screen.getByRole("button", { name: "Cancel" }))
    expect(await screen.findByText("Discard changes?")).toBeInTheDocument()
    expect(navigateMock).not.toHaveBeenCalled()

    await u().click(screen.getByRole("button", { name: "Keep editing" }))
    await waitFor(() => expect(screen.queryByText("Discard changes?")).not.toBeInTheDocument())
    await u().click(screen.getByRole("button", { name: "Cancel" }))
    await u().click(await screen.findByRole("button", { name: "Discard changes" }))
    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith("/clients"))
  })
})
