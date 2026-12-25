import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { RegistrationFlowRoles } from "./RegistrationFlowRoles"

const { removeMutateAsync } = vi.hoisted(() => ({ removeMutateAsync: vi.fn() }))

vi.mock("@/hooks/useRegistrationFlows", () => ({
  useRegistrationFlowRoles: () => ({
    data: {
      rows: [{ role_id: "r1", name: "seller", description: "Seller role", status: "active", is_system: false, is_default: false, created_at: "2026-12-01T00:00:00Z" }],
      total: 1,
      total_pages: 1,
    },
    isLoading: false,
    isError: false,
  }),
  useRemoveRegistrationFlowRole: () => ({ mutateAsync: removeMutateAsync, isPending: false }),
  useAssignRegistrationFlowRoles: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))

vi.mock("@/hooks/useRoles", () => ({
  useRoles: () => ({ data: { rows: [], total: 0 }, isLoading: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: vi.fn(), showError: vi.fn() }),
}))

describe("RegistrationFlowRoles", () => {
  it("renders each role as one link with the menu as a sibling, never nested (UIX-302)", () => {
    const { container } = renderWithProviders(<RegistrationFlowRoles registrationFlowId="f1" />)
    const link = screen.getByRole("link", { name: "seller" })
    expect(link).toHaveAttribute("href", "/roles/r1")
    expect(container.querySelectorAll('[data-md-listing-item] [role="button"]')).toHaveLength(0)
    const menu = screen.getByRole("button", { name: /open menu/i })
    expect(link.contains(menu)).toBe(false)
    expect(menu.closest("a")).toBeNull()
  })
})
