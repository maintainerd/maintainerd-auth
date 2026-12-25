import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { BrandingActions } from "./BrandingActions"
import type { Branding } from "@/services/api/branding/types"

vi.mock("@/hooks/useBranding", () => ({
  useActivateBranding: () => ({ mutateAsync: vi.fn() }),
  useRestoreBranding: () => ({ mutateAsync: vi.fn() }),
  useDeleteBranding: () => ({ mutateAsync: vi.fn() }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: vi.fn(), showError: vi.fn() }),
}))

const theme = (overrides: Partial<Branding> = {}) =>
  ({ branding_id: "b1", name: "sunrise", is_system: false, is_active: false, ...overrides }) as Branding

async function labels(branding: Branding, permissions: string[]) {
  renderWithProviders(<BrandingActions branding={branding} />, { session: { permissions } })
  await userEvent.click(screen.getByRole("button", { name: /open menu/i }))
  return (await screen.findAllByRole("menuitem")).map((item) => item.textContent)
}

describe("BrandingActions gating (UIX-298)", () => {
  it("offers only View Details to a role that holds branding:read", async () => {
    expect(await labels(theme(), ["branding:read"])).toEqual(["View Details"])
  })

  it("offers Edit and Restore with branding:update, not Set as Active or Delete", async () => {
    expect(await labels(theme({ is_system: true }), ["branding:update"])).toEqual(["View Details", "Edit Branding", "Restore Defaults"])
  })

  it("offers Set as Active with branding:activate and Delete with branding:delete", async () => {
    expect(await labels(theme(), ["branding:activate", "branding:delete"])).toEqual(["View Details", "Set as Active", "Delete Branding"])
  })
})
