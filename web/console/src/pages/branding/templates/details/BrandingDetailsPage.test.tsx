import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import BrandingDetailsPage from "./BrandingDetailsPage"

const mocks = vi.hoisted(() => ({ branding: vi.fn(), clients: vi.fn() }))
vi.mock("@/hooks/useBranding", async () => ({
  ...(await vi.importActual<typeof import("@/hooks/useBranding")>("@/hooks/useBranding")),
  useBranding: mocks.branding,
}))
vi.mock("@/hooks/useClients", () => ({ useClients: mocks.clients }))

const theme = (own = {}) => ({
  branding_id: "b1", name: "acme", is_system: false, is_active: false, layout: "centered", company_name: "Acme",
  logo_label: "Acme Console", logo_detail: "", show_logo_label: true, identity_logo_label: "", identity_show_logo_label: false,
  logo_url: "/public/branding/images/1b9d", favicon_url: "", support_url: "https://example.com/help", privacy_policy_url: "", terms_of_service_url: "",
  metadata: { colors: { primary: "#0f766e", topPanelBackground: "#102030" }, components: { primaryButton: { borderRadius: "0.5rem" } } },
  created_at: "2026-12-29T10:00:00Z", updated_at: "2026-12-29T10:00:00Z", ...own,
})
const show = (tab = "") => {
  renderWithProviders(<BrandingDetailsPage />, { route: `/branding/templates/b1${tab && `?tab=${tab}`}`, path: "/branding/templates/:brandingId" })
  return userEvent.setup({ pointerEventsCheck: 0 })
}

beforeEach(() => {
  mocks.branding.mockReturnValue({ data: theme(), isLoading: false, isError: false })
  mocks.clients.mockReturnValue({ data: { rows: [] }, isLoading: false })
})

describe("BrandingDetailsPage", () => {
  it("shows how the theme looks, its links and its pictures; an old tab address still opens", () => {
    show("login-templates")
    expect(screen.getByRole("heading", { name: "How it looks" })).toBeInTheDocument()
    expect(screen.getAllByText("#0f766e").length).toBeGreaterThan(0)
    expect(screen.getByRole("link", { name: "Uploaded picture" })).toHaveAttribute("href", expect.stringContaining("/public/branding/images/1b9d"))
    expect(screen.getByRole("link", { name: "https://example.com/help" })).toBeInTheDocument()
    expect(screen.getByText("No")).toBeInTheDocument()
  })

  it("lists only what the theme changed, each with the part it belongs to", async () => {
    const user = show()
    await user.click(screen.getByRole("tab", { name: "Theme" }))
    expect(screen.getByText("Everything else has the default look and follows it.")).toBeInTheDocument()
    expect(screen.getAllByText("Top bar: Background").length).toBeGreaterThan(0)
    expect(screen.getAllByText(/^Main button: /).length).toBeGreaterThan(0)
  })

  it("says so when nothing was changed", () => {
    mocks.branding.mockReturnValue({ data: theme({ metadata: {} }), isLoading: false, isError: false })
    show("theme")
    expect(screen.getByText("Nothing was changed. This theme has the default look.")).toBeInTheDocument()
  })

  it("names the applications that use it, and what happens to them without it", () => {
    mocks.clients.mockReturnValue({ data: { rows: [{ client_id: "c1", name: "shop", branding_id: "b1" }, { client_id: "c2", name: "other", branding_id: null }] }, isLoading: false })
    show("clients")
    expect(screen.getByText("shop")).toBeInTheDocument()
    expect(screen.queryByText("other")).not.toBeInTheDocument()
    expect(screen.getByText("1 client explicitly using this branding.")).toBeInTheDocument()
  })

  it("says when the theme does not exist", () => {
    mocks.branding.mockReturnValue({ data: undefined, isLoading: false, isError: true })
    show("clients")
    expect(screen.getByText("Branding not found")).toBeInTheDocument()
  })
})
