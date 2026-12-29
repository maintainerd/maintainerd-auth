import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, describe, expect, it, vi } from "vitest"
import { renderWithProviders } from "@/test/utils"
import { WebhookHealth } from "./WebhookHealth"

const deliveries = vi.hoisted(() => ({ data: undefined as unknown }))
vi.mock("@/hooks/useWebhooks", () => ({ useWebhookDeliveries: () => deliveries }))

const delivery = (minute: number, final_status = "success", response_status: number | null = 200) => ({
  delivery_history_id: `d${minute}`,
  created_at: `2026-12-01T10:${String(minute).padStart(2, "0")}:00Z`,
  final_status,
  response_status,
})
const show = (data?: unknown) => {
  deliveries.data = data
  const onShowDeliveries = vi.fn()
  return { ...renderWithProviders(<WebhookHealth webhookId="w1" onShowDeliveries={onShowDeliveries} />), onShowDeliveries }
}

describe("WebhookHealth", () => {
  beforeEach(() => vi.clearAllMocks())

  it("adds nothing while the deliveries are not there", () => {
    show()
    expect(screen.queryByRole("heading")).not.toBeInTheDocument()
  })

  it("says that nothing was sent yet, without a button to a list that is empty", () => {
    show([])
    expect(screen.getByRole("heading", { name: "Nothing sent yet" })).toBeInTheDocument()
    expect(screen.queryByRole("button")).not.toBeInTheDocument()
  })

  it("says that the only delivery arrived, and leads to the list", async () => {
    const { onShowDeliveries } = show([delivery(1)])
    expect(screen.getByRole("heading", { name: "The last delivery arrived" })).toBeInTheDocument()
    expect(screen.queryByText(/Oldest on the left/)).not.toBeInTheDocument()
    await userEvent.setup().click(screen.getByRole("button", { name: "See deliveries" }))
    expect(onShowDeliveries).toHaveBeenCalledTimes(1)
  })

  it("counts what did not arrive and names the newest answer, whatever the order of the list", () => {
    show([delivery(1, "failed", 404), delivery(3, "failed", 500), delivery(2)])
    expect(screen.getByRole("heading", { name: "1 of the last 3 deliveries arrived" })).toBeInTheDocument()
    expect(screen.getByText(/2 did not arrive\. The last answer was 500, on/)).toBeInTheDocument()
    expect(screen.getByText(/Oldest on the left/)).toBeInTheDocument()
  })

  it("names no answer when there was none", () => {
    show([delivery(1), delivery(2, "failed", null)])
    expect(screen.getByText(/1 did not arrive, the last one on/)).toBeInTheDocument()
  })

  it("looks at the last 24 only", () => {
    show([delivery(0, "failed"), ...Array.from({ length: 24 }, (_, i) => delivery(i + 1))])
    expect(screen.getByRole("heading", { name: "All of the last 24 deliveries arrived" })).toBeInTheDocument()
  })
})
