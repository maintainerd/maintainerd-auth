import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { WebhookActions } from "./WebhookActions"
import type { Webhook } from "@/services/api/webhooks/types"

vi.mock("@/hooks/useWebhooks", () => ({
  useUpdateWebhookStatus: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useDeleteWebhook: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

const webhook = { webhook_endpoint_id: "w1", url: "https://hooks.example.com/x", status: "active" } as Webhook

const open = async () => {
  await userEvent.setup({ pointerEventsCheck: 0 }).click(screen.getByRole("button", { name: /open menu|actions/i }))
}

beforeEach(() => vi.clearAllMocks())

describe("WebhookActions", () => {
  it("offers every action with full permissions", async () => {
    renderWithProviders(<WebhookActions webhook={webhook} />)
    await open()
    expect(await screen.findAllByRole("menuitem")).toHaveLength(4)
  })

  it("offers an inactive webhook's Activate", async () => {
    renderWithProviders(<WebhookActions webhook={{ ...webhook, status: "inactive" }} />)
    await open()
    expect(await screen.findByRole("menuitem", { name: /^activate/i })).toBeInTheDocument()
  })

  it("offers View only to a read-only role (UIX-290)", async () => {
    renderWithProviders(<WebhookActions webhook={webhook} />, { session: { permissions: ["webhook-endpoint:read"] } })
    await open()
    expect(await screen.findAllByRole("menuitem")).toHaveLength(1)
  })

  it("withholds Delete from a role that may only update", async () => {
    renderWithProviders(<WebhookActions webhook={webhook} />, { session: { permissions: ["webhook-endpoint:update"] } })
    await open()
    expect(await screen.findByRole("menuitem", { name: /edit/i })).toBeInTheDocument()
    expect(screen.queryByRole("menuitem", { name: /delete/i })).not.toBeInTheDocument()
  })
})
