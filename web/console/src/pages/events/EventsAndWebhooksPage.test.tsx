import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders, createTestStore } from "@/test/utils"

vi.mock("../webhooks/WebhooksPage", () => ({ default: () => <div>webhooks-panel</div> }))
vi.mock("../event-routes/EventRoutesPage", () => ({ default: () => <div>routes-panel</div> }))
vi.mock("../event-types", () => ({ default: () => <div>types-panel</div> }))

import EventsAndWebhooksPage from "./EventsAndWebhooksPage"

const render = (permissions: string[], route = "/events") =>
  renderWithProviders(<EventsAndWebhooksPage />, { route, store: createTestStore({ permissions }) })

// D10: event routes have their own permissions, so the tabs follow them.
describe("EventsAndWebhooksPage tabs", () => {
  it("shows every tab to a caller with both permissions", () => {
    render(["webhook-endpoint:read", "event-route:read"])
    expect(screen.getByRole("tab", { name: /webhooks/i })).toBeInTheDocument()
    expect(screen.getByRole("tab", { name: /event routes/i })).toBeInTheDocument()
    expect(screen.getByRole("tab", { name: /event types/i })).toBeInTheDocument()
    expect(screen.getByText("webhooks-panel")).toBeInTheDocument()
  })

  it("an event-route-only caller gets routes and types, landing on routes", () => {
    render(["event-route:read"], "/events?tab=webhooks")
    expect(screen.queryByRole("tab", { name: /webhooks/i })).not.toBeInTheDocument()
    expect(screen.getByRole("tab", { name: /event types/i })).toBeInTheDocument()
    expect(screen.getByText("routes-panel")).toBeInTheDocument()
    expect(screen.queryByText("webhooks-panel")).not.toBeInTheDocument()
  })

  it("a webhook-only caller does not see event routes", () => {
    render(["webhook-endpoint:read"], "/events?tab=routes")
    expect(screen.queryByRole("tab", { name: /event routes/i })).not.toBeInTheDocument()
    expect(screen.queryByText("routes-panel")).not.toBeInTheDocument()
    expect(screen.getByText("webhooks-panel")).toBeInTheDocument()
  })
})
