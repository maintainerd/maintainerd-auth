import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import DashboardPage from "./DashboardPage"

const { countMock, summaryMock } = vi.hoisted(() => ({ countMock: vi.fn(), summaryMock: vi.fn() }))

vi.mock("@/hooks/useDashboard", () => ({
  useDashboardSummary: (enabled?: boolean) => summaryMock(enabled) ?? ({
    data: {
      users: { total: 3, active: 2, pending: 1 },
      clients: { total: 1, active: 1 },
      recent_logins_24h: 5,
      failed_logins_24h: 2,
    },
    isLoading: false,
    isError: false,
  }),
}))
vi.mock("@/hooks/useAuthEvents", () => ({
  useAuthEventCount: (eventType: string) => countMock(eventType),
}))
vi.mock("@/hooks/useMfaStatus", () => ({ useMfaStatus: () => ({ isLoading: true }) }))
vi.mock("./components/RecentActivityCard", () => ({ RecentActivityCard: () => <div>recent activity feed</div> }))

// D6: the auth-event count endpoint feeds the failed sign-in tile.
describe("DashboardPage lockout count", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    summaryMock.mockReturnValue(undefined)
  })

  it("shows the lockouts to date beside the 24h failures", () => {
    countMock.mockReturnValue({ data: 4 })
    renderWithProviders(<DashboardPage />, { session: { permissions: ["tenant:read", "auth_event:read"] } })
    expect(countMock).toHaveBeenCalledWith("authn_login_lock")
    expect(screen.getByText("4 account lockouts to date")).toBeInTheDocument()
  })

  it("does not ask for the count without auth_event:read", () => {
    countMock.mockReturnValue({ data: undefined })
    renderWithProviders(<DashboardPage />, { session: { permissions: ["tenant:read"] } })
    expect(countMock).toHaveBeenCalledWith("")
    expect(screen.getByText("Watch for brute-force activity")).toBeInTheDocument()
  })
})

// UIX-258: the tiles need tenant:read and the feed needs auth_event:read; a role
// without them is not shown error states for data it was never meant to see.
describe("DashboardPage permissions", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    summaryMock.mockReturnValue(undefined)
    countMock.mockReturnValue({ data: undefined })
  })

  it("shows the tiles and the feed to a role that can read both", () => {
    renderWithProviders(<DashboardPage />, { session: { permissions: ["tenant:read", "auth_event:read"] } })
    expect(summaryMock).toHaveBeenCalledWith(true)
    expect(screen.getByText("Sign-ins (24h)")).toBeInTheDocument()
    expect(screen.getByText("recent activity feed")).toBeInTheDocument()
  })

  it("hides the tiles without tenant:read and does not ask for the summary", () => {
    summaryMock.mockReturnValue({ data: undefined, isLoading: false, isError: true })
    renderWithProviders(<DashboardPage />, { session: { permissions: ["user:read"] } })
    expect(summaryMock).toHaveBeenCalledWith(false)
    expect(screen.queryByText("Unavailable")).not.toBeInTheDocument()
    expect(screen.queryByText("Sign-ins (24h)")).not.toBeInTheDocument()
  })

  it("links only to pages the role can open (UIX-337)", () => {
    renderWithProviders(<DashboardPage />, { session: { permissions: ["user:read"] } })
    expect(screen.getByText("Users & Roles")).toBeInTheDocument()
    for (const name of ["Security Policies", "Services & APIs", "Identity Providers", "Password Policy", "Create OAuth Client"]) {
      expect(screen.queryByText(name)).not.toBeInTheDocument()
    }
  })

  it("hides the recent activity card without auth_event:read", () => {
    renderWithProviders(<DashboardPage />, { session: { permissions: ["tenant:read"] } })
    expect(screen.queryByText("recent activity feed")).not.toBeInTheDocument()
  })

  it("offers no button without a destination (UIX-255)", () => {
    renderWithProviders(<DashboardPage />, { session: { permissions: ["tenant:read"] } })
    expect(screen.queryByRole("button", { name: /view documentation/i })).not.toBeInTheDocument()
  })
})
