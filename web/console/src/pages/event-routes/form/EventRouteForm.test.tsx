import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import EventRouteForm from "./EventRouteForm"

const { createMock, updateMock, navigateMock } = vi.hoisted(() => ({
  createMock: vi.fn(),
  updateMock: vi.fn(),
  navigateMock: vi.fn(),
}))

const existing = {
  uuid: "r1", event_type_id: "t1", event_type_key: "user_created", channel: "rabbitmq", enabled: true,
  created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z",
}

vi.mock("@/services/api/event-routes", () => ({
  fetchEventRoutes: () => Promise.resolve([existing]),
  fetchEventRouteById: () => Promise.resolve(existing),
  createEventRoute: createMock,
  updateEventRoute: updateMock,
}))

vi.mock("@/hooks/useEventTypes", () => ({
  useEventTypes: () => ({
    data: [
      { uuid: "t1", key: "user_created", category: "USER", description: "", version: 1, is_active: true },
      { uuid: "t2", key: "user_deleted", category: "USER", description: "", version: 1, is_active: true },
    ],
  }),
}))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return { ...actual, useNavigate: () => navigateMock }
})

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("EventRouteForm (D6)", () => {
  beforeEach(() => vi.clearAllMocks())

  it("creates a route for an event type that has none", async () => {
    const user = u()
    createMock.mockResolvedValueOnce({ ...existing, uuid: "r2", event_type_id: "t2" })
    renderWithProviders(<EventRouteForm />, { route: "/event-routes/create", path: "/event-routes/create" })

    await user.click(await screen.findByRole("combobox"))
    // A type that already has a route is not offered again.
    await waitFor(() => expect(screen.queryByRole("option", { name: "user_created" })).not.toBeInTheDocument())
    await user.click(await screen.findByRole("option", { name: "user_deleted" }))
    await user.click(screen.getByRole("button", { name: "Create Route" }))

    await waitFor(() => expect(createMock).toHaveBeenCalledWith({ event_type_id: "t2" }))
    expect(navigateMock).toHaveBeenCalledWith("/events?tab=routes")
  })

  // UIX-271: a second admin routed the type first; the 409 belongs on the field.
  it("shows a 409 on the Event type field, not only as a toast", async () => {
    const user = u()
    createMock.mockRejectedValueOnce(Object.assign(new Error("A record with these values already exists"), { status: 409 }))
    renderWithProviders(<EventRouteForm />, { route: "/event-routes/create", path: "/event-routes/create" })

    await user.click(await screen.findByRole("combobox"))
    await user.click(await screen.findByRole("option", { name: "user_deleted" }))
    await user.click(screen.getByRole("button", { name: "Create Route" }))

    expect(await screen.findByText(/already has a route/i)).toBeInTheDocument()
    expect(screen.getByRole("combobox")).toHaveAttribute("aria-invalid", "true")
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it("asks for an event type before creating", async () => {
    const user = u()
    renderWithProviders(<EventRouteForm />, { route: "/event-routes/create", path: "/event-routes/create" })
    await user.click(screen.getByRole("button", { name: "Create Route" }))
    expect((await screen.findAllByText("Event type is required")).length).toBeGreaterThan(0)
    expect(createMock).not.toHaveBeenCalled()
  })

  it("edits whether the route is enabled", async () => {
    const user = u()
    updateMock.mockResolvedValueOnce({ ...existing, enabled: false })
    renderWithProviders(<EventRouteForm />, { route: "/event-routes/r1/edit", path: "/event-routes/:routeId/edit" })

    const toggle = await screen.findByRole("switch")
    await waitFor(() => expect(toggle).toBeChecked())
    await user.click(toggle)
    await user.click(screen.getByRole("button", { name: "Update Route" }))

    await waitFor(() => expect(updateMock).toHaveBeenCalledWith("r1", { enabled: false }))
  })
})
