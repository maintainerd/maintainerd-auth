import { describe, expect, it, vi } from "vitest"
import { screen, waitFor, fireEvent } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { TenantSettingsPage } from "./TenantSettingsPage"

vi.mock("@/hooks/useTenant", () => ({ useTenant: () => ({ consoleUrl: "https://c.test", identityUrl: "https://i.test" }) }))
vi.mock("@/pages/tenants/details/components/TenantUrls", () => ({ TenantUrls: () => <div>urls</div> }))
vi.mock("@/pages/tenants/details/members/MembersSettings", () => ({ MembersSettings: () => <div>members</div> }))
vi.mock("./components/SettingsPanels", () => ({
  RateLimitSettingsPanel: ({ onDirtyChange }: { onDirtyChange?: (dirty: boolean) => void }) => (
    <button onClick={() => onDirtyChange?.(true)}>make rate limit dirty</button>
  ),
  AuditSettingsPanel: () => <div>audit panel</div>,
  MaintenanceSettingsPanel: () => <div>maintenance panel</div>,
}))

const tabOf = (router: { state: { location: { search: string } } }) => new URLSearchParams(router.state.location.search).get("tab")

describe("TenantSettingsPage tabs", () => {
  it("adds one history entry per tab change, so one Back returns to the previous tab (UIX-256)", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    const { router } = renderWithProviders(<TenantSettingsPage />, { route: "/settings?tab=general" })

    await user.click(screen.getByRole("tab", { name: "Audit" }))
    await user.click(screen.getByRole("tab", { name: "Maintenance" }))
    expect(tabOf(router)).toBe("maintenance")

    await router.navigate(-1)
    await waitFor(() => expect(tabOf(router)).toBe("audit"))
  })

  it("ignores a second report of the tab that is already open", async () => {
    const { router } = renderWithProviders(<TenantSettingsPage />, { route: "/settings?tab=general" })
    const audit = screen.getByRole("tab", { name: "Audit" })

    // Radix reports a focus and a click on the same trigger; neither may push twice.
    fireEvent.focus(audit)
    fireEvent.mouseDown(audit, { button: 0 })
    fireEvent.click(audit)
    await waitFor(() => expect(tabOf(router)).toBe("audit"))

    await router.navigate(-1)
    await waitFor(() => expect(tabOf(router)).toBe("general"))
  })
})

describe("TenantSettingsPage unsaved edits (UIX-254)", () => {
  it("asks before a tab switch drops an unsaved edit; Keep editing stays, Discard leaves", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    const { router } = renderWithProviders(<TenantSettingsPage />, { route: "/settings?tab=rate-limit" })

    await user.click(screen.getByText("make rate limit dirty"))
    await user.click(screen.getByRole("tab", { name: "Audit" }))
    expect(await screen.findByText("Discard changes?")).toBeInTheDocument()
    expect(tabOf(router)).toBe("rate-limit")

    await user.click(screen.getByRole("button", { name: "Keep editing" }))
    await waitFor(() => expect(screen.queryByText("Discard changes?")).not.toBeInTheDocument())
    expect(tabOf(router)).toBe("rate-limit")

    await user.click(screen.getByRole("tab", { name: "Audit" }))
    await user.click(await screen.findByRole("button", { name: "Discard changes" }))
    await waitFor(() => expect(tabOf(router)).toBe("audit"))
  })

  it("switches without a prompt when nothing is edited", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    const { router } = renderWithProviders(<TenantSettingsPage />, { route: "/settings?tab=rate-limit" })

    await user.click(screen.getByRole("tab", { name: "Audit" }))
    await waitFor(() => expect(tabOf(router)).toBe("audit"))
    expect(screen.queryByText("Discard changes?")).not.toBeInTheDocument()
  })

  it("asks the browser before a reload while an edit is unsaved", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<TenantSettingsPage />, { route: "/settings?tab=rate-limit" })

    await user.click(screen.getByText("make rate limit dirty"))
    const unload = new Event("beforeunload", { cancelable: true })
    window.dispatchEvent(unload)
    expect(unload.defaultPrevented).toBe(true)
  })
})
