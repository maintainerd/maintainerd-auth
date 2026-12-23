import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { PolicyHistoryTab } from "./PolicyHistoryTab"
import type { PolicyVersionHistory } from "@/services/api/policies/types"

const { usePolicyHistoryMock, fetchPolicyHistoryVersionMock } = vi.hoisted(() => ({
  usePolicyHistoryMock: vi.fn(),
  fetchPolicyHistoryVersionMock: vi.fn(),
}))

vi.mock("@/hooks/usePolicies", async (importOriginal: () => Promise<typeof import("@/hooks/usePolicies")>) => ({
  ...(await importOriginal()),
  usePolicyHistory: (...args: unknown[]) => usePolicyHistoryMock(...args),
}))

// The list endpoint returns metadata only; the document lives on the
// per-version endpoint. The dialog used to print the list row's `document`,
// which does not exist there — so it always rendered the string "undefined".
vi.mock("@/services/api/policies", () => ({
  fetchPolicyHistoryVersion: (...args: unknown[]) => fetchPolicyHistoryVersionMock(...args),
}))

const DOCUMENT = {
  version: "2012-10-17",
  statement: [{ effect: "allow", action: ["users:read"], resource: ["*"] }],
}

// A LIST row: deliberately carries no `document`, matching the backend.
function makeVersion(overrides: Partial<PolicyVersionHistory> = {}): PolicyVersionHistory {
  return {
    version_number: 2,
    snapshot_at: "2024-03-01T10:00:00Z",
    changed_by_user_id: "u1",
    ...overrides,
  } as PolicyVersionHistory
}

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("PolicyHistoryTab", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    usePolicyHistoryMock.mockReturnValue({ data: undefined, isLoading: false, isError: false })
    fetchPolicyHistoryVersionMock.mockResolvedValue({ ...makeVersion(), document: DOCUMENT })
  })

  it("renders loading", () => {
    usePolicyHistoryMock.mockReturnValue({ data: undefined, isLoading: true, isError: false })
    const { container } = renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
  })

  it("renders error", () => {
    usePolicyHistoryMock.mockReturnValue({ data: undefined, isLoading: false, isError: true })
    renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    expect(screen.getByText("Failed to load history")).toBeInTheDocument()
  })

  it("renders empty", () => {
    usePolicyHistoryMock.mockReturnValue({ data: { rows: [] }, isLoading: false, isError: false })
    renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    expect(screen.getByText("No history")).toBeInTheDocument()
  })

  it("renders version rows with the change author", () => {
    usePolicyHistoryMock.mockReturnValue({
      data: { rows: [makeVersion()] },
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    expect(screen.getByText("Version 2")).toBeInTheDocument()
    expect(screen.getByText(/— by u1/)).toBeInTheDocument()
  })

  // UIX-240: the edit form collects a reason and promises it is recorded in the history.
  it("shows each row's change reason, and no reason line when none was given", () => {
    usePolicyHistoryMock.mockReturnValue({
      data: {
        rows: [
          makeVersion({ version_number: 2, change_reason: "moved to role reads" }),
          makeVersion({ version_number: 1 }),
        ],
      },
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    expect(screen.getByText("moved to role reads")).toBeInTheDocument()
    expect(screen.getAllByText(/Reason:/)).toHaveLength(1)
  })

  it("shows the change reason in the version dialog", async () => {
    usePolicyHistoryMock.mockReturnValue({
      data: { rows: [makeVersion({ change_reason: "moved to role reads" })] },
      isLoading: false,
      isError: false,
    })
    fetchPolicyHistoryVersionMock.mockResolvedValue({
      ...makeVersion({ change_reason: "moved to role reads" }),
      document: DOCUMENT,
    })
    renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    await u().click(screen.getByRole("button", { name: /view/i }))
    const dialog = await screen.findByRole("dialog")
    await waitFor(() => expect(within(dialog).getByText("moved to role reads")).toBeInTheDocument())
  })

  it("fetches the selected version and shows its document JSON", async () => {
    usePolicyHistoryMock.mockReturnValue({
      data: { rows: [makeVersion()] },
      isLoading: false,
      isError: false,
    })
    renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    await u().click(screen.getByRole("button", { name: /view/i }))

    const dialog = await screen.findByRole("dialog")
    expect(dialog).toHaveTextContent("Version 2")
    // The document must come from the per-version fetch, not the list row.
    expect(fetchPolicyHistoryVersionMock).toHaveBeenCalledWith("p1", 2)
    await waitFor(() => expect(dialog).toHaveTextContent("users:read"))
  })

  it("shows the form skeleton, announced, while the version loads (UIX-111)", async () => {
    usePolicyHistoryMock.mockReturnValue({
      data: { rows: [makeVersion()] },
      isLoading: false,
      isError: false,
    })
    fetchPolicyHistoryVersionMock.mockReturnValue(new Promise(() => {}))
    renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    await u().click(screen.getByRole("button", { name: /view/i }))

    const dialog = await screen.findByRole("dialog")
    const status = within(dialog).getByRole("status")
    expect(status).toHaveTextContent("Loading version…")
    expect(status.querySelector("[data-slot=form-skeleton]")).toBeTruthy()
  })

  it("surfaces a failure to load the selected version", async () => {
    usePolicyHistoryMock.mockReturnValue({
      data: { rows: [makeVersion()] },
      isLoading: false,
      isError: false,
    })
    fetchPolicyHistoryVersionMock.mockRejectedValue(new Error("boom"))
    renderWithProviders(<PolicyHistoryTab policyId="p1" />)
    await u().click(screen.getByRole("button", { name: /view/i }))

    const dialog = await screen.findByRole("dialog")
    await waitFor(() => expect(dialog).toHaveTextContent("Failed to load this version."))
  })
})
