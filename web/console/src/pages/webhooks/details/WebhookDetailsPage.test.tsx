import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import WebhookDetailsPage from "./WebhookDetailsPage"

let status = "quarantined"
vi.mock("@/hooks/useWebhooks", async (original) => ({
  ...(await original<typeof import("@/hooks/useWebhooks")>()),
  useWebhook: () => ({
    data: { webhook_endpoint_id: "w1", url: "https://hooks.example.com/in", status, subscribe_all: true, max_retries: 3, timeout_seconds: 30, created_at: "2026-12-01T10:00:00Z", updated_at: "2026-12-01T10:00:00Z" },
    isLoading: false, isError: false, error: null,
  }),
}))

describe("WebhookDetailsPage", () => {
  it("says why a quarantined webhook is off and what to do", () => {
    renderWithProviders(<WebhookDetailsPage />)
    expect(screen.getByText("Switched off after too many failed deliveries")).toBeInTheDocument()
  })

  it("says nothing about it while the webhook works", () => {
    status = "active"
    renderWithProviders(<WebhookDetailsPage />)
    expect(screen.queryByText("Switched off after too many failed deliveries")).not.toBeInTheDocument()
  })
})
