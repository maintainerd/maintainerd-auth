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

vi.mock("@/hooks/useWebhooks", () => ({
  useWebhookDeliveries: () => ({
    data: [{
      delivery_history_id: "d1", event_id: "ev1", event_type: "user_created", final_status: "dead_letter",
      response_status: 500, response_summary: "no", attempt_count: 2, is_replay: false, created_at: "2026-12-01T10:00:00Z",
    }],
    isLoading: false, isError: false, isFetching: false, refetch: vi.fn(),
  }),
  useReplayWebhookDelivery: (...args: unknown[]) => { replayHook(...args); return { mutateAsync: replayMutateAsync } },
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showSuccess: showSuccessMock, showError: showErrorMock }) }))

beforeEach(() => vi.clearAllMocks())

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
