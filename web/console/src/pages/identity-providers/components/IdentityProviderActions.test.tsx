import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { IdentityProviderActions } from "./IdentityProviderActions"
import type { IdentityProvider } from "@/services/api/identity-providers/types"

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
  status: "inactive",
  is_default: false,
  is_system: false,
} as IdentityProvider

describe("IdentityProviderActions", () => {
  beforeEach(() => vi.clearAllMocks())

  it("activates with confirmation and toasts the localized status", async () => {
    updateStatusMutateAsync.mockResolvedValueOnce(undefined)
    const u = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<IdentityProviderActions provider={provider} />)
    await u.click(screen.getByRole("button", { name: /open menu/i }))
    await u.click(await screen.findByRole("menuitem", { name: /Activate/ }))
    await u.click(await screen.findByRole("button", { name: /Activate/ }))
    await waitFor(() => expect(showSuccessMock).toHaveBeenCalledWith("Identity provider status updated to Active"))
  })
})
