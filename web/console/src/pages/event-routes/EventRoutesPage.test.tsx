import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { createTestStore, renderWithProviders } from "@/test/utils"
import EventRoutesPage from "./EventRoutesPage"

const { deleteMock, updateMock, navigateMock } = vi.hoisted(() => ({
  deleteMock: vi.fn(),
  updateMock: vi.fn(),
  navigateMock: vi.fn(),
}))

vi.mock("@/services/api/event-routes", () => ({
  fetchEventRoutes: () => Promise.resolve([{
    uuid: "r1", event_type_id: "t1", event_type_key: "user_created", channel: "rabbitmq", enabled: true,
    created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z",
  }]),
  deleteEventRoute: deleteMock,
  updateEventRoute: updateMock,
}))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return { ...actual, useNavigate: () => navigateMock }
})

const u = () => userEvent.setup({ pointerEventsCheck: 0 })
const ALL = ["event-route:read", "event-route:create", "event-route:update", "event-route:delete"]
const render = (permissions = ALL) =>
  renderWithProviders(<EventRoutesPage standalone={false} />, { store: createTestStore({ permissions }) })

describe("EventRoutesPage (D6)", () => {
  beforeEach(() => vi.clearAllMocks())

  it("lists the tenant's routes and opens create and edit", async () => {
    const user = u()
    render()
    await user.click(await screen.findByText("user_created"))
    expect(navigateMock).toHaveBeenCalledWith("/event-routes/r1/edit", expect.anything())

    await user.click(screen.getByRole("button", { name: /new route/i }))
    expect(navigateMock).toHaveBeenCalledWith("/event-routes/create", expect.anything())
  })

  it("deletes a route after confirmation", async () => {
    const user = u()
    deleteMock.mockResolvedValueOnce(undefined)
    render()
    await screen.findByText("user_created")
    await user.click(screen.getByRole("button", { name: /open menu|actions/i }))
    await user.click(await screen.findByRole("menuitem", { name: /delete route/i }))
    const dialog = await screen.findByRole("dialog")
    await user.type(within(dialog).getByRole("textbox"), "user_created")
    await user.click(within(dialog).getByRole("button", { name: "Delete" }))
    await waitFor(() => expect(deleteMock).toHaveBeenCalledWith("r1"))
  })

  it("is read-only for a reader", async () => {
    render(["event-route:read"])
    await screen.findByText("user_created")
    expect(screen.queryByRole("button", { name: /new route/i })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open menu|actions/i })).not.toBeInTheDocument()
  })
})
