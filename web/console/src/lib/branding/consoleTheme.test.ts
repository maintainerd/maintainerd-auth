import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { BrandingPublic } from "@/services/api/tenants/types"
import { API_CONFIG } from "@/services/api/config"

const root = document.documentElement
const variable = (name: string) => root.style.getPropertyValue(name)
const tabIcon = () => document.querySelector("link[rel~='icon']")?.getAttribute("href")

const branding = (own: Partial<BrandingPublic> = {}): BrandingPublic => ({
  layout: "centered",
  company_name: "Acme IAM",
  logo_label: "Acme",
  logo_detail: "",
  show_logo_label: true,
  identity_logo_label: "",
  identity_show_logo_label: true,
  logo_url: "",
  favicon_url: "",
  support_url: "",
  privacy_policy_url: "",
  terms_of_service_url: "",
  metadata: null,
  ...own,
})

describe("console theme runtime", () => {
  let theme: typeof import("./consoleTheme")

  beforeEach(async () => {
    document.head.innerHTML = '<link rel="icon" href="/favicon.ico">'
    vi.resetModules()
    theme = await import("./consoleTheme")
  })
  afterEach(() => theme.clearConsoleTheme())

  it("writes only what the organization changed (UIX-387)", () => {
    theme.applyConsoleTheme(branding({ metadata: { colors: { topPanelBackground: "#010203" } } }))
    expect(variable("--md-top-panel-bg")).toBe("#010203")
    expect(variable("--primary")).toBe("")
    expect(document.title).toBe("Acme IAM")
    expect(root).toHaveAttribute("data-theme-ready")
  })

  it("goes back to the look of the package", () => {
    theme.applyConsoleTheme(branding({ favicon_url: "https://a.test/i.png", metadata: { mode: "dark", colors: { primary: "#3344ff" } } }))
    expect(root).toHaveClass("dark")
    expect(tabIcon()).toBe("https://a.test/i.png")

    theme.applyConsoleTheme(null)
    expect(root).not.toHaveClass("dark")
    expect(variable("--primary")).toBe("")
    expect(document.title).toBe("Maintainerd")
    expect(tabIcon()).toBe("/favicon.ico")
  })

  it("marks the tab with an uploaded logo when there is no icon", () => {
    theme.applyConsoleTheme(branding({ logo_url: "/public/branding/images/p1" }))
    expect(tabIcon()).toBe(`${API_CONFIG.PUBLIC_BASE_URL}/public/branding/images/p1`)
  })
})
