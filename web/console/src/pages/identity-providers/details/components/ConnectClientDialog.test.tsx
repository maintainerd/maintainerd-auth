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

  // UIX-324: until the results of a new search arrive, the list holds rows the
  // caller has just filtered out, and Select All would connect every one of them.
  it("offers Select All only when the rows answer the search in the box", async () => {
    const { rerender } = renderWithProviders(<ConnectClientDialog {...props} />)
    const selectAll = () => screen.getByRole("button", { name: "Select All" })
    expect(selectAll()).toBeEnabled()
    await u().type(screen.getByPlaceholderText("Search clients…"), "late")
    expect(selectAll()).toBeDisabled()

    useClientsMock.mockReturnValue({ data: { rows: [client("c1", "Storefront")], total: 1 }, isLoading: false, isPlaceholderData: true })
    await u().keyboard("{Enter}")
    rerender(<ConnectClientDialog {...props} />)
    expect(selectAll()).toBeDisabled()
  })

  // UIX-305: the term goes to the server, so client 101 and later are reachable.
  it("sends the search term to the server instead of filtering the first page", async () => {
    renderWithProviders(<ConnectClientDialog {...props} />)
    expect(useClientsMock).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 100, search: undefined }))
    await u().type(screen.getByPlaceholderText("Search clients…"), "late-client{Enter}")
    expect(useClientsMock).toHaveBeenLastCalledWith(expect.objectContaining({ search: "late-client" }))
  })

  it("connects a client that was past the first page once the search finds it", async () => {
    connectMutateAsync.mockResolvedValue(undefined)
    useClientsMock.mockImplementation((params: { search?: string }) => ({
      data: params.search
        ? { rows: [client("c101", "Client 101")], total: 1 }
        : { rows: [client("c1", "Storefront")], total: 101 },
      isLoading: false,
    }))
    renderWithProviders(<ConnectClientDialog {...props} />)
    await u().type(screen.getByPlaceholderText("Search clients…"), "101{Enter}")
    await u().click(await screen.findByRole("checkbox", { name: /client 101/i }))
    await u().click(screen.getByRole("button", { name: /connect/i }))
    expect(connectMutateAsync).toHaveBeenCalledWith(expect.objectContaining({ clientId: "c101" }))
  })

  it("says so when more clients match than the page lists", () => {
    useClientsMock.mockReturnValue({ data: { rows: [client("c1", "Storefront")], total: 140 }, isLoading: false })
    renderWithProviders(<ConnectClientDialog {...props} />)
    expect(screen.getByText("Showing the first 1 of 140 matches. Refine your search to narrow the list.")).toBeInTheDocument()
  })

  it("shows no hint when every match is listed, and drops the clients already connected", () => {
    renderWithProviders(<ConnectClientDialog {...props} existingClientIds={["c1"]} />)
    expect(screen.queryByText(/refine your search/i)).not.toBeInTheDocument()
    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument()
    expect(screen.getByText("All clients are already connected")).toBeInTheDocument()
  })

  it("says nothing matched while a search is active", async () => {
    useClientsMock.mockImplementation((params: { search?: string }) => ({
      data: { rows: params.search ? [] : [client("c1", "Storefront")], total: params.search ? 0 : 1 },
      isLoading: false,
    }))
    renderWithProviders(<ConnectClientDialog {...props} />)
    await u().type(screen.getByPlaceholderText("Search clients…"), "zzz{Enter}")
    expect(await screen.findByText("No clients found matching your search")).toBeInTheDocument()
  })
})
