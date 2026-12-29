import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import IdentityProviderEditForm from "./IdentityProviderEditForm"

const provider = vi.hoisted(() => ({
  identity_provider_id: "p1",
  name: "partner-sso",
  display_name: "Partner SSO",
  provider: "auth0",
  provider_type: "enterprise",
  identifier: "idp-1",
  status: "inactive",
  issuer: "https://partner.auth0.test",
  provider_client_id: "cid",
  allow_jit_provisioning: false,
  allow_registration: true,
  email_domains: ["partner.test"],
  config: { scopes: ["openid"] },
  is_system: false,
}))

const { updateMutateAsync, navigateMock, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  updateMutateAsync: vi.fn(),
  navigateMock: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => {
  const actual = await importOriginal()
  return {
    ...actual,
    useParams: () => ({ providerId: "p1" }),
    useNavigate: () => navigateMock,
    useLocation: () => ({ state: null }),
  }
})

vi.mock("@/hooks/useIdentityProviders", () => ({
  useIdentityProvider: () => ({ data: provider, isLoading: false }),
  useUpdateIdentityProvider: () => ({ mutateAsync: updateMutateAsync, isPending: false }),
  useTestIdentityProviderConnection: () => ({ mutate: vi.fn(), isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({
    showSuccess: showSuccessMock,
    showError: showErrorMock,
    parseError: (error: unknown) => ({
      message: error instanceof Error ? error.message : String(error),
      isConflict: (error as { status?: number }).status === 409,
    }),
  }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })
const save = () => u().click(screen.getByRole("button", { name: /update/i }))

describe("IdentityProviderEditForm", () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it("saves what is stored and leaves the secret out when none was typed", async () => {
    updateMutateAsync.mockResolvedValueOnce(undefined)
    renderWithProviders(<IdentityProviderEditForm />)
    await save()

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith("/providers/identity"))
    const { identityProviderId, data } = updateMutateAsync.mock.calls[0][0]
    expect(identityProviderId).toBe("p1")
    expect(data).toMatchObject({ name: "partner-sso", provider: "auth0", provider_type: "enterprise", issuer: "https://partner.auth0.test", provider_client_id: "cid", allow_jit_provisioning: false, email_domains: ["partner.test"], status: "inactive" })
    expect(data).not.toHaveProperty("provider_client_secret")
  })

  it("keeps focus on the Status and Provider selects after a keyboard choice (UIX-300)", async () => {
    const user = u()
    renderWithProviders(<IdentityProviderEditForm />)

    for (const name of [/status/i, /^provider/i]) {
      const trigger = screen.getByRole("combobox", { name })
      trigger.focus()
      await user.keyboard("{Enter}")
      await user.keyboard("{ArrowDown}")
      await user.keyboard("{Enter}")
      await waitFor(() => expect(screen.queryByRole("listbox")).not.toBeInTheDocument())
      expect(screen.getByRole("combobox", { name })).toHaveFocus()
    }
  })

  describe("a 409 lands on the field (UIX-303)", () => {
    const conflict = (message: string) => Object.assign(new Error(message), { status: 409 })

    it("marks Name for a duplicate name", async () => {
      const failure = conflict("partner-sso idp already exists")
      updateMutateAsync.mockRejectedValueOnce(failure)
      renderWithProviders(<IdentityProviderEditForm />)
      await save()

      expect(await screen.findByText("partner-sso idp already exists", { selector: "[role=alert]" })).toBeInTheDocument()
      expect(screen.getByLabelText(/^name/i)).toHaveAttribute("aria-invalid", "true")
      expect(showErrorMock).toHaveBeenCalledWith(failure)
    })

    it("marks Name even when the name contains a field keyword such as provider", async () => {
      updateMutateAsync.mockRejectedValueOnce(conflict("my-provider idp already exists"))
      renderWithProviders(<IdentityProviderEditForm />)
      await save()

      await waitFor(() => expect(screen.getByLabelText(/^name/i)).toHaveAttribute("aria-invalid", "true"))
      expect(screen.getByRole("combobox", { name: /^provider/i })).not.toHaveAttribute("aria-invalid", "true")
    })

    it("marks Issuer for a duplicate issuer", async () => {
      updateMutateAsync.mockRejectedValueOnce(conflict("another identity provider already uses this issuer"))
      renderWithProviders(<IdentityProviderEditForm />)
      await save()

      await waitFor(() => expect(screen.getByLabelText(/issuer/i)).toHaveAttribute("aria-invalid", "true"))
      expect(screen.getByLabelText(/^name/i)).not.toHaveAttribute("aria-invalid", "true")
    })
  })
})
