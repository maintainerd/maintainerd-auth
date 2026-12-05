import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import { createTestStore, renderWithProviders } from "@/test/utils"
import DashboardPage from "./DashboardPage"

const { countMock } = vi.hoisted(() => ({ countMock: vi.fn() }))

vi.mock("@/hooks/useDashboard", () => ({
  useDashboardSummary: () => ({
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
vi.mock("./components/RecentActivityCard", () => ({ RecentActivityCard: () => null }))

// D6: the auth-event count endpoint feeds the failed sign-in tile.
describe("DashboardPage lockout count", () => {
  beforeEach(() => vi.clearAllMocks())

  it("shows the lockouts to date beside the 24h failures", () => {
    countMock.mockReturnValue({ data: 4 })
    renderWithProviders(<DashboardPage />, { store: createTestStore({ permissions: ["auth_event:read"] }) })
    expect(countMock).toHaveBeenCalledWith("authn_login_lock")
    expect(screen.getByText("4 account lockouts to date")).toBeInTheDocument()
  })

  it("does not ask for the count without auth_event:read", () => {
    countMock.mockReturnValue({ data: undefined })
    renderWithProviders(<DashboardPage />, { store: createTestStore({ permissions: [] }) })
    expect(countMock).toHaveBeenCalledWith("")
    expect(screen.getByText("Watch for brute-force activity")).toBeInTheDocument()
  })
})
