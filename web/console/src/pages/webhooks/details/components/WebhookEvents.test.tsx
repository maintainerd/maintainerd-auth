import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, fireEvent } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { WebhookEvents } from "./WebhookEvents"

const { addMutate, removeMutate } = vi.hoisted(() => ({ addMutate: vi.fn(), removeMutate: vi.fn() }))

vi.mock("@/hooks/useEventTypes", () => ({
  useEventTypes: () => ({
    data: [
      { uuid: "e1", key: "user_created", category: "USER", description: "A user was created", version: 1, is_active: true },
      { uuid: "e2", key: "user_deleted", category: "USER", description: "", version: 2, is_active: true },
    ],
    isLoading: false,
    isError: false,
  }),
  useTenantEventTypes: () => ({ data: [{ event_type_id: "e2", enabled: false }, { event_type_id: "e1", enabled: true }] }),
}))
vi.mock("@/hooks/useWebhooks", () => ({
  useWebhookSubscriptions: () => ({ data: [{ event_type_id: "e2" }] }),
  useAddWebhookSubscription: () => ({ mutate: addMutate }),
  useRemoveWebhookSubscription: () => ({ mutate: removeMutate }),
}))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))

beforeEach(() => vi.clearAllMocks())

describe("WebhookEvents", () => {
  it("says which events are turned off for the whole organization", () => {
    renderWithProviders(<WebhookEvents webhookId="w1" />)
    expect(screen.getAllByText(/Turned off for the whole organization/)).toHaveLength(1)
  })

  it("disables every switch for a read-only role (UIX-290)", () => {
    renderWithProviders(<WebhookEvents webhookId="w1" />, { session: { permissions: ["webhook-endpoint:read"] } })
    for (const toggle of screen.getAllByRole("switch")) expect(toggle).toBeDisabled()
  })

  it("sends one subscribe for a double click while the request is in flight (UIX-291)", () => {
    renderWithProviders(<WebhookEvents webhookId="w1" />)
    const toggle = screen.getByRole("switch", { name: /user_created/i })
    fireEvent.click(toggle)
    fireEvent.click(toggle)
    expect(addMutate).toHaveBeenCalledTimes(1)
  })

  it("allows the next toggle once the request settled", () => {
    renderWithProviders(<WebhookEvents webhookId="w1" />)
    const toggle = screen.getByRole("switch", { name: /user_created/i })
    fireEvent.click(toggle)
    addMutate.mock.calls[0][1].onSettled()
    fireEvent.click(toggle)
    expect(addMutate).toHaveBeenCalledTimes(2)
  })

  it("unsubscribes a subscribed event and reports through the callbacks", () => {
    renderWithProviders(<WebhookEvents webhookId="w1" />)
    fireEvent.click(screen.getByRole("switch", { name: /user_deleted/i }))
    expect(removeMutate).toHaveBeenCalledTimes(1)
    const cbs = removeMutate.mock.calls[0][1]
    cbs.onSuccess(); cbs.onError(new Error("x")); cbs.onSettled()
  })

  it("does not fade the event key with an opacity utility (UIX-293)", () => {
    const { container } = renderWithProviders(<WebhookEvents webhookId="w1" />)
    const code = container.querySelector("code")!
    expect(code.closest('[class*="opacity-"]')).toBeNull()
  })
})
