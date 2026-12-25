import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"

import { renderWithProviders } from "@/test/utils"
import { TenantListing } from "./TenantListing"

const { resourceListingMock } = vi.hoisted(() => ({ resourceListingMock: vi.fn() }))

vi.mock("@/components/data-table", () => ({
  ResourceListing: (props: unknown) => {
    resourceListingMock(props)
    return <div>listing</div>
  },
}))

describe("TenantListing", () => {
  it("sends one search term, which the server matches against the name and the display name (UIX-262)", () => {
    renderWithProviders(<TenantListing />)
    expect(screen.getByText("listing")).toBeInTheDocument()
    expect(resourceListingMock.mock.calls[0][0]).toMatchObject({ searchFields: ["search"] })
  })

  it("filters by pending as well as the other three statuses (UIX-264)", () => {
    renderWithProviders(<TenantListing />)
    const { filterGroups } = resourceListingMock.mock.calls[0][0] as { filterGroups: { key: string; options: string[] }[] }
    expect(filterGroups).toHaveLength(1)
    expect(filterGroups[0].key).toBe("status")
    expect([...filterGroups[0].options].sort()).toEqual(["active", "inactive", "pending", "suspended"])
  })
})
