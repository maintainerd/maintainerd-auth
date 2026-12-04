import { describe, it, expect, vi, beforeEach } from "vitest"
import { render, screen } from "@testing-library/react"
import { MemoryRouter, Route, Routes } from "react-router-dom"
import { RouteGuard } from "./RouteGuard"

const session = vi.hoisted(() => ({ isAuthenticated: false }))
const tenant = { tenant_id: "t-1", name: "system", is_system: true }

vi.mock("@/hooks/useAuth", () => ({
  useAuth: () => ({
    isAuthenticated: session.isAuthenticated,
    account: session.isAuthenticated ? { user_id: "u-1", tenant: { tenant_id: "t-1" } } : null,
  }),
}))
vi.mock("@/hooks/useTenant", () => ({ useTenant: () => ({ currentTenant: tenant }) }))
vi.mock("./ConsoleOAuthRedirect", () => ({
  ConsoleOAuthRedirect: ({ returnTo }: { returnTo: string }) => <p>oauth to {returnTo || "(home)"}</p>,
}))

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <RouteGuard>
        <Routes>
          <Route path="/" element={<p>login page</p>} />
          <Route path="/dashboard" element={<p>dashboard</p>} />
          <Route path="/users" element={<p>users</p>} />
        </Routes>
      </RouteGuard>
    </MemoryRouter>,
  )
}

// The routing half of the boot (UIX-011): after boot settles, RouteGuard alone
// decides between the hosted sign-in, the page, and home.
describe("RouteGuard (UIX-011)", () => {
  beforeEach(() => {
    session.isAuthenticated = false
  })

  it("starts the hosted sign-in for an anonymous visit to a protected page, keeping the deep link", () => {
    renderAt("/users?tab=roles")
    expect(screen.getByText("oauth to /users?tab=roles")).toBeInTheDocument()
  })

  it("renders the public landing page for an anonymous visitor", () => {
    renderAt("/")
    expect(screen.getByText("login page")).toBeInTheDocument()
  })

  it("sends a signed-in user from the landing page home", () => {
    session.isAuthenticated = true
    renderAt("/")
    expect(screen.getByText("dashboard")).toBeInTheDocument()
  })
})
