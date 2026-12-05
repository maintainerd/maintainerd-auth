/**
 * UIX-019: the console booted for real — AppBootstrap, RouteGuard and the full
 * route table over an empty store — with the boot requests (/tenant, /account)
 * answered by MSW rather than by mocked hooks.
 */
import { describe, expect, it } from "vitest"
import { screen } from "@testing-library/react"
import { renderApp } from "@/test/utils"
import { setupMswServer } from "@/test/msw"

setupMswServer()

describe("console boot (renderApp)", () => {
  it("a visitor with no session gets the sign-in landing", async () => {
    renderApp({ route: "/", account: null })
    expect(await screen.findByRole("heading", { name: "Maintainerd Console" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Sign in" })).toBeInTheDocument()
  })

  it("a signed-in admin gets the console shell", async () => {
    renderApp({ route: "/no-such-page" })
    expect(await screen.findByRole("heading", { name: "Page not found" })).toBeInTheDocument()
    expect(screen.getByRole("link", { name: /user management/i })).toBeInTheDocument()
  })

  it("an admin without the permission sees the forbidden state, inside the shell", async () => {
    renderApp({ route: "/users", permissions: ["client:read"] })
    expect(await screen.findByRole("heading", { name: "You don't have access" })).toBeInTheDocument()
    expect(screen.queryByRole("link", { name: /user management/i })).not.toBeInTheDocument()
  })

  it("a suspended tenant shows the tenant-unavailable screen, not the app", async () => {
    renderApp({ route: "/dashboard", tenant: { unavailable: true } })
    expect(await screen.findByRole("heading", { name: "This tenant is unavailable" })).toBeInTheDocument()
    expect(screen.queryByRole("link", { name: /dashboard/i })).not.toBeInTheDocument()
  })
})
