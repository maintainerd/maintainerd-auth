import { describe, it, expect, vi, beforeEach } from "vitest"
import { render, screen } from "@testing-library/react"
import { createMemoryRouter, Outlet, RouterProvider } from "react-router-dom"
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

// Access is read from the matched route's handle, as in app/routes.tsx.
function renderAt(path: string) {
  const router = createMemoryRouter(
    [{
      element: <RouteGuard><Outlet /></RouteGuard>,
      children: [
        { path: "/", element: <p>login page</p>, handle: { access: "guest" } },
        { path: "/dashboard", element: <p>dashboard</p> },
        { path: "/users", element: <p>users</p> },
        { path: "/no-access", element: <p>no access</p>, handle: { access: "open" } },
      ],
    }],
    { initialEntries: [path] },
  )
  return render(<RouterProvider router={router} />)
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

  it("leaves an open page to an anonymous visitor, without the hosted sign-in", () => {
    renderAt("/no-access")
    expect(screen.getByText("no access")).toBeInTheDocument()
  })

  it("sends a signed-in user from the landing page home", () => {
    session.isAuthenticated = true
    renderAt("/")
    expect(screen.getByText("dashboard")).toBeInTheDocument()
  })
})
