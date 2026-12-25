import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import IdentityProviderAddOrUpdateForm from "./IdentityProviderAddOrUpdateForm"

const { createMutateAsync, navigateMock, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  createMutateAsync: vi.fn(),
  navigateMock: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => {
  const actual = await importOriginal()
  return {
    ...actual,
    useParams: () => ({}),
    useNavigate: () => navigateMock,
    useLocation: () => ({ state: null }),
  }
})

vi.mock("@/hooks/useIdentityProviders", () => ({
  useIdentityProvider: () => ({ data: undefined, isLoading: false }),
  useCreateIdentityProvider: () => ({ mutateAsync: createMutateAsync, isPending: false }),
  useUpdateIdentityProvider: () => ({ mutateAsync: vi.fn(), isPending: false }),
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

describe("IdentityProviderAddOrUpdateForm", () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it("clears the form after a successful create so Back shows it empty (UIX-239)", async () => {
    createMutateAsync.mockResolvedValueOnce(undefined)
    const user = u()
    renderWithProviders(<IdentityProviderAddOrUpdateForm />)

    await user.type(screen.getByLabelText(/^name/i), "partner-sso")
    await user.type(screen.getByLabelText(/display name/i), "Partner SSO")
    // An inactive provider is not held to the connection fields, so the case
    // needs no issuer, client or secret.
    await user.click(screen.getByRole("combobox", { name: /status/i }))
    await user.click(await screen.findByRole("option", { name: /inactive/i }))
    await user.click(screen.getByRole("button", { name: /create/i }))

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith("/providers/identity"))
    expect(createMutateAsync).toHaveBeenCalled()
    expect(screen.getByLabelText(/^name/i)).toHaveValue("")
    expect(screen.getByLabelText(/display name/i)).toHaveValue("")
  })

  it("keeps focus on the Status and Provider selects after a keyboard choice (UIX-300)", async () => {
    const user = u()
    renderWithProviders(<IdentityProviderAddOrUpdateForm />)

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

    async function submitInactive(name: string) {
      const user = u()
      renderWithProviders(<IdentityProviderAddOrUpdateForm />)
      await user.type(screen.getByLabelText(/^name/i), name)
      await user.type(screen.getByLabelText(/display name/i), "Partner SSO")
      await user.click(screen.getByRole("combobox", { name: /status/i }))
      await user.click(await screen.findByRole("option", { name: /inactive/i }))
      await user.click(screen.getByRole("button", { name: /create/i }))
    }

    it("marks Name for a duplicate name", async () => {
      const failure = conflict("partner-sso idp already exists")
      createMutateAsync.mockRejectedValueOnce(failure)
      await submitInactive("partner-sso")

      expect(await screen.findByText("partner-sso idp already exists", { selector: "[role=alert]" })).toBeInTheDocument()
      expect(screen.getByLabelText(/^name/i)).toHaveAttribute("aria-invalid", "true")
      expect(showErrorMock).toHaveBeenCalledWith(failure)
    })

    it("marks Name even when the name contains a field keyword such as provider", async () => {
      createMutateAsync.mockRejectedValueOnce(conflict("my-provider idp already exists"))
      await submitInactive("my-provider")

      await waitFor(() => expect(screen.getByLabelText(/^name/i)).toHaveAttribute("aria-invalid", "true"))
      expect(screen.getByRole("combobox", { name: /^provider/i })).not.toHaveAttribute("aria-invalid", "true")
    })

    it("marks Issuer for a duplicate issuer", async () => {
      createMutateAsync.mockRejectedValueOnce(conflict("another identity provider already uses this issuer"))
      await submitInactive("partner-sso")

      await waitFor(() => expect(screen.getByLabelText(/issuer/i)).toHaveAttribute("aria-invalid", "true"))
      expect(screen.getByLabelText(/^name/i)).not.toHaveAttribute("aria-invalid", "true")
    })
  })
})
