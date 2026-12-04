import type { ReactNode } from "react"
import { describe, it, expect, vi } from "vitest"
import { screen, within } from "@testing-library/react"
import { Route, Routes } from "react-router-dom"
import { renderWithProviders, createTestStore } from "@/test/utils"
import NotFoundPage from "@/pages/not-found/NotFoundPage"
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

function Crash({ error }: { error: Error }): never {
  throw error
}

function renderPageAt(route: string, page: ReactNode) {
  return renderWithProviders(
    <Routes>
      <Route element={<PrivateLayout />}>
        <Route path="*" element={page} />
      </Route>
    </Routes>,
    { route },
  )
}

describe("PrivateLayout states stay inside the shell (UIX-013)", () => {
  const sidebarLink = () => screen.getByRole("link", { name: /dashboard/i })

  it("an unknown path shows the 404 with the sidebar still there", () => {
    renderPageAt("/clients/does-not-exist-route/x", <NotFoundPage />)
    expect(screen.getByRole("heading", { name: "Page not found" })).toBeInTheDocument()
    expect(sidebarLink()).toBeInTheDocument()
    // Not a full-height sign-in card nested in the content area.
    expect(document.querySelector("[data-console-auth-shell]")).toBeNull()
  })

  it("a page that throws keeps the shell and offers a retry", () => {
    vi.spyOn(console, "error").mockImplementation(() => {})
    renderPageAt("/dashboard", <Crash error={new Error("boom")} />)
    expect(screen.getByRole("heading", { name: "Something went wrong" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument()
    expect(sidebarLink()).toBeInTheDocument()
  })

  it("a lazy page whose chunk is gone after a deploy offers a reload", () => {
    vi.spyOn(console, "error").mockImplementation(() => {})
    renderPageAt("/dashboard", <Crash error={new TypeError("Failed to fetch dynamically imported module: /assets/x.js")} />)
    expect(screen.getByRole("heading", { name: "A new version is available" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Reload page" })).toBeInTheDocument()
    expect(sidebarLink()).toBeInTheDocument()
  })
})
