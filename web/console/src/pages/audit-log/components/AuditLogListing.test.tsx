import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { AuditLogListing } from "./AuditLogListing"
import type { ServerListResult } from "@/components/data-table"
import type { AuditLogEntry } from "@/services/api/audit-log/types"

const { navigateMock, useAuditLogListMock, useResourceTypesMock } = vi.hoisted(() => ({
  navigateMock: vi.fn(),
  useAuditLogListMock: vi.fn(),
  useResourceTypesMock: vi.fn(),
}))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return { ...actual, useNavigate: () => navigateMock }
})

vi.mock("@/hooks/useAuditLog", () => ({
  useAuditLogList: (...args: unknown[]) => useAuditLogListMock(...args),
  useAuditLogResourceTypes: () => useResourceTypesMock(),
}))

function makeAuditEntry(overrides: Partial<AuditLogEntry> = {}): AuditLogEntry {
  return {
    uuid: "audit-1",
    action: "user.updated",
    resource_type: "user",
    resource_id: "resource-123456789",
    changes: { status: "active" },
    ip_address: "127.0.0.1",
    actor_user_name: "John Doe",
    actor_client_name: null,
    outcome: "success",
    created_at: "2026-07-24T10:00:00Z",
    ...overrides,
  }
}

interface UseAuditLogReturn {
  data?: ServerListResult<AuditLogEntry>
  isLoading: boolean
  error: Error | null
}

function setAuditLog(value: Partial<UseAuditLogReturn>) {
  useAuditLogListMock.mockReturnValue({
    data: { rows: [], total: 0 },
    isLoading: false,
    error: null,
    ...value,
  })
}

const user = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("AuditLogListing", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    setAuditLog({})
    useResourceTypesMock.mockReturnValue({ data: ["role", "route", "profile"] })
  })

  it("renders audit entries with the shared listing pattern and opens an entry beside the list on row click", async () => {
    setAuditLog({ data: { rows: [makeAuditEntry({ uuid: "audit-9" })], total: 1 } })
    const u = user()

    renderWithProviders(<AuditLogListing tableInCard />)

    expect(screen.getByPlaceholderText(/search audit entries/i)).toBeInTheDocument()
    expect(screen.getByText("user.updated")).toBeInTheDocument()
    expect(screen.getByText("John Doe")).toBeInTheDocument()

    await u.click(screen.getByText("user.updated"))
    const panel = await screen.findByRole("dialog")
    expect(within(panel).getByText(/John Doe/)).toBeInTheDocument()
    expect(within(panel).getByRole("link")).toHaveAttribute("href", "/audit-log/audit-9")
  })

  it("passes filters and search params through the server listing hook", async () => {
    setAuditLog({ data: { rows: [makeAuditEntry()], total: 1 } })
    const u = user()

    renderWithProviders(<AuditLogListing />)

    await u.type(screen.getByPlaceholderText(/search audit entries/i), "role")
    await u.click(screen.getByRole("button", { name: /filters/i }))
    await u.click(await screen.findByRole("checkbox", { name: "failure" }))

    await waitFor(() =>
      expect(useAuditLogListMock).toHaveBeenCalledWith(
        expect.objectContaining({
          search: "role",
          outcome: "failure",
        }),
      ),
    )
  })

  // UIX-275: the server ANDs per-field filters, so the term goes out once as `search`.
  it("sends the typed term as one `search` parameter, not as resource_type and action", async () => {
    renderWithProviders(<AuditLogListing />)
    await user().type(screen.getByPlaceholderText(/search audit entries/i), "role")
    await waitFor(() => expect(useAuditLogListMock).toHaveBeenLastCalledWith(expect.objectContaining({ search: "role" })))
    const params = useAuditLogListMock.mock.calls.at(-1)?.[0] as Record<string, unknown>
    expect(params).not.toHaveProperty("action")
    expect(params).not.toHaveProperty("resource_type")
  })

  // UIX-274: the Resource filter offers what the server says the log holds.
  it("offers the resource types the server provides in the Resource filter", async () => {
    renderWithProviders(<AuditLogListing />)
    await user().click(screen.getByRole("button", { name: /filters/i }))
    for (const type of ["role", "route", "profile"]) {
      expect(await screen.findByRole("checkbox", { name: type })).toBeInTheDocument()
    }
    expect(screen.queryByRole("checkbox", { name: "identity_provider" })).not.toBeInTheDocument()
  })

  it("offers no resource type while the server list has not loaded", async () => {
    useResourceTypesMock.mockReturnValue({ data: undefined })
    renderWithProviders(<AuditLogListing />)
    await user().click(screen.getByRole("button", { name: /filters/i }))
    expect(await screen.findByRole("checkbox", { name: "failure" })).toBeInTheDocument()
    expect(screen.queryByRole("checkbox", { name: "role" })).not.toBeInTheDocument()
  })
})
