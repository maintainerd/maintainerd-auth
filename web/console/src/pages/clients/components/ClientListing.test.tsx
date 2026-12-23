import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { ClientListing } from "./ClientListing"
import type { Client } from "@/services/api/clients/types"

const { useClientsListMock, navigateMock } = vi.hoisted(() => ({
  useClientsListMock: vi.fn(),
  navigateMock: vi.fn(),
}))

vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => {
  const actual = await importOriginal()
  return {
    ...actual,
    useParams: () => ({}),
    useNavigate: () => navigateMock,
  }
})

vi.mock("@/hooks/useClients", () => ({
  useClientsList: (...args: unknown[]) => useClientsListMock(...args),
  useDeleteClient: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useUpdateClientStatus: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: vi.fn(), showError: vi.fn() }),
}))

function makeClient(overrides: Partial<Client> = {}): Client {
  return {
    client_id: "c1",
    name: "console",
    display_name: "Console",
    client_type: "spa",
    status: "active",
    is_default: false,
    is_system: false,
    allow_registration: true,
    allow_magic_link: false,
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  }
}

function setClients(overrides: Record<string, unknown> = {}) {
  useClientsListMock.mockReturnValue({
    data: { rows: [], total: 0 },
    isLoading: false,
    error: null,
    ...overrides,
  })
}

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("ClientListing", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setClients()
  })

  // UIX-237 / UIX-232: the server ANDs per-field filters, so a term sent as name
  // AND description AND ... finds nothing. One `search` parameter matches any column.
  it("sends the typed term as one `search` parameter, not as every field filter", async () => {
    renderWithProviders(<ClientListing />)
    await u().type(screen.getByPlaceholderText(/search clients/i), "billing{Enter}")
    await waitFor(() => expect(useClientsListMock).toHaveBeenLastCalledWith(expect.objectContaining({ search: "billing" })))
    const params = useClientsListMock.mock.calls.at(-1)?.[0] as Record<string, unknown>
    for (const field of ["name", "display_name", "description", "version", "identifier"]) {
      expect(params).not.toHaveProperty(field)
    }
  })

  it("renders the loading state", () => {
    setClients({ isLoading: true })
    const { container } = renderWithProviders(<ClientListing />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
  })

  it("renders rows and navigates on row click", async () => {
    setClients({ data: { rows: [makeClient({ client_id: "c9", display_name: "Storefront" })], total: 1 } })
    renderWithProviders(<ClientListing />)
    const cell = screen.getByText("Storefront")
    await u().click(cell)
    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith("/clients/c9"))
  })

  it("clicking New Client navigates to the create route", async () => {
    renderWithProviders(<ClientListing />)
    const buttons = screen.getAllByRole("button", { name: /new client/i })
    await u().click(buttons[0])
    expect(navigateMock).toHaveBeenCalledWith("/clients/create")
  })

  // UIX-021: self-registered (RFC 7591) clients are marked in the list.
  it("marks a dynamically registered client", () => {
    setClients({ data: { rows: [makeClient({ client_id: "c1", display_name: "Self App", registered_via: "dcr" }), makeClient({ client_id: "c2", display_name: "Admin App" })], total: 2 } })
    renderWithProviders(<ClientListing />)
    expect(screen.getAllByText("Self-registered")).toHaveLength(1)
  })
})
