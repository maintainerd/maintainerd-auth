import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { WebhookHeader } from "./WebhookHeader"
import type { Webhook } from "@/services/api/webhooks/types"

vi.mock("@/hooks/useWebhooks", () => ({
  useUpdateWebhookStatus: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useDeleteWebhook: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

const webhook = {
  webhook_endpoint_id: "w1", url: "https://hooks.example.com/x", status: "active", subscribe_all: true,
  max_retries: 3, timeout_seconds: 10, description: "", created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z",
} as Webhook

describe("WebhookHeader", () => {
  it("shows Edit and the menu with full permissions", async () => {
    renderWithProviders(<WebhookHeader webhook={webhook} webhookId="w1" />)
    expect(screen.getByRole("button", { name: /edit/i })).toBeInTheDocument()
    await userEvent.setup({ pointerEventsCheck: 0 }).click(screen.getByRole("button", { name: /open actions/i }))
    expect(await screen.findAllByRole("menuitem")).toHaveLength(2)
  })

  it("shows no write control to a read-only role (UIX-290)", () => {
    renderWithProviders(<WebhookHeader webhook={webhook} webhookId="w1" />, { session: { permissions: ["webhook-endpoint:read"] } })
    expect(screen.queryByRole("button", { name: /edit/i })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open actions/i })).not.toBeInTheDocument()
  })

  it("offers only status changes to a role that may update but not delete", async () => {
    renderWithProviders(<WebhookHeader webhook={webhook} webhookId="w1" />, { session: { permissions: ["webhook-endpoint:update"] } })
    await userEvent.setup({ pointerEventsCheck: 0 }).click(screen.getByRole("button", { name: /open actions/i }))
    expect(await screen.findAllByRole("menuitem")).toHaveLength(1)
    expect(screen.queryByRole("menuitem", { name: /delete/i })).not.toBeInTheDocument()
  })
})
