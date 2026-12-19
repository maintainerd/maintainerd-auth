import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { ConnectProviderDialog } from "./ConnectProviderDialog"

const { useProvidersMock, connectMutateAsync, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  useProvidersMock: vi.fn(),
  connectMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useIdentityProviders", () => ({
  useIdentityProviders: (...args: unknown[]) => useProvidersMock(...args),
}))

vi.mock("@/hooks/useClients", () => ({
  useAddClientIdentityProvider: () => ({ mutateAsync: connectMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

const props = { open: true, onOpenChange: vi.fn(), clientId: "c1", clientName: "console", existingProviderIds: [] as string[] }

describe("ConnectProviderDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useProvidersMock.mockReturnValue({
      data: {
        rows: [{ identity_provider_id: "idp1", name: "google", display_name: "Google", provider: "google", provider_type: "social", status: "active" }],
        total: 1,
      },
      isLoading: false,
    })
  })

  it("connects the selected provider and closes", async () => {
    connectMutateAsync.mockResolvedValue(undefined)
    const onOpenChange = vi.fn()
    renderWithProviders(<ConnectProviderDialog {...props} onOpenChange={onOpenChange} />)
    await u().click(screen.getByRole("checkbox"))
    await u().click(screen.getByRole("button", { name: /connect/i }))
    expect(connectMutateAsync).toHaveBeenCalledWith({
      clientId: "c1",
      data: expect.objectContaining({ identity_provider_id: "idp1", is_default: true, enabled: true }),
    })
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it("sends one request when Connect is double-clicked in flight (UIX-226)", async () => {
    connectMutateAsync.mockImplementation(() => new Promise(() => {}))
    renderWithProviders(<ConnectProviderDialog {...props} />)
    await u().click(screen.getByRole("checkbox"))
    await u().dblClick(screen.getByRole("button", { name: /connect/i }))
    expect(connectMutateAsync).toHaveBeenCalledTimes(1)
  })
})
