import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { useParams, useLocation } from "react-router-dom"
import { renderWithProviders } from "@/test/utils"
import ClientAddOrUpdateForm from "./ClientAddOrUpdateForm"

const {
  useClientMock,
  useClientConfigMock,
  createMutateAsync,
  updateMutateAsync,
  replaceUrisMutateAsync,
  createResetMock,
  navigateMock,
  showSuccessMock,
  showErrorMock,
  parseErrorMock,
} = vi.hoisted(() => ({
  useClientMock: vi.fn(),
  useClientConfigMock: vi.fn(),
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn(),
  replaceUrisMutateAsync: vi.fn(),
  createResetMock: vi.fn(),
  navigateMock: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
  parseErrorMock: vi.fn(),
}))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return {
    ...actual,
    useParams: vi.fn(() => ({})),
    useNavigate: () => navigateMock,
    useLocation: vi.fn(() => ({ state: null })),
  }
})

vi.mock("@/hooks/useClients", () => ({
  useClient: (...args: unknown[]) => useClientMock(...args),
  useCreateClient: () => ({ mutateAsync: createMutateAsync, reset: createResetMock, isPending: false }),
  useUpdateClient: () => ({ mutateAsync: updateMutateAsync, isPending: false }),
  useClientConfig: (...args: unknown[]) => useClientConfigMock(...args),
  useReplaceClientUris: () => ({ mutateAsync: replaceUrisMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useBranding", () => ({
  useBrandings: () => ({ data: [] }),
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

function setCreateMode() {
  vi.mocked(useParams).mockReturnValue({})
}

function setEditMode() {
  vi.mocked(useParams).mockReturnValue({ clientId: "c1" })
}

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

describe("ClientAddOrUpdateForm", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useClientMock.mockReturnValue({ data: undefined, isLoading: false })
    useClientConfigMock.mockReturnValue({ data: {} })
    parseErrorMock.mockImplementation((error: unknown) => ({
      message: error instanceof Error ? error.message : String(error),
    }))
    vi.mocked(useLocation).mockReturnValue({ state: null } as ReturnType<typeof useLocation>)
    setCreateMode()
  })

  // The save replaces the whole config: a form without it would wipe it (UIX-372).
  it.each([
    [{ status: 503 }, "Couldn't load this page"],
    [{ status: 403 }, "You don't have access"],
  ])("does not open for editing when the settings did not load (%o)", (error, title) => {
    setEditMode()
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    useClientConfigMock.mockReturnValue({ data: undefined, isLoading: false, error })
    renderWithProviders(<ClientAddOrUpdateForm />)
    expect(screen.getByRole("heading", { name: title })).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /update client/i })).not.toBeInTheDocument()
  })

  it("waits for the settings before it opens for editing", () => {
    setEditMode()
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    useClientConfigMock.mockReturnValue({ data: undefined, isLoading: true })
    const { container } = renderWithProviders(<ClientAddOrUpdateForm />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument()
  })

  // ── Create mode ──────────────────────────────────────────────────────────
  it("renders the create form with its card sections", () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    const headings = screen.getAllByText("Create Client")
    expect(headings.length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText("Basic Information")).toBeInTheDocument()
    expect(screen.getByText("OAuth Flow Configuration")).toBeInTheDocument()
    expect(screen.getByText("Token Configuration")).toBeInTheDocument()
    expect(screen.getByText("Step-up & Session Security")).toBeInTheDocument()
    expect(screen.getByText("Metadata")).toBeInTheDocument()
    expect(screen.getByLabelText(/^name/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/^display name/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/^domain/i)).toBeInTheDocument()
  })

  it("submits create and navigates back on success", async () => {
    createMutateAsync.mockResolvedValueOnce({ client: { client_id: "c9" } })
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "my-client")
    await u().type(screen.getByLabelText(/^display name/i), "My Client App")
    await u().type(screen.getByLabelText(/^domain/i), "app.example.com")
    await u().click(screen.getByRole("button", { name: /create client/i }))

    // The whole body, so the create defaults stay exactly as they were.
    await waitFor(() =>
      expect(createMutateAsync).toHaveBeenCalledWith({
        name: "my-client",
        display_name: "My Client App",
        domain: "app.example.com",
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
    expect(showSuccessMock).toHaveBeenCalledWith("Client created successfully")
    expect(navigateMock).toHaveBeenCalledWith("/clients")
  })

  it("shows validation errors for blank required fields on create", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().click(screen.getByRole("button", { name: /create client/i }))
    expect(await screen.findByText("Client name is required")).toBeInTheDocument()
    expect(screen.getByText("Display name is required")).toBeInTheDocument()
    // Domain is optional (TEN-014).
    expect(screen.queryByText(/domain is required/i)).not.toBeInTheDocument()
    expect(createMutateAsync).not.toHaveBeenCalled()
  })

  it("maps structured server field errors onto the offending inputs", async () => {
    const err = new Error("validation failed")
    createMutateAsync.mockRejectedValueOnce(err)
    parseErrorMock.mockReturnValueOnce({
      message: "validation failed",
      fieldErrors: { name: "Client name already exists" },
      isValidationError: true,
    })
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "my-client")
    await u().type(screen.getByLabelText(/^display name/i), "My Client App")
    await u().type(screen.getByLabelText(/^domain/i), "app.example.com")
    await u().click(screen.getByRole("button", { name: /create client/i }))

    expect(await screen.findByText("Client name already exists")).toBeInTheDocument()
    expect(showErrorMock).toHaveBeenCalledWith(err)
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it("puts a 409 duplicate name on the Name field (UIX-224)", async () => {
    const err = new Error("my-client auth client already exists")
    createMutateAsync.mockRejectedValueOnce(err)
    parseErrorMock.mockReturnValueOnce({ message: err.message, isValidationError: false, isConflict: true })
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "my-client")
    await u().type(screen.getByLabelText(/^display name/i), "My Client App")
    await u().type(screen.getByLabelText(/^domain/i), "app.example.com")
    await u().click(screen.getByRole("button", { name: /create client/i }))

    expect(await screen.findByText("my-client auth client already exists")).toBeInTheDocument()
    expect(screen.getByLabelText(/^name/i)).toHaveAttribute("aria-invalid", "true")
  })

  it("keeps capital letters, lower-cased, in the Name field (UIX-223)", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "Qa-App_One")
    expect(screen.getByLabelText(/^name/i)).toHaveValue("qa-app_one")
  })

  it("keeps focus on the Client Type select after a keyboard choice (UIX-235)", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    const trigger = screen.getByRole("combobox", { name: /client type/i })
    const user = u()
    trigger.focus()
    await user.keyboard("{Enter}")
    await user.keyboard("{ArrowDown}")
    await user.keyboard("{Enter}")
    await waitFor(() => expect(screen.getByRole("combobox", { name: /client type/i })).toHaveTextContent("Traditional Web Application"))
    expect(screen.getByRole("combobox", { name: /client type/i })).toHaveFocus()
  })

  it("keyword-maps unstructured server errors onto a field", async () => {
    const err = new Error("display name is already taken")
    createMutateAsync.mockRejectedValueOnce(err)
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "my-client")
    await u().type(screen.getByLabelText(/^display name/i), "My Client App")
    await u().type(screen.getByLabelText(/^domain/i), "app.example.com")
    await u().click(screen.getByRole("button", { name: /create client/i }))

    expect(await screen.findByText("display name is already taken")).toBeInTheDocument()
    expect(showErrorMock).toHaveBeenCalledWith(err)
  })

  // ── Settings rules (clientSchema) ────────────────────────────────────────
  it("reports a settings rule as a toast and blocks the save", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "my-client")
    await u().type(screen.getByLabelText(/^display name/i), "My Client App")
    await u().type(screen.getByPlaceholderText("https://your-app.com/callback"), "http://app.example.com/cb")
    await u().click(screen.getByRole("button", { name: /create client/i }))

    await waitFor(() =>
      expect(showErrorMock).toHaveBeenCalledWith(
        "Redirect URI must use https (http is only allowed for 127.0.0.1 and [::1])",
      ),
    )
    expect(createMutateAsync).not.toHaveBeenCalled()
  })

  it("shows a session timeout rule on its field and saves once it is fixed", async () => {
    createMutateAsync.mockResolvedValueOnce({ client: { client_id: "c9" } })
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "my-client")
    await u().type(screen.getByLabelText(/^display name/i), "My Client App")
    await u().type(screen.getByLabelText(/^session idle timeout/i), "3600")
    await u().type(screen.getByLabelText(/^session absolute timeout/i), "600")
    await u().click(screen.getByRole("button", { name: /create client/i }))

    const message = "Absolute timeout must be greater than or equal to the idle timeout"
    expect(await screen.findByText(message)).toBeInTheDocument()
    expect(showErrorMock).toHaveBeenCalledWith(message)
    expect(createMutateAsync).not.toHaveBeenCalled()

    await u().type(screen.getByLabelText(/^session absolute timeout/i), "0")
    await waitFor(() => expect(screen.queryByText(message)).not.toBeInTheDocument())
    await u().click(screen.getByRole("button", { name: /create client/i }))
    await waitFor(() =>
      expect(createMutateAsync).toHaveBeenCalledWith(
        expect.objectContaining({
          config: expect.objectContaining({ session_idle_timeout: 3600, session_absolute_timeout: 6000 }),
        }),
      ),
    )
  })

  it("applies the new client type's OAuth defaults when the type changes", async () => {
    createMutateAsync.mockResolvedValueOnce({ client: { client_id: "c9" } })
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "my-service")
    await u().type(screen.getByLabelText(/^display name/i), "My Service App")
    await u().click(screen.getByRole("combobox", { name: /client type/i }))
    await u().click(await screen.findByRole("option", { name: /machine/i }))
    await u().type(screen.getByLabelText(/allowed scopes/i), "api:read")
    await u().click(screen.getByRole("button", { name: /create client/i }))

    await waitFor(() =>
      expect(createMutateAsync).toHaveBeenCalledWith(
        expect.objectContaining({
          client_type: "m2m",
          config: expect.objectContaining({
            grant_types: ["client_credentials"],
            response_types: [],
            token_endpoint_auth_method: "client_secret_basic",
            pkce_required: false,
            allowed_scopes: ["api:read"],
          }),
        }),
      ),
    )
  })

  // ── One-time secret and the URI write (UIX-003) ─────────────────────────
  async function fillAndCreate() {
    await u().type(screen.getByLabelText(/^name/i), "my-client")
    await u().type(screen.getByLabelText(/^display name/i), "My Client App")
    await u().type(screen.getByPlaceholderText("https://your-app.com/callback"), "https://app.example.com/cb")
    await u().click(screen.getByRole("button", { name: /create client/i }))
  }

  it("saves every URI in one replace write after create", async () => {
    createMutateAsync.mockResolvedValueOnce({ client: { client_id: "c9" } })
    replaceUrisMutateAsync.mockResolvedValueOnce({ uris: [] })
    renderWithProviders(<ClientAddOrUpdateForm />)
    await fillAndCreate()

    await waitFor(() => expect(replaceUrisMutateAsync).toHaveBeenCalledTimes(1))
    expect(replaceUrisMutateAsync).toHaveBeenCalledWith({
      clientId: "c9",
      data: expect.objectContaining({ redirect_uri: ["https://app.example.com/cb"] }),
    })
    expect(navigateMock).toHaveBeenCalledWith("/clients")
  })

  it("keeps the one-time secret on screen when the URI write fails", async () => {
    createMutateAsync.mockResolvedValueOnce({
      client: { client_id: "c9" },
      credentials: { oauth_client_id: "cid-9", client_secret: "s3cret-once" },
    })
    replaceUrisMutateAsync.mockRejectedValueOnce(new Error("redirect URI must be https"))
    renderWithProviders(<ClientAddOrUpdateForm />)
    await fillAndCreate()

    expect(await screen.findByText("Client credentials")).toBeInTheDocument()
    expect(screen.getAllByText(/s3cret-once/).length).toBeGreaterThan(0)
    expect(await screen.findByText(/its URIs were not saved: redirect URI must be https/)).toBeInTheDocument()
    expect(navigateMock).not.toHaveBeenCalled()

    await u().click(screen.getByRole("button", { name: /i have stored these credentials/i }))
    expect(createResetMock).toHaveBeenCalled()
    expect(navigateMock).toHaveBeenCalledWith("/clients")
  })

  it("never resubmits a create: a URI failure without a secret goes to the new client's edit page", async () => {
    createMutateAsync.mockResolvedValueOnce({ client: { client_id: "c9" } })
    replaceUrisMutateAsync.mockRejectedValueOnce(new Error("redirect URI must be https"))
    renderWithProviders(<ClientAddOrUpdateForm />)
    await fillAndCreate()

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith("/clients/c9/edit"))
    expect(showErrorMock).toHaveBeenCalledWith("Client created, but its URIs were not saved: redirect URI must be https")
  })

  // ── Unsaved-changes guard ────────────────────────────────────────────────
  it("cancel with a pristine form navigates immediately", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().click(screen.getByRole("button", { name: "Cancel" }))
    expect(navigateMock).toHaveBeenCalledWith("/clients")
    expect(screen.queryByText("Discard changes?")).not.toBeInTheDocument()
  })

  it("cancel with unsaved changes prompts before discarding", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().type(screen.getByLabelText(/^name/i), "dirty")
    await u().click(screen.getByRole("button", { name: "Cancel" }))

    expect(await screen.findByText("Discard changes?")).toBeInTheDocument()
    expect(navigateMock).not.toHaveBeenCalled()

    await u().click(screen.getByRole("button", { name: "Discard changes" }))
    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith("/clients"))
  })

  it("cancel after toggling a non-RHF control prompts before discarding", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().click(screen.getByRole("switch", { name: /require consent/i }))
    await u().click(screen.getByRole("button", { name: "Cancel" }))

    expect(await screen.findByText("Discard changes?")).toBeInTheDocument()
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it("cancel after editing metadata prompts before discarding", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().click(screen.getByRole("button", { name: /add field/i }))
    await u().click(screen.getByRole("button", { name: "Cancel" }))

    expect(await screen.findByText("Discard changes?")).toBeInTheDocument()
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it("keeps the discard prompt closed while staying on the form", async () => {
    renderWithProviders(<ClientAddOrUpdateForm />)
    await u().click(screen.getByRole("switch", { name: /require consent/i }))
    await u().click(screen.getByRole("button", { name: "Cancel" }))
    await u().click(await screen.findByRole("button", { name: "Keep editing" }))

    await waitFor(() =>
      expect(screen.queryByText("Discard changes?")).not.toBeInTheDocument(),
    )
    expect(navigateMock).not.toHaveBeenCalled()
  })

  // ── Edit mode ────────────────────────────────────────────────────────────
  it("shows the loading skeleton while fetching the client to edit", () => {
    setEditMode()
    useClientMock.mockReturnValue({ data: undefined, isLoading: true })
    const { container } = renderWithProviders(<ClientAddOrUpdateForm />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
  })

  it("shows the not-found state when the client doesn't exist", () => {
    setEditMode()
    useClientMock.mockReturnValue({ data: undefined, isLoading: false })
    renderWithProviders(<ClientAddOrUpdateForm />)
    expect(screen.getByText("Client not found")).toBeInTheDocument()
  })

  it("pre-fills the form and submits an update", async () => {
    setEditMode()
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
    renderWithProviders(<ClientAddOrUpdateForm />)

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
    setEditMode()
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    useClientConfigMock.mockReturnValue({
      data: { custom: { cognito_region: "us-east-1" } },
    })
    renderWithProviders(<ClientAddOrUpdateForm />)

    expect(await screen.findByDisplayValue("cognito_region")).toBeInTheDocument()
    expect(screen.getByDisplayValue("us-east-1")).toBeInTheDocument()
  })

  it("disables submit and shows the system badge and warning for system clients", () => {
    setEditMode()
    useClientMock.mockReturnValue({ data: makeClient({ is_system: true }), isLoading: false })
    renderWithProviders(<ClientAddOrUpdateForm />)
    expect(screen.getByText("System")).toBeInTheDocument()
    expect(screen.getByText(/this is a system client/i)).toBeInTheDocument()
    expect(screen.getByRole("button", { name: /update client/i })).toBeDisabled()
  })

  it("honours location.state for the back destination", async () => {
    setEditMode()
    useClientMock.mockReturnValue({ data: makeClient(), isLoading: false })
    vi.mocked(useLocation).mockReturnValue({
      state: { from: "/clients/c1", backLabel: "Back to Client Details" },
    } as unknown as ReturnType<typeof useLocation>)
    renderWithProviders(<ClientAddOrUpdateForm />)

    await u().click(screen.getByRole("button", { name: /back to client details/i }))
    expect(navigateMock).toHaveBeenCalledWith("/clients/c1")
  })
})
