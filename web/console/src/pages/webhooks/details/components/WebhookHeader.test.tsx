import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { WebhookHeader } from "./WebhookHeader"
import type { Webhook } from "@/services/api/webhooks/types"

const { statusMutate, deleteMutate, navigateMock, showError, showSuccess } = vi.hoisted(() => ({
  statusMutate: vi.fn(), deleteMutate: vi.fn(), navigateMock: vi.fn(), showError: vi.fn(), showSuccess: vi.fn(),
}))
vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => ({
  ...(await importOriginal()),
  useNavigate: () => navigateMock,
}))
vi.mock("@/hooks/useWebhooks", () => ({
  useUpdateWebhookStatus: () => ({ mutateAsync: statusMutate, isPending: false }),
  useDeleteWebhook: () => ({ mutateAsync: deleteMutate, isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showError, showSuccess }) }))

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

  describe("actions", () => {
    beforeEach(() => {
      vi.clearAllMocks()
      statusMutate.mockResolvedValue(undefined)
      deleteMutate.mockResolvedValue(undefined)
    })
    const openMenu = async () => {
      const user = userEvent.setup({ pointerEventsCheck: 0 })
      await user.click(screen.getByRole("button", { name: /open actions/i }))
      return user
    }

    it("deactivates an active endpoint after the confirmation", async () => {
      renderWithProviders(<WebhookHeader webhook={webhook} webhookId="w1" />)
      const user = await openMenu()
      await user.click(await screen.findByRole("menuitem", { name: /deactivate/i }))
      await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: /deactivate/i }))
      await waitFor(() => expect(statusMutate).toHaveBeenCalledWith({ webhookId: "w1", data: { status: "inactive" } }))
      expect(showSuccess).toHaveBeenCalled()
    })

    it("activates an inactive endpoint, shows its description and last delivery, and reports a failure", async () => {
      statusMutate.mockRejectedValue(new Error("boom"))
      const inactive = { ...webhook, status: "inactive", subscribe_all: false, description: "Billing hook", last_triggered_at: "2026-01-02T00:00:00Z" } as Webhook
      renderWithProviders(<WebhookHeader webhook={inactive} webhookId="w1" />)
      expect(screen.getByText("Billing hook")).toBeInTheDocument()
      const user = await openMenu()
      await user.click(await screen.findByRole("menuitem", { name: /^activate/i }))
      await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: /activate/i }))
      await waitFor(() => expect(statusMutate).toHaveBeenCalledWith({ webhookId: "w1", data: { status: "active" } }))
      await waitFor(() => expect(showError).toHaveBeenCalled())
      expect(showSuccess).not.toHaveBeenCalled()
    })

    it("deletes after the confirmation and leaves for the list", async () => {
      renderWithProviders(<WebhookHeader webhook={webhook} webhookId="w1" afterDeleteTo="/gone" />)
      const user = await openMenu()
      await user.click(await screen.findByRole("menuitem", { name: /delete/i }))
      const dialog = await screen.findByRole("dialog")
      await user.type(within(dialog).getByRole("textbox"), webhook.url)
      await user.click(within(dialog).getByRole("button", { name: /^delete/i }))
      await waitFor(() => expect(deleteMutate).toHaveBeenCalledWith("w1"))
      expect(navigateMock).toHaveBeenCalledWith("/gone")
    })

    it("reports a failed delete and stays", async () => {
      deleteMutate.mockRejectedValue(new Error("nope"))
      renderWithProviders(<WebhookHeader webhook={webhook} webhookId="w1" />)
      const user = await openMenu()
      await user.click(await screen.findByRole("menuitem", { name: /delete/i }))
      const dialog = await screen.findByRole("dialog")
      await user.type(within(dialog).getByRole("textbox"), webhook.url)
      await user.click(within(dialog).getByRole("button", { name: /^delete/i }))
      await waitFor(() => expect(showError).toHaveBeenCalled())
      expect(navigateMock).not.toHaveBeenCalled()
    })
  })
})
