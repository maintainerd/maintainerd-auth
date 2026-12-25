import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { PermissionListing } from "./PermissionListing"

vi.mock("@/hooks/usePermissions", () => ({
  usePermissionsList: () => ({ data: { rows: [], total: 0, page: 1, limit: 10, total_pages: 0 }, isLoading: false, isError: false }),
  useCreatePermission: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))

const reader = { session: { permissions: ["permission:read"] } }

describe("PermissionListing", () => {
  it("offers New Permission to an admin who may create one", () => {
    renderWithProviders(<PermissionListing />)
    expect(screen.getAllByRole("button", { name: "New Permission" }).length).toBeGreaterThan(0)
  })

  it("hides New Permission, and ignores its deep link, for a permission:read admin (UIX-321)", () => {
    renderWithProviders(<PermissionListing />, { ...reader, route: "/permissions?create=1" })
    expect(screen.queryByRole("button", { name: "New Permission" })).not.toBeInTheDocument()
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
  })
})
