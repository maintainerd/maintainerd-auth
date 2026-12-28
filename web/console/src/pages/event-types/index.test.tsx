import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { seriousA11yViolations } from "@maintainerd/auth-platform/test/axe"
import EventTypesPage from "./index"

const { setMutate, tenantTypesMock } = vi.hoisted(() => ({
  setMutate: vi.fn(),
  tenantTypesMock: vi.fn(),
}))

vi.mock("@/hooks/useEventTypes", () => ({
  useEventTypes: () => ({
    data: [
      { uuid: "t1", key: "user_created", category: "USER", description: "A user was created", version: 1, is_active: true },
      { uuid: "t2", key: "tenant_member.removed", category: "TENANT", description: "A member was removed", version: 1, is_active: true },
    ],
    isLoading: false,
    isError: false,
  }),
  useTenantEventTypes: (options?: { enabled?: boolean }) => tenantTypesMock(options),
  useSetTenantEventType: () => ({ mutate: setMutate }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })
const render = (permissions: string[]) => renderWithProviders(<EventTypesPage standalone={false} />, { session: { permissions } })

describe("EventTypesPage switches by permission (UIX-272)", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    tenantTypesMock.mockReturnValue({ data: [{ event_type_id: "t2", enabled: false }] })
  })

  it("offers enabled switches that reflect the state to webhook-endpoint:read + update", async () => {
    render(["webhook-endpoint:read", "webhook-endpoint:update"])
    expect(screen.getByRole("switch", { name: "Disable user_created" })).toBeEnabled()
    const off = screen.getByRole("switch", { name: "Enable tenant_member.removed" })
    expect(off).not.toBeChecked()
    await u().click(off)
    expect(setMutate).toHaveBeenCalledWith({ event_type_id: "t2", enabled: true }, expect.anything())
  })

  it("shows no switch when the saved states did not load: each would read on (UIX-372)", () => {
    tenantTypesMock.mockReturnValue({ data: undefined, isError: true })
    render(["webhook-endpoint:read", "webhook-endpoint:update"])
    expect(screen.queryAllByRole("switch")).toHaveLength(0)
    expect(screen.getByText(/failed to load|couldn't load|could not/i)).toBeInTheDocument()
  })

  it("shows state but no switch to a read-only webhook-endpoint:read admin", () => {
    render(["webhook-endpoint:read"])
    expect(screen.queryAllByRole("switch")).toHaveLength(0)
    expect(screen.getAllByText("Off")).toHaveLength(1)
  })

  it("shows no switch and no state claim to an admin who cannot read the overrides", () => {
    render(["event-route:read"])
    expect(screen.queryAllByRole("switch")).toHaveLength(0)
    expect(screen.queryByText("Off")).not.toBeInTheDocument()
    expect(tenantTypesMock).toHaveBeenCalledWith({ enabled: false })
  })

  it("shows no switch to an admin who may update but not read the state", () => {
    render(["webhook-endpoint:update"])
    expect(screen.queryAllByRole("switch")).toHaveLength(0)
  })
})

// UIX-283: a type that is off is marked with text, not by halving its opacity.
describe("EventTypesPage disabled row (UIX-283)", () => {
  beforeEach(() => {
    tenantTypesMock.mockReturnValue({ data: [{ event_type_id: "t2", enabled: false }] })
  })

  it("labels the disabled type 'Off' without opacity, and has no serious axe violation", async () => {
    const { container } = render(["webhook-endpoint:read", "webhook-endpoint:update"])
    await waitFor(() => expect(screen.getByText("Off")).toBeInTheDocument())
    const row = screen.getByText("tenant_member.removed").closest("div.flex.items-center.justify-between")
    expect(row?.querySelector(".opacity-50, .opacity-60, .opacity-40")).toBeNull()
    expect(await seriousA11yViolations(container)).toEqual([])
  })

  it("has no serious axe violation with every type on", async () => {
    tenantTypesMock.mockReturnValue({ data: [] })
    const { container } = render(["webhook-endpoint:read", "webhook-endpoint:update"])
    expect(screen.queryByText("Off")).not.toBeInTheDocument()
    expect(await seriousA11yViolations(container)).toEqual([])
  })
})
