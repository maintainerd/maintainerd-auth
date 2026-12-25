import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { ConnectClientDialog } from "./ConnectClientDialog"

const { useClientsMock, connectMutateAsync, showSuccessMock, showErrorMock } = vi.hoisted(() => ({
  useClientsMock: vi.fn(),
  connectMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useClients", () => ({
  useClients: (...args: unknown[]) => useClientsMock(...args),
  useAddClientIdentityProvider: () => ({ mutateAsync: connectMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

const client = (id: string, name: string) => ({
  client_id: id,
  name: id,
  display_name: name,
  client_type: "spa",
  domain: "app.example.com",
})

const props = { open: true, onOpenChange: vi.fn(), providerId: "p1", providerName: "Google", existingClientIds: [] as string[] }

describe("ConnectClientDialog", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useClientsMock.mockReturnValue({ data: { rows: [client("c1", "Storefront")], total: 1 }, isLoading: false })
  })

  it("connects the selected client and closes", async () => {
    connectMutateAsync.mockResolvedValue(undefined)
    const onOpenChange = vi.fn()
    renderWithProviders(<ConnectClientDialog {...props} onOpenChange={onOpenChange} />)
    await u().click(screen.getByRole("checkbox"))
    await u().click(screen.getByRole("button", { name: /connect/i }))
    expect(connectMutateAsync).toHaveBeenCalledWith({
      clientId: "c1",
      data: expect.objectContaining({ identity_provider_id: "p1", enabled: true }),
    })
    expect(showSuccessMock).toHaveBeenCalled()
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it("reports a failed connection and stays open", async () => {
    const failure = new Error("nope")
    connectMutateAsync.mockRejectedValue(failure)
    const onOpenChange = vi.fn()
    renderWithProviders(<ConnectClientDialog {...props} onOpenChange={onOpenChange} />)
    await u().click(screen.getByRole("checkbox"))
    await u().click(screen.getByRole("button", { name: /connect/i }))
    expect(showErrorMock).toHaveBeenCalledWith(failure)
    expect(onOpenChange).not.toHaveBeenCalledWith(false)
  })

  it("sends one request when Connect is double-clicked while in flight (UIX-296)", async () => {
    connectMutateAsync.mockImplementation(() => new Promise(() => {}))
    renderWithProviders(<ConnectClientDialog {...props} />)
    await u().click(screen.getByRole("checkbox"))
    await u().dblClick(screen.getByRole("button", { name: /connect/i }))
    expect(connectMutateAsync).toHaveBeenCalledTimes(1)
  })
})
