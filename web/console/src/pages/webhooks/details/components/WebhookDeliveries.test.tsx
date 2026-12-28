import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { WebhookDeliveries } from "./WebhookDeliveries"

const { replayMutateAsync, showSuccessMock, showErrorMock, replayHook } = vi.hoisted(() => ({
  replayMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
  showErrorMock: vi.fn(),
  replayHook: vi.fn(),
}))

const failed = {
  delivery_history_id: "d1", event_id: "ev1", event_type: "user_created", final_status: "dead_letter",
  response_status: 500 as number | null, response_summary: "no", attempt_count: 2, is_replay: false, created_at: "2026-12-01T10:00:00Z",
}
let rows = [failed]
vi.mock("@/hooks/useWebhooks", () => ({
  useWebhookDeliveries: () => ({
    data: rows,
    isLoading: false, isError: false, isFetching: false, refetch: vi.fn(),
  }),
  useReplayWebhookDelivery: (...args: unknown[]) => { replayHook(...args); return { mutateAsync: replayMutateAsync } },
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }) }))

beforeEach(() => { vi.clearAllMocks(); rows = [failed] })

describe("WebhookDeliveries replay", () => {
  it("replays the event through the hook scoped to this endpoint (UIX-292)", async () => {
    replayMutateAsync.mockResolvedValue({})
    renderWithProviders(<WebhookDeliveries webhookId="w1" />)
    await userEvent.setup({ pointerEventsCheck: 0 }).click(screen.getByRole("button", { name: "Replay" }))
    await waitFor(() => expect(replayMutateAsync).toHaveBeenCalledWith("ev1"))
    expect(replayHook).toHaveBeenCalledWith("w1")
    expect(showSuccessMock).toHaveBeenCalled()
  })

  it("surfaces a refusal as Replay failed, with no success toast", async () => {
    const refusal = new Error("Event not found")
    replayMutateAsync.mockRejectedValue(refusal)
    renderWithProviders(<WebhookDeliveries webhookId="w1" />)
    await userEvent.setup({ pointerEventsCheck: 0 }).click(screen.getByRole("button", { name: "Replay" }))
    await waitFor(() => expect(showErrorMock).toHaveBeenCalledWith(refusal, "Replay failed"))
    expect(showSuccessMock).not.toHaveBeenCalled()
  })
})

describe("WebhookDeliveries states", () => {
  it.each([
    [{ final_status: "success", response_status: 200, response_summary: "HTTP 200" }, "Delivered", "Response: 200"],
    [{ final_status: "pending", response_status: null, response_summary: "The receiver refused the connection" }, "Failed, will retry", "The receiver refused the connection"],
    [{ final_status: "pending", response_status: null, response_summary: "", attempt_count: 0 }, "Waiting", "No response"],
    [{}, "Failed", "no"],
  ])("says in words how the delivery stands (%#)", (row, state, detail) => {
    rows = [{ ...failed, ...row }]
    renderWithProviders(<WebhookDeliveries webhookId="w1" />)
    expect(screen.getByText(state)).toBeInTheDocument()
    expect(screen.getByText(detail)).toBeInTheDocument()
    expect(screen.queryByText("HTTP 200")).not.toBeInTheDocument()
  })
})
