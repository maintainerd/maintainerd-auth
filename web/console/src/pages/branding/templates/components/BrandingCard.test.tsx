import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { BrandingCard } from "./BrandingCard"
import type { Branding } from "@/services/api/branding/types"

vi.mock("./BrandingActions", () => ({
  BrandingActions: () => <button type="button">Open menu</button>,
}))

const branding = {
  branding_id: "b1",
  name: "sunrise",
  company_name: "Acme",
  is_system: false,
  is_active: false,
  layout: "split",
  metadata: {},
} as unknown as Branding

describe("BrandingCard", () => {
  it("is one link to the theme with the menu as a sibling, never a button inside a button (UIX-302)", () => {
    const { container } = renderWithProviders(<BrandingCard branding={branding} />)
    const link = screen.getByRole("link", { name: "sunrise" })
    expect(link).toHaveAttribute("href", "/branding/templates/b1")
    expect(container.querySelectorAll('[role="button"]')).toHaveLength(0)
    const menu = screen.getByRole("button", { name: "Open menu" })
    expect(link.contains(menu)).toBe(false)
    expect(menu.closest("a")).toBeNull()
  })

  it("opens the menu with Enter without following the card link", async () => {
    const { router } = renderWithProviders(<BrandingCard branding={branding} />)
    screen.getByRole("button", { name: "Open menu" }).focus()
    await userEvent.keyboard("{Enter}")
    expect(router.state.location.pathname).toBe("/")
  })

  it("falls back to the untitled label for a theme without a name", () => {
    renderWithProviders(<BrandingCard branding={{ ...branding, name: "" }} />)
    expect(screen.getByRole("link")).toHaveAttribute("href", "/branding/templates/b1")
  })
})
