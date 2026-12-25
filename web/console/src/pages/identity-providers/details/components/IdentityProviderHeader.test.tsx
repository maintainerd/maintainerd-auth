import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { IdentityProviderHeader } from "./IdentityProviderHeader"
import type { IdentityProviderDetail } from "@/services/api/identity-providers/types"

const { updateStatusMutateAsync, showSuccessMock } = vi.hoisted(() => ({
  updateStatusMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
}))

vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => ({
  ...(await importOriginal()),
  useNavigate: () => vi.fn(),
}))

vi.mock("@/hooks/useIdentityProviders", () => ({
  useUpdateIdentityProviderStatus: () => ({ mutateAsync: updateStatusMutateAsync, isPending: false }),
  useDeleteIdentityProvider: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: vi.fn() }),
}))

const provider = {
  identity_provider_id: "idp1",
  name: "okta",
  display_name: "Okta",
  provider: "okta",
  status: "inactive",
  is_default: false,
  is_system: false,
  created_at: "2024-01-01T00:00:00Z",
  updated_at: "2024-01-01T00:00:00Z",
} as unknown as IdentityProviderDetail

describe("IdentityProviderHeader", () => {
  beforeEach(() => vi.clearAllMocks())

  it("activates with confirmation and toasts the localized status", async () => {
    updateStatusMutateAsync.mockResolvedValueOnce(undefined)
    const u = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<IdentityProviderHeader provider={provider} providerId="idp1" />)
    await u.click(screen.getByRole("button", { name: /open actions/i }))
    await u.click(await screen.findByRole("menuitem", { name: /Activate/ }))
    await u.click(await screen.findByRole("button", { name: /Activate/ }))
    await waitFor(() => expect(showSuccessMock).toHaveBeenCalledWith("Identity provider status updated to Active"))
  })
})

describe("IdentityProviderHeader gating (UIX-298)", () => {
  it("offers no Edit and no actions menu to a role that holds idp:read", () => {
    renderWithProviders(<IdentityProviderHeader provider={provider} providerId="idp1" />, { session: { permissions: ["idp:read"] } })
    expect(screen.queryByRole("button", { name: /edit/i })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open actions/i })).not.toBeInTheDocument()
  })

  it("offers Edit and the menu with idp:update", () => {
    renderWithProviders(<IdentityProviderHeader provider={provider} providerId="idp1" />, { session: { permissions: ["idp:update"] } })
    expect(screen.getByRole("button", { name: /edit/i })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: /open actions/i })).toBeInTheDocument()
  })
})
