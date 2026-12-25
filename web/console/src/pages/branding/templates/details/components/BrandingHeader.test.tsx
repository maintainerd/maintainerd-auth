import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { BrandingHeader } from "./BrandingHeader"
import type { Branding } from "@/services/api/branding/types"

vi.mock("@/hooks/useBranding", () => ({
  useActivateBranding: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useRestoreBranding: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useDeleteBranding: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: vi.fn(), showError: vi.fn() }),
}))

const theme = (overrides: Partial<Branding> = {}) =>
  ({ branding_id: "b1", name: "sunrise", company_name: "Acme", is_system: false, is_active: false, metadata: {}, created_at: "", updated_at: "", ...overrides }) as Branding

const render = (branding: Branding, permissions: string[]) =>
  renderWithProviders(<BrandingHeader branding={branding} brandingId="b1" />, { session: { permissions } })

describe("BrandingHeader gating (UIX-298)", () => {
  it("offers no Edit and no actions menu to a role that holds branding:read", () => {
    render(theme(), ["branding:read"])
    expect(screen.queryByRole("button", { name: /edit/i })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open actions/i })).not.toBeInTheDocument()
  })

  it("offers Edit with branding:update, and the menu only when an item is allowed", () => {
    render(theme(), ["branding:update"])
    expect(screen.getByRole("button", { name: /edit/i })).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /open actions/i })).not.toBeInTheDocument()
  })

  it("offers Restore with branding:update on a system theme", async () => {
    render(theme({ is_system: true, is_active: true }), ["branding:update"])
    await userEvent.click(screen.getByRole("button", { name: /open actions/i }))
    expect((await screen.findAllByRole("menuitem")).map((item) => item.textContent)).toEqual(["Restore"])
  })

  it("offers Set as Active and Delete with their own permissions", async () => {
    render(theme(), ["branding:activate", "branding:delete"])
    await userEvent.click(screen.getByRole("button", { name: /open actions/i }))
    expect((await screen.findAllByRole("menuitem")).map((item) => item.textContent)).toEqual(["Set as Active", "Delete Branding"])
  })
})
