import { describe, it, expect, vi } from "vitest"
import { screen, within } from "@testing-library/react"
import { Route, Routes } from "react-router-dom"
import { renderWithProviders, createTestStore } from "@/test/utils"
import { PrivateLayout } from "./PrivateLayout"

vi.mock("@/components/navigation/FeatureSearch", () => ({ FeatureSearch: () => null }))

function renderAt(route: string, store = createTestStore()) {
  return renderWithProviders(
    <Routes>
      <Route element={<PrivateLayout />}>
        <Route path="*" element={<div>page body</div>} />
      </Route>
    </Routes>,
    { route, store },
  )
}

describe("PrivateLayout (UIX-099, UIX-009)", () => {
  it("shows the current tenant as plain context, with no tenant switcher", () => {
    renderAt("/dashboard")
    const label = document.querySelector("[data-console-tenant-label]") as HTMLElement
    expect(within(label).getByText("System")).toBeInTheDocument()
    expect(within(label).getByText("Root")).toBeInTheDocument()
    expect(screen.queryByRole("combobox", { name: /switch tenant/i })).not.toBeInTheDocument()
  })

  it("a regular tenant's sidebar has no Tenants item", () => {
    renderAt("/dashboard", createTestStore({ isRootTenant: false }))
    expect(screen.queryByRole("link", { name: /^tenants$/i })).not.toBeInTheDocument()
    expect(screen.getByRole("link", { name: /dashboard/i })).toBeInTheDocument()
  })

  it("the sidebar drops areas the caller has no permission for", () => {
    renderAt("/dashboard", createTestStore({ permissions: ["client:read"] }))
    expect(screen.getByRole("link", { name: /applications/i })).toBeInTheDocument()
    expect(screen.queryByRole("link", { name: /user management/i })).not.toBeInTheDocument()
  })

  it("a direct visit to a page the caller may not open shows the forbidden state", () => {
    renderAt("/clients/create", createTestStore({ permissions: ["client:read"] }))
    expect(screen.getByRole("heading", { name: "You don't have access" })).toBeInTheDocument()
    expect(screen.queryByText("page body")).not.toBeInTheDocument()
  })

  it("a permitted page renders", () => {
    renderAt("/clients", createTestStore({ permissions: ["client:read"] }))
    expect(screen.getByText("page body")).toBeInTheDocument()
  })
})
