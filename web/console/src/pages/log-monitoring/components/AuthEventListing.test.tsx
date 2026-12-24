import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { AuthEventListing } from "./AuthEventListing"
import type { AuthEvent } from "@/services/api/auth-events/types"

const { useAuthEventsListMock, exportMock, showErrorMock, navigateMock } = vi.hoisted(() => ({
  useAuthEventsListMock: vi.fn(),
  exportMock: vi.fn(),
  showErrorMock: vi.fn(),
  navigateMock: vi.fn(),
}))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return { ...actual, useNavigate: () => navigateMock }
})

vi.mock("@/hooks/useAuthEvents", () => ({
  useAuthEventsList: (...args: unknown[]) => useAuthEventsListMock(...args),
  useExportAuthEvents: () => ({ mutateAsync: ({ format, filters }: { format: string; filters: unknown }) => exportMock(format, filters) }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: vi.fn(), showError: showErrorMock }),
}))

function makeEvent(overrides: Partial<AuthEvent> = {}): AuthEvent {
  return {
    auth_event_id: "e1",
    ip_address: "10.0.0.1",
    category: "AUTHN",
    event_type: "AUTHN_LOGIN",
    severity: "INFO",
    result: "success",
    created_at: "2026-07-24T10:00:00Z",
    ...overrides,
  }
}

const user = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("AuthEventListing", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useAuthEventsListMock.mockReturnValue({ data: { rows: [makeEvent()], total: 1 }, isLoading: false, error: null })
  })

  // UIX-275: the server ANDs per-field filters; one `search` matches type OR address.
  it("sends the typed term as one `search` parameter, not as event_type and ip_address", async () => {
    renderWithProviders(<AuthEventListing />)
    await user().type(screen.getByPlaceholderText(/search events/i), "10.0.0")
    await waitFor(() => expect(useAuthEventsListMock).toHaveBeenLastCalledWith(expect.objectContaining({ search: "10.0.0" })))
    const params = useAuthEventsListMock.mock.calls.at(-1)?.[0] as Record<string, unknown>
    expect(params).not.toHaveProperty("event_type")
    expect(params).not.toHaveProperty("ip_address")
  })

  // UIX-278: the server always lists newest first, so the default says so and no header sorts.
  it("requests newest first and offers no sort buttons on the column headers", () => {
    renderWithProviders(<AuthEventListing />)
    expect(useAuthEventsListMock).toHaveBeenCalledWith(expect.objectContaining({ sort_by: "created_at", sort_order: "desc" }))
    for (const name of ["Event", "Severity", "Result", "IP Address", "Timestamp"]) {
      expect(screen.getByText(name)).toBeInTheDocument()
      expect(screen.queryByRole("button", { name })).not.toBeInTheDocument()
    }
  })

  // UIX-279: the export goes through the API client with only the filters it accepts.
  describe("export", () => {
    const createObjectURL = vi.fn(() => "blob:export")
    const revokeObjectURL = vi.fn()

    beforeEach(() => {
      Object.assign(URL, { createObjectURL, revokeObjectURL })
      exportMock.mockResolvedValue(new Blob(["id\n"], { type: "text/csv" }))
    })

    it("downloads the CSV with the listing's filters and none of the console's own params", async () => {
      const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {})
      renderWithProviders(<AuthEventListing />, { route: "/monitoring?tab=logs&severity=WARN&search=10.0&sortBy=created_at&sortOrder=asc&page=2&limit=10" })
      await user().click(screen.getByRole("button", { name: /export/i }))
      await user().click(await screen.findByRole("menuitem", { name: "CSV" }))
      await waitFor(() => expect(exportMock).toHaveBeenCalledWith("csv", { severity: "WARN", search: "10.0" }))
      await waitFor(() => expect(click).toHaveBeenCalled())
      expect(createObjectURL).toHaveBeenCalled()
      expect(revokeObjectURL).toHaveBeenCalledWith("blob:export")
      click.mockRestore()
    })

    it("downloads JSON", async () => {
      const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {})
      renderWithProviders(<AuthEventListing />)
      await user().click(screen.getByRole("button", { name: /export/i }))
      await user().click(await screen.findByRole("menuitem", { name: "JSON" }))
      await waitFor(() => expect(exportMock).toHaveBeenCalledWith("json", {}))
      click.mockRestore()
    })

    it("reports a failed export", async () => {
      exportMock.mockRejectedValueOnce(new Error("boom"))
      renderWithProviders(<AuthEventListing />)
      await user().click(screen.getByRole("button", { name: /export/i }))
      await user().click(await screen.findByRole("menuitem", { name: "CSV" }))
      await waitFor(() => expect(showErrorMock).toHaveBeenCalled())
    })
  })
})
